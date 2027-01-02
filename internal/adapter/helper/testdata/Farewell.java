package gopher.helper;

import static gopher.helper.Reflect.get;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.Map;
import java.util.Queue;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

/**
 * Closes a world right after its first chunk, while the worker that has made it is held up, and asks for the chunk again afterwards, as somebody
 * does who has lost it: the folder of the world, and the one for what is begun.
 */
final class Farewell {
    private static final String OVERWORLD = "minecraft:overworld";

    public static void main(String[] arguments) throws Exception {
        Path folder = Path.of(arguments[0]);
        Object settings = Nbt.read(Files.readAllBytes(folder.resolve("settings.nbt")));
        Object level = Nbt.read(Files.readAllBytes(folder.resolve("level.nbt")));
        World world = new World(settings, level, level, folder.resolve("datapacks"), Path.of(arguments[1]), Map.of(OVERWORLD, folder.resolve("land")));
        Terrain first = new Terrain(world, CompletableFuture.completedFuture(null), asking -> false);
        first.registries().join();
        CountDownLatch made = new CountDownLatch(1);
        first.chunk(OVERWORLD, 1, 1, false).thenAccept(chunk -> {
            made.countDown();
            pause();
        });
        made.await();
        first.leave();

        Terrain second = new Terrain(world, first.closed(), asking -> false);
        second.chunk(OVERWORLD, 1, 1, false).join();
        forgetWhileANeighbourIsMade(second);
        second.chunk(OVERWORLD, 1, 1, false).join();
        second.leave();
        second.closed().join();
        System.exit(0);
    }

    private static void forgetWhileANeighbourIsMade(Terrain terrain) {
        @SuppressWarnings("unchecked")
        Dimension dimension = ((Map<String, Dimension>) get(terrain, "dimensions")).get(OVERWORLD);
        @SuppressWarnings("unchecked")
        Queue<Runnable> tasks = (Queue<Runnable>) get(terrain, "tasks");
        tasks.add(() -> {
            try {
                dimension.request(2, 1, false, List.of());
                dimension.tick(false, true);
            } catch (IOException e) {
                throw new IllegalStateException(e);
            }
        });
    }

    private static void pause() {
        try {
            TimeUnit.SECONDS.sleep(3);
        } catch (InterruptedException e) {
            throw new IllegalStateException(e);
        }
    }
}
