package gopher.live.schedule;

import gopher.boot.HostContext;
import io.papermc.paper.threadedregions.scheduler.AsyncScheduler;
import io.papermc.paper.threadedregions.scheduler.ScheduledTask;
import java.util.concurrent.Future;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.ScheduledThreadPoolExecutor;
import java.util.concurrent.TimeUnit;
import java.util.function.Consumer;
import org.bukkit.plugin.Plugin;

/** The scheduler that counts in real time and runs beside the server thread. */
public final class TimedTasks implements AsyncScheduler {
    private final TickQueue queue;
    private final Workers workers;
    private final ScheduledThreadPoolExecutor clock = new ScheduledThreadPoolExecutor(1, work -> {
        Thread thread = new Thread(work, "Craft Async Scheduler Management Thread");
        thread.setContextClassLoader(HostContext.current().loader());
        thread.setDaemon(true);
        return thread;
    });

    TimedTasks(TickQueue queue, Workers workers) {
        this.queue = queue;
        this.workers = workers;
        clock.setRemoveOnCancelPolicy(true);
    }

    private ScheduledTask add(Plugin plugin, Consumer<ScheduledTask> action, long delay, long period, TimeUnit unit) {
        if (action == null) {
            throw new IllegalArgumentException("no task");
        }
        if (delay < 0) {
            throw new IllegalArgumentException("a delay cannot be negative");
        }
        Task task = new Task(queue.nextId(), AsyncScheduler.class, plugin, action::accept, false, 0, unit.toNanos(period));
        queue.enter(task);
        after(task, unit.toNanos(delay));
        return task;
    }

    /** Start tick-based timers on the same management thread as wall-clock timers.
     * The tick queue alone sets the next due tick, even while this run is busy. */
    void dispatch(Task task) {
        Workers.handOver();
        try {
            clock.execute(() -> {
                if (!task.isCancelled()) {
                    workers.start(task);
                }
            });
        } catch (RejectedExecutionException stopping) {
            task.cancel();
        }
    }

    private void after(Task task, long nanos) {
        if (nanos <= 0) {
            workers.start(repeating(task));
            return;
        }
        try {
            Future<?> start = clock.schedule(() -> workers.start(repeating(task)), nanos, TimeUnit.NANOSECONDS);
            task.onEnd(() -> {
                start.cancel(false);
                queue.forget(task);
            });
            if (task.isCancelled()) {
                start.cancel(false);
            }
        } catch (RejectedExecutionException stopping) {
            task.cancel();
        }
    }

    /** One run never overlaps the next, however long it takes. */
    private Task repeating(Task task) {
        if (task.period() > 0) {
            long start = System.nanoTime();
            task.afterRun(() -> after(task, Math.max(1, start + task.period() - System.nanoTime())));
        }
        return task;
    }

    @Override
    public ScheduledTask runNow(Plugin plugin, Consumer<ScheduledTask> action) {
        return add(plugin, action, 0, 0, TimeUnit.NANOSECONDS);
    }

    @Override
    public ScheduledTask runDelayed(Plugin plugin, Consumer<ScheduledTask> action, long delay, TimeUnit unit) {
        return add(plugin, action, delay, 0, unit);
    }

    @Override
    public ScheduledTask runAtFixedRate(
            Plugin plugin, Consumer<ScheduledTask> action, long delay, long period, TimeUnit unit) {
        if (period <= 0) {
            throw new IllegalArgumentException("a period has to be above 0");
        }
        return add(plugin, action, delay, period, unit);
    }

    @Override
    public void cancelTasks(Plugin plugin) {
        queue.cancel(AsyncScheduler.class, plugin);
    }

    void stop() {
        clock.shutdownNow();
    }
}
