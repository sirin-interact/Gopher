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
import java.util.concurrent.Semaphore;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;
import java.util.concurrent.locks.LockSupport;
import java.util.function.Predicate;
import java.util.function.Supplier;

/** Makes the chunks of a world. The game wants its levels on one thread, which only hands out work and collects it. */
final class Terrain {
    private static final long TICK = TimeUnit.MILLISECONDS.toNanos(50);
    private static final long PAUSE = TimeUnit.MILLISECONDS.toNanos(1);
    private static final long QUIET = TimeUnit.SECONDS.toNanos(5);
    /** So long nothing may happen to a chunk under way while no worker does anything. The rounds make sure that this thread had its turns. */
    private static final long STUCK = TimeUnit.MINUTES.toNanos(2);
    private static final int STUCK_ROUNDS = 5000;
    private static final long GAME = 200L << 20;
    private static final long THREAD = 24L << 20; // that each thread keeps for the noise
    private static final long WORLD = 48L << 20; // that every further world needs before it has chunks
    private static final long CHUNK = 90L << 10;
    private static final long FEWEST = 1024;
    /** What is left for worlds besides the game itself and the work under way. */
    private static final long ROOM = Runtime.getRuntime().maxMemory() - GAME - Integer.getInteger("max.bg.threads", 1) * THREAD;
    private static final int WORLDS = Math.clamp(ROOM / (WORLD + FEWEST * CHUNK), 1, 8);
    /** So long a world stays without work while there are others, or while others wait for its place. */
    private static final long REST = TimeUnit.SECONDS.toNanos(60);
    private static final long SHORT_REST = TimeUnit.SECONDS.toNanos(2);
    private static final Semaphore ROOMS = new Semaphore(WORLDS, true);
    private static final AtomicInteger RUNNING = new AtomicInteger();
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
    private final CompletableFuture<Void> before;
    private final Predicate<Terrain> rests;
    private Game game;
    private volatile boolean closing;
    private boolean full; // so that new requests have to wait until chunks have gone

    /** Starts when before is done. It asks rests whether it may end, once it has nothing to do. */
    Terrain(World world, CompletableFuture<Void> before, Predicate<Terrain> rests) {
        this.world = world;
        this.before = before;
        this.rests = rests;
        thread = new Thread(this::run, "terrain");
        thread.setDaemon(true);
        thread.start();
    }

    /** Finishes a chunk. An old one was finished in an earlier version. */
    CompletableFuture<Made> chunk(String dimension, int x, int z, boolean old) {
        return ask(() -> {
            Dimension found = dimensions.get(dimension);
            return found == null
                ? CompletableFuture.failedFuture(new IOException("the world has no dimension " + dimension))
                : found.request(x, z, old).thenApply(chunk -> new Made(found, chunk));
        });
    }

    /** Returns the position of the chunk around which the game looks for the spawn of a new world. */
    CompletableFuture<int[]> origin(String dimension) {
        return ask(() -> dimensions.containsKey(dimension)
            ? CompletableFuture.completedFuture(game.origin(dimension))
            : CompletableFuture.failedFuture(new IOException("the world has no dimension " + dimension)));
    }

    /** Returns where the nearest structure is and a map of its surroundings, or nothing when there is none near enough. */
    CompletableFuture<byte[]> treasure(String dimension, Treasure wanted) {
        return ask(() -> dimensions.containsKey(dimension)
            ? CompletableFuture.completedFuture(wanted.find(game.level(dimension)))
            : CompletableFuture.failedFuture(new IOException("the world has no dimension " + dimension)));
    }

    /** Returns where the nearest structure or biome is, or nothing when there is none near enough. */
    CompletableFuture<byte[]> search(String dimension, Search wanted) {
        return ask(() -> dimensions.containsKey(dimension)
            ? CompletableFuture.completedFuture(wanted.find(game.level(dimension)))
            : CompletableFuture.failedFuture(new IOException("the world has no dimension " + dimension)));
    }

    /** Returns what would be different if something were put into the world. */
    CompletableFuture<byte[]> paint(String dimension, Painter.Order order) {
        return ask(() -> {
            Dimension found = dimensions.get(dimension);
            if (found == null) {
                return CompletableFuture.failedFuture(new IOException("the world has no dimension " + dimension));
            }
            try {
                return CompletableFuture.completedFuture(found.paint(game.level(dimension), game.registries, order));
            } catch (Exception e) {
                return CompletableFuture.failedFuture(e);
            }
        });
    }

    private <T> CompletableFuture<T> ask(Supplier<CompletableFuture<T>> question) {
        CompletableFuture<CompletableFuture<T>> asked = new CompletableFuture<>();
        tasks.add(() -> asked.complete(question.get()));
        LockSupport.unpark(thread);
        return opened.thenCompose(nothing -> asked).thenCompose(answer -> answer);
    }

    CompletableFuture<Object> registries() {
        return ask(() -> CompletableFuture.completedFuture(game.registries));
    }

    boolean isLeaving() {
        return closing;
    }

    /** Must not run at the same time as a question. */
    boolean leaveIfFree() {
        closing |= tasks.isEmpty();
        return closing;
    }

    /** Has the chunks written that are only begun, so that the next run can go on with them. */
    void leave() {
        closing = true;
        LockSupport.unpark(thread);
    }

    CompletableFuture<Void> closed() {
        return closed;
    }

    private void run() {
        before.join();
        ROOMS.acquireUninterruptibly();
        RUNNING.incrementAndGet();
        try {
            live();
        } finally {
            RUNNING.decrementAndGet();
            ROOMS.release();
            closed.complete(null);
        }
    }

    private void live() {
        if (closing) {
            opened.completeExceptionally(new IOException("the world is not open any more"));
            return;
        }
        try {
            open();
        } catch (Throwable e) {
            opened.completeExceptionally(e);
            return;
        }
        opened.complete(null);
        try {
            work();
            save();
            game.close();
            dimensions.values().forEach(Dimension::close);
        } catch (Throwable e) {
            Main.crash(e);
        }
    }

    private void open() throws IOException {
        game = new Game(world);
        for (Object level : game.levels()) {
            String name = Game.nameOf(level);
            Path folder = world.folders().get(name);
            if (folder != null) {
                Object seeds = Nbt.compound(world.seeds(), name);
                if (seeds != null) {
                    new Seeds(seeds).sow(level);
                }
                dimensions.put(name, new Dimension(level, game.registries, game.access, folder));
            }
        }
        for (Dimension dimension : dimensions.values()) {
            dimension.sweep();
        }
    }

    private void work() throws IOException {
        long ticked = System.nanoTime();
        long worked = ticked;
        long moved = ticked;
        int rounds = 0;
        boolean kept = true;
        while (!closing) {
            boolean moves = step();
            long now = System.nanoTime();
            if (now - ticked >= TICK) {
                ticked = now;
                tick(false);
            }
            if (moves) {
                moved = now;
                rounds = 0;
            }
            if (moves || isBusy()) {
                worked = now;
                kept = false;
                if (++rounds > STUCK_ROUNDS && now - moved > STUCK) {
                    if (!isComputing()) {
                        Main.crash(new IllegalStateException("the generator is stuck"));
                    }
                    moved = now;
                    rounds = 0;
                }
            } else if (!kept && now - worked > QUIET) {
                dimensions.values().forEach(Dimension::keep);
                kept = true;
            } else if (now - worked > (ROOMS.hasQueuedThreads() ? SHORT_REST : REST) && RUNNING.get() > 1 && rests.test(this)) {
                return;
            }
            if (!moves) {
                LockSupport.parkNanos(this, now - worked < TICK ? PAUSE : TICK);
            }
        }
    }

    /** Reports whether a worker of the game is at work. On a busy machine one step can take minutes, because everybody else goes first. */
    private static boolean isComputing() {
        for (Thread thread : Thread.getAllStackTraces().keySet()) {
            if (thread.getName().contains("Worker") && thread.getState() == Thread.State.RUNNABLE) {
                return true;
            }
        }
        return false;
    }

    private boolean isBusy() {
        for (Dimension dimension : dimensions.values()) {
            if (dimension.isBusy()) {
                return true;
            }
        }
        return false;
    }

    private boolean step() {
        boolean busy = false;
        for (Runnable task = full ? null : tasks.poll(); task != null; task = tasks.poll()) {
            task.run();
            busy = true;
        }
        for (Dimension dimension : dimensions.values()) {
            busy |= dimension.poll();
        }
        check();
        return busy;
    }

    private int size() {
        return dimensions.values().stream().mapToInt(Dimension::size).sum();
    }

    /** How many chunks this world may keep. */
    private static long most() {
        long worlds = Math.max(RUNNING.get(), 1);
        return Math.max((ROOM - (worlds - 1) * WORLD) / CHUNK / worlds, FEWEST);
    }

    private void tick(boolean leaving) throws IOException {
        int size = size();
        long most = most();
        full = false;
        for (Dimension dimension : dimensions.values()) {
            dimension.tick(leaving, size > most);
            full |= size > most + most / 8 && dimension.willLetGo();
        }
        ((Queue<?>) get(game.server, "pendingRunnables")).clear(); // points of interest for villagers, which the core finds by itself
    }

    private void save() throws IOException {
        long until = System.nanoTime() + CLOSING;
        while (!dimensions.values().stream().allMatch(Dimension::isEmpty) && System.nanoTime() < until) {
            tick(true);
            if (!step()) {
                LockSupport.parkNanos(this, PAUSE);
            }
        }
        for (Dimension dimension : dimensions.values()) {
            dimension.flush();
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
