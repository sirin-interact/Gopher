package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.game;
import static gopher.helper.Reflect.get;
import static gopher.helper.Reflect.getStatic;

import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.locks.LockSupport;

/** Makes chunks with nothing but the game's own chunk map and has it save them and all it has begun: how many at once, and folder, dimension, places of each land. */
final class Reference {
    public static void main(String[] arguments) throws Exception {
        int most = Integer.parseInt(arguments[0]);
        Game game = null;
        for (int i = 1; i < arguments.length; i += 3) {
            if (i == 1 || !arguments[i].equals(arguments[i - 3])) {
                if (game != null) {
                    game.close();
                }
                game = open(Path.of(arguments[i]));
            }
            Object level = game.level(arguments[i + 1]);
            make(call(level, "getChunkSource"), most, arguments[i + 2].split(";"));
            call(get(level, "entityManager"), "saveAll");
        }
        System.exit(0);
    }

    private static Game open(Path folder) throws Exception {
        Object settings = Nbt.read(Files.readAllBytes(folder.resolve("settings.nbt")));
        Object level = Nbt.read(Files.readAllBytes(folder.resolve("level.nbt")));
        return new Game(new World(settings, level, null, folder.resolve("datapacks"), folder, Map.of()));
    }

    private static void make(Object chunks, int most, String[] places) {
        Object full = getStatic(game("world.level.chunk.status.ChunkStatus"), "FULL");
        List<CompletableFuture<?>> asked = new ArrayList<>();
        for (String place : places) {
            String[] at = place.split(",");
            asked.add((CompletableFuture<?>) call(chunks, "getChunkFuture", Integer.parseInt(at[0]), Integer.parseInt(at[1]), full, true));
            wait(chunks, asked, most - 1);
        }
        wait(chunks, asked, 0);
        Object map = get(chunks, "chunkMap");
        for (Object holder : ((Map<?, ?>) get(map, "visibleChunkMap")).values()) {
            Object chunk = call(holder, "getLatestChunk");
            if (chunk != null) {
                call(map, "save", chunk);
            }
        }
        ((CompletableFuture<?>) call(get(map, "worker"), "synchronize", true)).join();
    }

    private static void wait(Object chunks, List<CompletableFuture<?>> asked, int most) {
        while (asked.stream().filter(chunk -> !chunk.isDone()).count() > most) {
            if (!(Boolean) call(chunks, "pollTask")) {
                LockSupport.parkNanos(100_000);
            }
        }
    }
}
