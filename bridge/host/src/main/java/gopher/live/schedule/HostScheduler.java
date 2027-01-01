package gopher.live.schedule;

import gopher.live.Live;
import io.papermc.paper.threadedregions.scheduler.ScheduledTask;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.Callable;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.Executor;
import java.util.concurrent.Future;
import java.util.concurrent.FutureTask;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;
import java.util.function.Consumer;
import org.bukkit.Bukkit;
import org.bukkit.plugin.Plugin;
import org.bukkit.scheduler.BukkitRunnable;
import org.bukkit.scheduler.BukkitScheduler;
import org.bukkit.scheduler.BukkitTask;
import org.bukkit.scheduler.BukkitWorker;

/** The scheduler that counts in ticks. */
public final class HostScheduler implements BukkitScheduler {
    private static final int ONCE = 0;
    private static final int NOT_STARTED = -1;

    private final TickQueue queue;
    private final Workers workers;

    HostScheduler(TickQueue queue, Workers workers) {
        this.queue = queue;
        this.workers = workers;
    }

    private Task add(Plugin plugin, Runnable action, boolean sync, long delay, long period) {
        if (action == null) {
            throw new IllegalArgumentException("nothing to run");
        }
        return add(plugin, new Task.Code(action, task -> action.run()), sync, delay, period);
    }

    private Task add(Plugin plugin, Consumer<? super BukkitTask> action, boolean sync, long delay, long period) {
        if (action == null) {
            throw new IllegalArgumentException("nothing to run");
        }
        return add(plugin, new Task.Code(action, task -> action.accept(task.view())), sync, delay, period);
    }

    /**
     * Work for other threads starts with a tick, too. Plugins finish what the work needs in the time until then, although
     * nobody promises it to them. When the server stops, there are no more ticks to wait for.
     */
    private Task add(Plugin plugin, Task.Code action, boolean sync, long delay, long period) {
        if (sync || delay > 0 || period > 0 || !Bukkit.isStopping()) {
            return queue.add(BukkitScheduler.class, plugin, action, sync, delay, period);
        }
        Task task = new Task(queue.nextId(), BukkitScheduler.class, plugin, action, false, 0, ONCE);
        queue.enter(task);
        workers.start(task);
        return task;
    }

    /** A period below one tick means every tick, and a negative one means once. */
    private static long repeating(long period) {
        return period < 0 ? ONCE : Math.max(1, period);
    }

    private static UnsupportedOperationException useRunnable(String method) {
        return new UnsupportedOperationException("call " + method + " on the BukkitRunnable itself");
    }

    @Override
    public BukkitTask runTask(Plugin plugin, Runnable action) {
        return add(plugin, action, true, 0, ONCE).view();
    }

    @Override
    public void runTask(Plugin plugin, Consumer<? super BukkitTask> action) {
        add(plugin, action, true, 0, ONCE);
    }

    @Override
    @SuppressWarnings("deprecation")
    public BukkitTask runTask(Plugin plugin, BukkitRunnable action) {
        throw useRunnable("runTask(Plugin)");
    }

    @Override
    public BukkitTask runTaskAsynchronously(Plugin plugin, Runnable action) {
        return add(plugin, action, false, 0, ONCE).view();
    }

    @Override
    public void runTaskAsynchronously(Plugin plugin, Consumer<? super BukkitTask> action) {
        add(plugin, action, false, 0, ONCE);
    }

    @Override
    @SuppressWarnings("deprecation")
    public BukkitTask runTaskAsynchronously(Plugin plugin, BukkitRunnable action) {
        throw useRunnable("runTaskAsynchronously(Plugin)");
    }

    @Override
    public BukkitTask runTaskLater(Plugin plugin, Runnable action, long delay) {
        return add(plugin, action, true, delay, ONCE).view();
    }

    @Override
    public void runTaskLater(Plugin plugin, Consumer<? super BukkitTask> action, long delay) {
        add(plugin, action, true, delay, ONCE);
    }

    @Override
    @SuppressWarnings("deprecation")
    public BukkitTask runTaskLater(Plugin plugin, BukkitRunnable action, long delay) {
        throw useRunnable("runTaskLater(Plugin, long)");
    }

    @Override
    public BukkitTask runTaskLaterAsynchronously(Plugin plugin, Runnable action, long delay) {
        return add(plugin, action, false, delay, ONCE).view();
    }

    @Override
    public void runTaskLaterAsynchronously(Plugin plugin, Consumer<? super BukkitTask> action, long delay) {
        add(plugin, action, false, delay, ONCE);
    }

    @Override
    @SuppressWarnings("deprecation")
    public BukkitTask runTaskLaterAsynchronously(Plugin plugin, BukkitRunnable action, long delay) {
        throw useRunnable("runTaskLaterAsynchronously(Plugin, long)");
    }

    @Override
    public BukkitTask runTaskTimer(Plugin plugin, Runnable action, long delay, long period) {
        return add(plugin, action, true, delay, repeating(period)).view();
    }

    @Override
    public void runTaskTimer(Plugin plugin, Consumer<? super BukkitTask> action, long delay, long period) {
        add(plugin, action, true, delay, repeating(period));
    }

    @Override
    @SuppressWarnings("deprecation")
    public BukkitTask runTaskTimer(Plugin plugin, BukkitRunnable action, long delay, long period) {
        throw useRunnable("runTaskTimer(Plugin, long, long)");
    }

    @Override
    public BukkitTask runTaskTimerAsynchronously(Plugin plugin, Runnable action, long delay, long period) {
        return add(plugin, action, false, delay, repeating(period)).view();
    }

    @Override
    public void runTaskTimerAsynchronously(
            Plugin plugin, Consumer<? super BukkitTask> action, long delay, long period) {
        add(plugin, action, false, delay, repeating(period));
    }

    @Override
    @SuppressWarnings("deprecation")
    public BukkitTask runTaskTimerAsynchronously(Plugin plugin, BukkitRunnable action, long delay, long period) {
        throw useRunnable("runTaskTimerAsynchronously(Plugin, long, long)");
    }

    @Override
    public int scheduleSyncDelayedTask(Plugin plugin, Runnable action) {
        return scheduleSyncDelayedTask(plugin, action, 0);
    }

    @Override
    public int scheduleSyncDelayedTask(Plugin plugin, Runnable action, long delay) {
        return add(plugin, action, true, delay, ONCE).id();
    }

    @Override
    @SuppressWarnings("deprecation")
    public int scheduleSyncDelayedTask(Plugin plugin, BukkitRunnable action) {
        throw useRunnable("runTask(Plugin)");
    }

    @Override
    @SuppressWarnings("deprecation")
    public int scheduleSyncDelayedTask(Plugin plugin, BukkitRunnable action, long delay) {
        throw useRunnable("runTaskLater(Plugin, long)");
    }

    @Override
    public int scheduleSyncRepeatingTask(Plugin plugin, Runnable action, long delay, long period) {
        return add(plugin, action, true, delay, repeating(period)).id();
    }

    @Override
    @SuppressWarnings("deprecation")
    public int scheduleSyncRepeatingTask(Plugin plugin, BukkitRunnable action, long delay, long period) {
        throw useRunnable("runTaskTimer(Plugin, long, long)");
    }

    @Override
    @SuppressWarnings("deprecation")
    public int scheduleAsyncDelayedTask(Plugin plugin, Runnable action) {
        return scheduleAsyncDelayedTask(plugin, action, 0);
    }

    @Override
    @SuppressWarnings("deprecation")
    public int scheduleAsyncDelayedTask(Plugin plugin, Runnable action, long delay) {
        return add(plugin, action, false, delay, ONCE).id();
    }

    @Override
    @SuppressWarnings("deprecation")
    public int scheduleAsyncRepeatingTask(Plugin plugin, Runnable action, long delay, long period) {
        return add(plugin, action, false, delay, repeating(period)).id();
    }

    /** Runs in the next tick, or as soon as the server thread waits for it, because then no tick would ever come. */
    private static final class SyncCall<T> extends FutureTask<T> {
        private volatile boolean begun;

        SyncCall(Callable<T> action) {
            super(action);
        }

        @Override
        public void run() {
            begun = true;
            super.run();
        }

        /** Nobody will run it any more. Whoever waits hears that. */
        void over() {
            if (!begun) {
                cancel(false);
            }
        }

        private void runIfNobodyElseCan() {
            if (Live.onServerThread()) {
                run();
            }
        }

        @Override
        public T get() throws InterruptedException, ExecutionException {
            runIfNobodyElseCan();
            return super.get();
        }

        @Override
        public T get(long timeout, TimeUnit unit) throws InterruptedException, ExecutionException, TimeoutException {
            runIfNobodyElseCan();
            return super.get(timeout, unit);
        }
    }

    @Override
    public <T> Future<T> callSyncMethod(Plugin plugin, Callable<T> action) {
        SyncCall<T> call = new SyncCall<>(action);
        queue.call(BukkitScheduler.class, plugin, new Task.Code(call, task -> call.run()), call::over);
        return call;
    }

    @Override
    public void cancelTask(int id) {
        Task task = queue.find(id);
        if (task != null) {
            task.view().cancel();
        }
    }

    @Override
    public void cancelTasks(Plugin plugin) {
        if (plugin == null) {
            throw new IllegalArgumentException("no plugin");
        }
        queue.cancel(BukkitScheduler.class, plugin);
    }

    @Override
    public boolean isCurrentlyRunning(int id) {
        Task task = queue.find(id);
        return task != null && task.getExecutionState() == ScheduledTask
                .ExecutionState.RUNNING || workers.isBusyWith(id);
    }

    @Override
    public boolean isQueued(int id) {
        Task task = id == NOT_STARTED ? null : queue.find(id);
        return task != null && !task.isCancelled();
    }

    @Override
    public List<BukkitWorker> getActiveWorkers() {
        return workers.busy();
    }

    @Override
    public List<BukkitTask> getPendingTasks() {
        List<BukkitTask> pending = new ArrayList<>();
        for (Task task : queue.all()) {
            if (!task.isCancelled()) {
                pending.add(task.view());
            }
        }
        return pending;
    }

    @Override
    public Executor getMainThreadExecutor(Plugin plugin) {
        return action -> runTask(plugin, action);
    }
}
