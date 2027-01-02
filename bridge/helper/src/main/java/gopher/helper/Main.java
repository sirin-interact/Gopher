package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.callStatic;
import static gopher.helper.Reflect.game;
import static gopher.helper.Reflect.getStatic;

import gopher.helper.Shaper.Shape;
import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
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
    private static final byte CLOSE = 8;
    private static final byte UPGRADE_STATISTICS = 9;
    private static final byte AWAIT_CLOSED = 10;
    private static final byte TREASURE = 11;
    private static final byte SEARCH = 12;
    private static final byte UPGRADE_STRUCTURE = 13;
    private static final byte PAINT = 14;
    private static final byte UPGRADE_THING = 15;

    private static final CompletableFuture<Void> ENDED = CompletableFuture.completedFuture(null);
    private static final Place NOWHERE = new Place(new Land(null, ENDED), "");

    private interface Job {
        byte[] run() throws Exception;
    }

    private final Link link;
    private final Executor workers = (Executor) callStatic(game("util.Util"), "backgroundExecutor");
    private final CompletableFuture<Fixers> fixers = CompletableFuture.supplyAsync(Fixers::new, workers);
    /** By the names that the core has for dimensions. */
    private final Map<String, Place> places = new ConcurrentHashMap<>();
    /** Worlds that are closed but may still write, by the names of their dimensions. */
    private final Map<String, CompletableFuture<Void>> endings = new ConcurrentHashMap<>();

    /** A dimension and its name in the settings of the world it belongs to. */
    private record Place(Land land, String dimension) {
    }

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
                    Place place = place(text(in));
                    int x = in.readInt();
                    int z = in.readInt();
                    List<Shape> shapes = new ArrayList<>();
                    while (in.available() > 0) {
                        shapes.add(new Shape(in.readInt(), in.readInt(), in.readNBytes(in.readInt())));
                    }
                    answer(id, place.land.ask(terrain -> terrain.chunk(place.dimension, x, z, false, shapes)).thenApplyAsync(Main::compact, workers));
                }
                case UPGRADE_CHUNK -> {
                    String dimension = text(in);
                    int from = in.readInt();
                    boolean shallow = in.readBoolean();
                    byte[] data = in.readAllBytes();
                    answer(id, fixers.thenComposeAsync(f -> upgrade(f, dimension, from, shallow, data), workers));
                }
                case UPGRADE_PLAYER -> upgrade(id, "PLAYER", in.readInt(), in.readAllBytes());
                case UPGRADE_ENTITIES -> upgrade(id, "ENTITY_CHUNK", in.readInt(), in.readAllBytes());
                case UPGRADE_STRUCTURE -> upgrade(id, "STRUCTURE", in.readInt(), in.readAllBytes());
                case UPGRADE_THING -> {
                    byte kind = in.readByte();
                    int from = in.readInt();
                    byte[] thing = in.readAllBytes();
                    answer(id, fixers.thenApplyAsync(f -> f.thing(kind, thing, from), workers));
                }
                case UPGRADE_STATISTICS -> {
                    int from = in.readInt();
                    String json = new String(in.readAllBytes(), StandardCharsets.UTF_8);
                    answer(id, fixers.thenApplyAsync(f -> f.statistics(json, from).getBytes(StandardCharsets.UTF_8), workers));
                }
                case UPGRADE_FOLDER -> {
                    Path folder = Path.of(new String(in.readAllBytes(), StandardCharsets.UTF_8));
                    answer(id, fixers.thenApplyAsync(f -> run(() -> String.join("\n", Folder.upgrade(f, folder)).getBytes(StandardCharsets.UTF_8)), workers));
                }
                case REGISTRIES -> answer(id, place(text(in)).land.ask(Terrain::registries).thenApplyAsync(r -> run(() -> registries(r)), workers));
                case ORIGIN -> {
                    Place place = place(text(in));
                    answer(id, place.land.ask(terrain -> terrain.origin(place.dimension)).thenApply(at -> ByteBuffer.allocate(8).putInt(at[0]).putInt(at[1]).array()));
                }
                case SEARCH -> {
                    Place place = place(text(in));
                    Search wanted = new Search(in.readInt(), in.readInt(), in.readInt(), in.readBoolean(), text(in));
                    answer(id, place.land.ask(terrain -> terrain.search(place.dimension, wanted)));
                }
                case PAINT -> {
                    Place place = place(text(in));
                    Painter.Order wanted = new Painter.Order(in.readByte(), text(in), in.readInt(), in.readInt(), in.readInt(), in.readLong(), text(in),
                        in.readInt(), in.readBoolean(), in.readAllBytes());
                    answer(id, place.land.ask(terrain -> terrain.paint(place.dimension, wanted)));
                }
                case TREASURE -> {
                    Place place = place(text(in));
                    Treasure wanted = new Treasure(in.readInt(), in.readInt(), in.readInt(), in.readInt(), in.readBoolean(), in.readByte(), text(in));
                    answer(id, place.land.ask(terrain -> terrain.treasure(place.dimension, wanted)));
                }
                case CLOSE -> close(text(in));
                case AWAIT_CLOSED -> answer(id, endings.getOrDefault(text(in), ENDED).thenApply(nothing -> new byte[0]));
                default -> link.fail(id, "unknown request " + request.kind());
            }
        }
        for (Place place : places.values()) {
            place.land.leave();
        }
        for (Place place : places.values()) {
            place.land.close().join();
        }
        endings.values().forEach(CompletableFuture::join);
    }

    private void open(DataInputStream in) throws IOException {
        Object settings = Nbt.read(in.readNBytes(in.readInt()));
        Object level = Nbt.read(in.readNBytes(in.readInt()));
        Object seeds = Nbt.read(in.readNBytes(in.readInt()));
        Path datapacks = Path.of(text(in));
        Path scratch = Path.of(text(in));
        Map<String, Path> folders = new HashMap<>();
        for (int n = in.readInt(); n > 0; n--) {
            folders.put(text(in), Path.of(text(in)));
        }
        Map<String, String> names = new HashMap<>();
        for (int n = in.readInt(); n > 0; n--) {
            names.put(text(in), text(in));
        }
        CompletableFuture<?>[] before = names.keySet().stream().map(name -> endings.getOrDefault(name, ENDED)).toArray(CompletableFuture<?>[]::new);
        Land land = new Land(new World(settings, level, seeds, datapacks, scratch, folders), CompletableFuture.allOf(before));
        names.forEach((name, dimension) -> places.put(name, new Place(land, dimension)));
    }

    /** Ends a world with its last dimension. Its ending is listed until nothing is written any more. */
    private void close(String name) {
        Place place = places.remove(name);
        if (place != null && places.values().stream().noneMatch(other -> other.land == place.land)) {
            CompletableFuture<Void> ending = place.land.close();
            endings.put(name, ending);
            ending.whenComplete((nothing, problem) -> endings.remove(name, ending));
        }
    }

    private Place place(String name) {
        return places.getOrDefault(name, NOWHERE);
    }

    private static String text(DataInputStream in) throws IOException {
        return new String(in.readNBytes(in.readInt()), StandardCharsets.UTF_8);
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
    private CompletableFuture<byte[]> upgrade(Fixers f, String dimension, int from, boolean shallow, byte[] data) {
        Place place = places.get(dimension);
        Object chunk = f.chunk(Nbt.read(data), from, place == null ? dimension : place.dimension, place == null ? "" : place.land.world.generator(place.dimension));
        if (shallow) {
            Fixers.stayShallow(chunk, from);
        }
        if (!Fixers.lacksSteps(chunk)) {
            Fixers.finish(chunk);
            return CompletableFuture.completedFuture(Nbt.write(chunk));
        }
        if (place == null) {
            return CompletableFuture.failedFuture(new IOException("no world is open whose generator can complete the chunk"));
        }
        int x = (Integer) call(chunk, "getIntOr", "xPos", 0);
        int z = (Integer) call(chunk, "getIntOr", "zPos", 0);
        return place.land.ask(terrain -> terrain.chunk(place.dimension, x, z, true)).thenApplyAsync(made -> made.dimension().form.file(made.chunk()), workers);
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
