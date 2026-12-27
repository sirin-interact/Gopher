package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.game;
import static gopher.helper.Reflect.get;
import static gopher.helper.Reflect.getStatic;

import gopher.helper.ChunkForm.Finished;
import java.io.IOException;
import java.nio.file.Path;
import java.util.HashMap;
import java.util.Map;
import java.util.Queue;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicReference;
import java.util.concurrent.locks.LockSupport;
import java.util.function.Supplier;

/** Makes the chunks of a world. The game wants its levels on one thread, which only hands out work and collects it. */
final class Terrain {
    private static final long TICK = TimeUnit.MILLISECONDS.toNanos(50);
    private static final long PAUSE = TimeUnit.MILLISECONDS.toNanos(1);
    private static final long CLOSING = TimeUnit.SECONDS.toNanos(20);

    /** A finished chunk and the dimension that can write it. */
    record Made(Dimension dimension, Finished chunk) {
    }

    private final World world;
    private final Thread thread;
    private final Queue<Runnable> tasks = new ConcurrentLinkedQueue<>();
    private final CompletableFuture<Void> opened = new CompletableFuture<>();
    private final CompletableFuture<Void> closed = new CompletableFuture<>();
    private final Map<String, Dimension> dimensions = new HashMap<>();
    private Game game;
    private volatile boolean closing;

    Terrain(World world) {
        this.world = world;
        thread = new Thread(this::run, "terrain");
        thread.setDaemon(true);
        thread.start();
    }

    CompletableFuture<Made> chunk(String dimension, int x, int z) {
        return opened.thenCompose(nothing -> {
            CompletableFuture<CompletableFuture<Made>> asked = new CompletableFuture<>();
            tasks.add(() -> {
                Dimension found = dimensions.get(dimension);
                asked.complete(found == null
                    ? CompletableFuture.failedFuture(new IOException("the world has no dimension " + dimension))
                    : found.request(x, z).thenApply(chunk -> new Made(found, chunk)));
            });
            LockSupport.unpark(thread);
            return asked.thenCompose(made -> made);
        });
    }

    CompletableFuture<Object> registries() {
        return opened.thenApply(nothing -> game.registries);
    }

    /** Writes the chunks that are only begun, so that the next run can go on with them. */
    void close() {
        closing = true;
        LockSupport.unpark(thread);
        closed.join();
    }

    private void run() {
        try {
            open();
        } catch (Throwable e) {
            opened.completeExceptionally(e);
            closed.complete(null);
            return;
        }
        opened.complete(null);
        try {
            work();
            save();
        } catch (Throwable e) {
            Main.crash(e);
        }
        closed.complete(null);
    }

    private void open() throws IOException {
        game = new Game(world);
        for (Object level : game.levels()) {
            String name = call(call(level, "dimension"), "identifier").toString();
            Path folder = world.folders().get(name);
            if (folder != null) {
                dimensions.put(name, new Dimension(level, game.registries, game.access, folder));
            }
        }
        for (Dimension dimension : dimensions.values()) {
            dimension.sweep();
        }
    }

    private void work() throws IOException {
        long last = System.nanoTime();
        while (!closing) {
            boolean busy = step();
            long now = System.nanoTime();
            if (now - last >= TICK) {
                last = now;
                tick(false);
            }
            if (!busy) {
                LockSupport.parkNanos(this, PAUSE);
            }
        }
    }

    private boolean step() {
        boolean busy = false;
        for (Runnable task = tasks.poll(); task != null; task = tasks.poll()) {
            task.run();
            busy = true;
        }
        for (Dimension dimension : dimensions.values()) {
            busy |= dimension.poll();
        }
        check();
        return busy;
    }

    private void tick(boolean leaving) throws IOException {
        for (Dimension dimension : dimensions.values()) {
            dimension.tick(leaving);
        }
        ((Queue<?>) get(game.server, "pendingRunnables")).clear(); // points of interest for villagers, which the core finds by itself
    }

    private void save() throws IOException {
        long until = System.nanoTime() + CLOSING;
        boolean empty = false;
        while (!empty && System.nanoTime() < until) {
            tick(true);
            if (!step()) {
                LockSupport.parkNanos(this, PAUSE);
            }
            empty = true;
            for (Dimension dimension : dimensions.values()) {
                empty &= dimension.isEmpty();
            }
        }
        for (Dimension dimension : dimensions.values()) {
            dimension.flush().join();
        }
    }

    /** The game keeps an exception of a generator for the server to die of. The chunk would never come. */
    private static void check() {
        Class<?> loop = game("util.thread.BlockableEventLoop");
        Object report = null;
        if (Reflect.hasField(loop, "delayedCrash")) {
            Supplier<?> delayed = (Supplier<?>) getStatic(loop, "delayedCrash");
            report = delayed == null ? null : call(delayed.get(), "getException");
        } else {
            report = ((AtomicReference<?>) getStatic(game("server.MinecraftServer"), "fatalException")).get();
        }
        if (report != null) {
            Main.crash((Throwable) report);
        }
    }
}
