package gopher.helper;

import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

/** Closes a world right after its first chunk, while the worker that has made it is held up: the folder of the world, and the one for what is begun. */
final class Farewell {
    private static final String OVERWORLD = "minecraft:overworld";

    public static void main(String[] arguments) throws Exception {
        Path folder = Path.of(arguments[0]);
        Object settings = Nbt.read(Files.readAllBytes(folder.resolve("settings.nbt")));
        Object level = Nbt.read(Files.readAllBytes(folder.resolve("level.nbt")));
        World world = new World(settings, level, level, folder.resolve("datapacks"), Path.of(arguments[1]), Map.of(OVERWORLD, folder.resolve("land")));
        Terrain terrain = new Terrain(world, CompletableFuture.completedFuture(null), asking -> false);
        terrain.registries().join();
        CountDownLatch made = new CountDownLatch(1);
        terrain.chunk(OVERWORLD, 1, 1, false).thenAccept(chunk -> {
            made.countDown();
            pause();
        });
        made.await();
        terrain.leave();
        terrain.closed().join();
        System.exit(0);
    }

    private static void pause() {
        try {
            TimeUnit.SECONDS.sleep(3);
        } catch (InterruptedException e) {
            throw new IllegalStateException(e);
        }
    }
}
