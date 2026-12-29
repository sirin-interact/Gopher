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

/** Makes chunks with nothing but the game's own chunk map and has it save them and all it has begun: folder, dimension, how many at once, places. */
final class Reference {
    public static void main(String[] arguments) throws Exception {
        Path folder = Path.of(arguments[0]);
        int most = Integer.parseInt(arguments[2]);
        Object settings = Nbt.read(Files.readAllBytes(folder.resolve("settings.nbt")));
        Object level = Nbt.read(Files.readAllBytes(folder.resolve("level.nbt")));
        Game game = new Game(new World(settings, level, null, folder.resolve("datapacks"), folder, Map.of()));
        for (Object candidate : game.levels()) {
            if (call(call(candidate, "dimension"), "identifier").toString().equals(arguments[1])) {
                make(call(candidate, "getChunkSource"), most, arguments[3].split(";"));
                call(get(candidate, "entityManager"), "saveAll");
            }
        }
        System.exit(0);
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
