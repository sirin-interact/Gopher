package gopher.scenario;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.concurrent.Callable;
import java.util.concurrent.ConcurrentSkipListMap;
import java.util.concurrent.Executor;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.FutureTask;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.Consumer;
import java.util.logging.Level;
import org.bukkit.Bukkit;
import org.bukkit.plugin.IllegalPluginAccessException;
import org.bukkit.plugin.Plugin;
import org.bukkit.scheduler.BukkitScheduler;
import org.bukkit.scheduler.BukkitTask;

/** Runs tasks when a tick is due, async ones on a pool. */
public abstract class FakeScheduler implements BukkitScheduler {
    private static final long ONCE = -1;

    private final AtomicInteger ids = new AtomicInteger();
    private final Map<Integer, Task> tasks = new ConcurrentSkipListMap<>();
    private final ExecutorService pool = Executors.newCachedThreadPool(task -> new Thread(task, "Scheduler thread"));
    private volatile long now;

    private final class Task implements BukkitTask {
        private final int id = ids.incrementAndGet();
        private final Plugin owner;
        private final Runnable action;
        private final boolean sync;
        private final long period;
        private volatile long due;
        private volatile boolean cancelled;
        private volatile boolean running;

        Task(Plugin owner, Runnable action, boolean sync, long delay, long period) {
            this.owner = owner;
            this.action = action;
            this.sync = sync;
            this.period = period;
            due = now + Math.max(delay, 1);
        }

        void run() {
            running = true;
            try {
                action.run();
            } catch (Throwable e) {
                owner.getLogger().log(Level.WARNING, "Task " + id + " failed", e);
            } finally {
                running = false;
            }
        }

        @Override
        public int getTaskId() {
            return id;
        }

        @Override
        public Plugin getOwner() {
            return owner;
        }

        @Override
        public boolean isSync() {
            return sync;
        }

        @Override
        public boolean isCancelled() {
            return cancelled;
        }

        @Override
        public void cancel() {
            cancelled = true;
            tasks.remove(id);
        }
    }

    void tick() {
        now++;
        for (Task task : tasks.values()) {
            if (task.due > now || task.cancelled) {
                continue;
            }
            if (task.period >= 0) {
                task.due = now + Math.max(1, task.period);
            } else {
                tasks.remove(task.id);
            }
            if (task.sync) {
                task.run();
            } else {
                pool.execute(task::run);
            }
        }
    }

    void stop() {
        pool.shutdownNow();
    }

    private Task add(Plugin plugin, Runnable action, boolean sync, long delay, long period) {
        if (!plugin.isEnabled()) {
            throw new IllegalPluginAccessException("Plugin attempted to register task while disabled");
        }
        Task task = new Task(plugin, action, sync, delay, period);
        if (!sync && delay <= 0 && period < 0) {
            pool.execute(task::run);
        } else {
            tasks.put(task.id, task);
        }
        return task;
    }

    private void addConsumer(Plugin plugin, Consumer<? super BukkitTask> action, boolean sync, long delay, long period) {
        Task[] self = new Task[1];
        self[0] = add(plugin, () -> action.accept(self[0]), sync, Math.max(delay, 1), period);
    }

    @Override
    public BukkitTask runTask(Plugin plugin, Runnable action) {
        return add(plugin, action, true, 0, ONCE);
    }

    @Override
    public void runTask(Plugin plugin, Consumer<? super BukkitTask> action) {
        addConsumer(plugin, action, true, 0, ONCE);
    }

    @Override
    public BukkitTask runTaskAsynchronously(Plugin plugin, Runnable action) {
        return add(plugin, action, false, 0, ONCE);
    }

    @Override
    public void runTaskAsynchronously(Plugin plugin, Consumer<? super BukkitTask> action) {
        addConsumer(plugin, action, false, 0, ONCE);
    }

    @Override
    public BukkitTask runTaskLater(Plugin plugin, Runnable action, long delay) {
        return add(plugin, action, true, delay, ONCE);
    }

    @Override
    public void runTaskLater(Plugin plugin, Consumer<? super BukkitTask> action, long delay) {
        addConsumer(plugin, action, true, delay, ONCE);
    }

    @Override
    public BukkitTask runTaskLaterAsynchronously(Plugin plugin, Runnable action, long delay) {
        return add(plugin, action, false, delay, ONCE);
    }

    @Override
    public void runTaskLaterAsynchronously(Plugin plugin, Consumer<? super BukkitTask> action, long delay) {
        addConsumer(plugin, action, false, delay, ONCE);
    }

    @Override
    public BukkitTask runTaskTimer(Plugin plugin, Runnable action, long delay, long period) {
        return add(plugin, action, true, delay, period);
    }

    @Override
    public void runTaskTimer(Plugin plugin, Consumer<? super BukkitTask> action, long delay, long period) {
        addConsumer(plugin, action, true, delay, period);
    }

    @Override
    public BukkitTask runTaskTimerAsynchronously(Plugin plugin, Runnable action, long delay, long period) {
        return add(plugin, action, false, delay, period);
    }

    @Override
    public void runTaskTimerAsynchronously(
            Plugin plugin, Consumer<? super BukkitTask> action, long delay, long period) {
        addConsumer(plugin, action, false, delay, period);
    }

    @Override
    public int scheduleSyncDelayedTask(Plugin plugin, Runnable action) {
        return runTask(plugin, action).getTaskId();
    }

    @Override
    public int scheduleSyncDelayedTask(Plugin plugin, Runnable action, long delay) {
        return runTaskLater(plugin, action, delay).getTaskId();
    }

    @Override
    public int scheduleSyncRepeatingTask(Plugin plugin, Runnable action, long delay, long period) {
        return runTaskTimer(plugin, action, delay, period).getTaskId();
    }

    @Override
    public <T> Future<T> callSyncMethod(Plugin plugin, Callable<T> action) {
        FutureTask<T> result = new FutureTask<>(action);
        if (Bukkit.isPrimaryThread()) {
            result.run();
        } else {
            runTask(plugin, result);
        }
        return result;
    }

    @Override
    public void cancelTask(int id) {
        Task task = tasks.get(id);
        if (task != null) {
            task.cancel();
        }
    }

    @Override
    public void cancelTasks(Plugin plugin) {
        for (Task task : tasks.values()) {
            if (task.owner == plugin) {
                task.cancel();
            }
        }
    }

    @Override
    public boolean isQueued(int id) {
        return tasks.containsKey(id);
    }

    @Override
    public boolean isCurrentlyRunning(int id) {
        Task task = tasks.get(id);
        return task != null && task.running;
    }

    @Override
    public List<BukkitTask> getPendingTasks() {
        return new ArrayList<>(tasks.values());
    }

    @Override
    public Executor getMainThreadExecutor(Plugin plugin) {
        return action -> runTask(plugin, action);
    }
}
