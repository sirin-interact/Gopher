package gopher.live.schedule;

import gopher.boot.HostContext;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.atomic.AtomicInteger;
import org.bukkit.plugin.Plugin;
import org.bukkit.scheduler.BukkitWorker;

/** The threads for tasks beside the server thread. */
final class Workers {
    private record Worker(Task task, Thread thread) implements BukkitWorker {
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
        try {
            pool.execute(() -> run(task));
        } catch (RejectedExecutionException stopping) {
            task.cancel();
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

    void stop() {
        pool.shutdownNow();
    }
}
