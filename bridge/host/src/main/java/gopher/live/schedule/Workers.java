package gopher.live.schedule;

import gopher.boot.HostContext;
import gopher.live.Live;
import gopher.live.world.Edits;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import org.bukkit.plugin.Plugin;
import org.bukkit.scheduler.BukkitWorker;

/** The threads for tasks beside the server thread. */
final class Workers {
    public record Worker(Task task, Thread thread) implements BukkitWorker {
        @Override
        public int getTaskId() {
            return task.id();
        }

        @Override
        public Plugin getOwner() {
            return task.getOwningPlugin();
        }

        @Override
        public Thread getThread() {
            return thread;
        }
    }

    private static final long PATIENCE_SECONDS = 5;

    private final AtomicInteger lastThread = new AtomicInteger();
    private final Map<Thread, Worker> busy = new ConcurrentHashMap<>();
    private final ExecutorService pool = Executors.newCachedThreadPool(this::thread);

    /** The loader of whichever plugin came first must not stay in the thread. */
    private Thread thread(Runnable work) {
        Thread thread = new Thread(work, "Craft Scheduler Thread - " + lastThread.incrementAndGet());
        thread.setContextClassLoader(HostContext.current().loader());
        thread.setDaemon(true);
        return thread;
    }

    void start(Task task) {
        handOver();
        try {
            pool.execute(() -> run(task));
        } catch (RejectedExecutionException stopping) {
            task.cancel();
        }
    }

    /** A task of another thread finds in the core what the server thread has done before it. */
    static void handOver() {
        if (Live.onServerThread()) {
            Edits.flush();
        }
    }

    void run(Task task) {
        Thread thread = Thread.currentThread();
        String name = thread.getName();
        thread.setName(name + " - " + task.getOwningPlugin().getName());
        busy.put(thread, new Worker(task, thread));
        try {
            task.run();
        } finally {
            busy.remove(thread);
            thread.setName(name);
            Thread.interrupted();
        }
    }

    List<BukkitWorker> busy() {
        return List.copyOf(busy.values());
    }

    boolean isBusyWith(int task) {
        return busy.values().stream().anyMatch(worker -> worker.getTaskId() == task);
    }

    /** Waits for running tasks, because an interrupt would close the files that they write. */
    void stop() {
        pool.shutdown();
        try {
            if (!pool.awaitTermination(PATIENCE_SECONDS, TimeUnit.SECONDS)) {
                busy.values().stream().map(worker -> worker.getOwner().getName()).distinct().forEach(name ->
                        Live.logger().warning(name + " has a task that does not end. The server stops without it"));
            }
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
        pool.shutdownNow();
    }
}
