package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.callStatic;
import static gopher.helper.Reflect.game;
import static gopher.helper.Reflect.getStatic;

import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.util.HashMap;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.Executor;

/** Runs parts of the official server for the core until it hangs up. */
public final class Main {
    private static final int CRASHED = 3;
    private static final byte WORLD = 0;
    private static final byte CHUNK = 1;
    private static final byte UPGRADE_CHUNK = 2;
    private static final byte UPGRADE_PLAYER = 3;
    private static final byte UPGRADE_ENTITIES = 4;
    private static final byte UPGRADE_FOLDER = 5;
    private static final byte REGISTRIES = 6;
    private static final byte ORIGIN = 7;
    private static final byte UPGRADE_STATISTICS = 8;

    private interface Job {
        byte[] run() throws Exception;
    }

    private final Link link;
    private final Executor workers = (Executor) callStatic(game("util.Util"), "backgroundExecutor");
    private final CompletableFuture<Fixers> fixers = CompletableFuture.supplyAsync(Fixers::new, workers);
    private volatile World world;
    private Terrain terrain;

    private Main(Link link) {
        this.link = link;
    }

    /** Ends the process at once. The core notices, starts another one and asks again. */
    static void crash(Throwable reason) {
        reason.printStackTrace();
        System.err.println(cause(reason)); // the core quotes the last line
        System.err.flush();
        Runtime.getRuntime().halt(CRASHED);
    }

    public static void main(String[] arguments) throws IOException {
        try (Link link = new Link(Integer.parseInt(System.getenv("GOPHER_DOOR")), System.getenv("GOPHER_TOKEN"))) {
            new Main(link).serve();
        }
        System.exit(0);
    }

    private void serve() throws IOException {
        for (Link.Request request = link.next(); request != null; request = link.next()) {
            DataInputStream in = request.content();
            int id = request.id();
            switch (request.kind()) {
                case WORLD -> open(in);
                case CHUNK -> {
                    String dimension = text(in);
                    answer(id, terrain().chunk(dimension, in.readInt(), in.readInt(), false).thenApplyAsync(Main::compact, workers));
                }
                case UPGRADE_CHUNK -> {
                    String dimension = text(in);
                    int from = in.readInt();
                    byte[] data = in.readAllBytes();
                    answer(id, fixers.thenComposeAsync(f -> upgrade(f, dimension, from, data), workers));
                }
                case UPGRADE_PLAYER -> upgrade(id, "PLAYER", in.readInt(), in.readAllBytes());
                case UPGRADE_ENTITIES -> upgrade(id, "ENTITY_CHUNK", in.readInt(), in.readAllBytes());
                case UPGRADE_STATISTICS -> {
                    int from = in.readInt();
                    String json = new String(in.readAllBytes(), StandardCharsets.UTF_8);
                    answer(id, fixers.thenApplyAsync(f -> f.statistics(json, from).getBytes(StandardCharsets.UTF_8), workers));
                }
                case UPGRADE_FOLDER -> {
                    Path folder = Path.of(new String(in.readAllBytes(), StandardCharsets.UTF_8));
                    answer(id, fixers.thenApplyAsync(f -> run(() -> String.join("\n", Folder.upgrade(f, folder)).getBytes(StandardCharsets.UTF_8)), workers));
                }
                case REGISTRIES -> answer(id, terrain().registries().thenApplyAsync(r -> run(() -> registries(r)), workers));
                case ORIGIN -> answer(id, terrain().origin().thenApply(at -> ByteBuffer.allocate(8).putInt(at[0]).putInt(at[1]).array()));
                default -> link.fail(id, "unknown request " + request.kind());
            }
        }
        if (terrain != null) {
            terrain.close();
        }
    }

    private void open(DataInputStream in) throws IOException {
        Object settings = Nbt.read(in.readNBytes(in.readInt()));
        Object level = Nbt.read(in.readNBytes(in.readInt()));
        Path datapacks = Path.of(text(in));
        Path scratch = Path.of(text(in));
        Map<String, Path> folders = new HashMap<>();
        for (int n = in.readInt(); n > 0; n--) {
            folders.put(text(in), Path.of(text(in)));
        }
        world = new World(settings, level, datapacks, scratch, folders);
    }

    private static String text(DataInputStream in) throws IOException {
        return new String(in.readNBytes(in.readInt()), StandardCharsets.UTF_8);
    }

    private synchronized Terrain terrain() {
        if (terrain == null) {
            terrain = new Terrain(world);
        }
        return terrain;
    }

    private void answer(int id, CompletableFuture<byte[]> content) {
        content.whenComplete((bytes, problem) -> {
            try {
                if (problem == null) {
                    link.answer(id, bytes);
                } else {
                    link.fail(id, describe(problem));
                }
            } catch (IOException e) {
                crash(e);
            }
        });
    }

    private static String describe(Throwable problem) {
        problem.printStackTrace();
        Throwable cause = cause(problem);
        return cause instanceof IOException && cause.getMessage() != null ? cause.getMessage() : cause.toString();
    }

    private static Throwable cause(Throwable problem) {
        Throwable cause = problem;
        while (cause.getCause() != null) {
            cause = cause.getCause();
        }
        return cause;
    }

    private static byte[] run(Job job) {
        try {
            return job.run();
        } catch (Exception e) {
            throw Reflect.rethrow(e);
        }
    }

    private static byte[] compact(Terrain.Made made) {
        return run(() -> made.dimension().form.compact(made.chunk()));
    }

    private void upgrade(int id, String type, int from, byte[] data) {
        answer(id, fixers.thenApplyAsync(f -> Nbt.write(f.upgrade(type, Nbt.read(data), from)), workers));
    }

    /** Upgrades a chunk, and has the generator add what finished chunks did not have in its version. */
    private CompletableFuture<byte[]> upgrade(Fixers f, String dimension, int from, byte[] data) {
        Object chunk = f.chunk(Nbt.read(data), from, dimension, world == null ? "" : world.generator(dimension));
        if (!Fixers.lacksSteps(chunk)) {
            Fixers.finish(chunk);
            return CompletableFuture.completedFuture(Nbt.write(chunk));
        }
        if (world == null) {
            return CompletableFuture.failedFuture(new IOException("no world is open whose generator can complete the chunk"));
        }
        int x = (Integer) call(chunk, "getIntOr", "xPos", 0);
        int z = (Integer) call(chunk, "getIntOr", "zPos", 0);
        return terrain().chunk(dimension, x, z, true).thenApplyAsync(made -> made.dimension().form.file(made.chunk()), workers);
    }

    /** Names what chunks refer to by number: how many block states there are, and the biomes. */
    private static byte[] registries(Object registries) throws IOException {
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        DataOutputStream out = new DataOutputStream(bytes);
        out.writeInt((Integer) call(getStatic(game("world.level.block.Block"), "BLOCK_STATE_REGISTRY"), "size"));
        Object biomes = call(registries, "lookupOrThrow", getStatic(game("core.registries.Registries"), "BIOME"));
        int count = (Integer) call(biomes, "size");
        out.writeInt(count);
        for (int i = 0; i < count; i++) {
            out.writeUTF(call(biomes, "getKey", call(biomes, "byId", i)).toString());
        }
        return bytes.toByteArray();
    }
}
