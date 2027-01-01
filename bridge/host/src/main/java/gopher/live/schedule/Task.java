package gopher.live.schedule;

import gopher.live.Live;
import gopher.plugin.PluginHost;
import io.papermc.paper.threadedregions.scheduler.ScheduledTask;
import java.util.function.Consumer;
import java.util.logging.Level;
import org.bukkit.plugin.IllegalPluginAccessException;
import org.bukkit.plugin.Plugin;
import org.bukkit.scheduler.BukkitTask;

/** Something that a plugin wants to run once or again and again. */
public final class Task implements ScheduledTask, Comparable<Task> {
    private final int id;
    private final Class<?> scheduler;
    private final Plugin plugin;
    private final Consumer<Task> action;
    private final boolean sync;
    private final long period;
    private final BukkitTask view = new View();
    private long due;
    private ExecutionState state = ExecutionState.IDLE;
    private int running;
    private volatile Runnable onEnd = () -> { };
    private volatile Runnable afterRun = () -> { };

    /** The scheduler is the interface that the plugin has used. The period is 0 for a task that runs once. */
    Task(int id, Class<?> scheduler, Plugin plugin, Consumer<Task> action, boolean sync, long due, long period) {
        if (plugin == null || action == null) {
            throw new IllegalArgumentException("a task needs a plugin and something to run");
        }
        if (!plugin.isEnabled()) {
            throw new IllegalPluginAccessException(plugin.getName() + " is disabled and cannot start tasks");
        }
        this.id = id;
        this.scheduler = scheduler;
        this.plugin = plugin;
        this.action = action;
        this.sync = sync;
        this.due = due;
        this.period = period;
    }

    /** An action that only calls what a plugin has given, which is what a reader of a report wants to see. */
    record Code(Object of, Consumer<Task> run) implements Consumer<Task> {
        @Override
        public void accept(Task task) {
            run.accept(task);
        }
    }

    /** The old interface for the same task. */
    public final class View implements BukkitTask {
        /** Plugins cancel a task that runs once from inside and expect to read that later. */
        private volatile boolean unwanted;

        @Override
        public int getTaskId() {
            return id;
        }

        @Override
        public Plugin getOwner() {
            return plugin;
        }

        @Override
        public boolean isSync() {
            return sync;
        }

        @Override
        public boolean isCancelled() {
            return unwanted || Task.this.isCancelled();
        }

        @Override
        public void cancel() {
            unwanted = true;
            Task.this.cancel();
        }
    }

    BukkitTask view() {
        return view;
    }

    int id() {
        return id;
    }

    Class<?> scheduler() {
        return scheduler;
    }

    boolean isSync() {
        return sync;
    }

    long due() {
        return due;
    }

    long period() {
        return period;
    }

    void dueAt(long due) {
        this.due = due;
    }

    /** Runs when the task will not run any more, whatever the reason. */
    void onEnd(Runnable listener) {
        onEnd = listener;
    }

    /** Runs after a run, unless it was the last one. */
    void afterRun(Runnable listener) {
        afterRun = listener;
    }

    @Override
    public Plugin getOwningPlugin() {
        return plugin;
    }

    @Override
    public boolean isRepeatingTask() {
        return period > 0;
    }

    @Override
    public synchronized ExecutionState getExecutionState() {
        return state;
    }

    private synchronized boolean begin() {
        if (state == ExecutionState.IDLE || state == ExecutionState.RUNNING && !sync && period > 0) {
            running++;
            state = ExecutionState.RUNNING;
            return true;
        }
        return false;
    }

    private void end() {
        boolean over;
        synchronized (this) {
            if (--running != 0) {
                return;
            }
            if (state == ExecutionState.RUNNING) {
                state = period > 0 ? ExecutionState.IDLE : ExecutionState.FINISHED;
            } else if (state == ExecutionState.CANCELLED_RUNNING) {
                state = ExecutionState.CANCELLED;
            }
            over = state != ExecutionState.IDLE;
        }
        (over ? onEnd : afterRun).run();
    }

    @Override
    public CancelledState cancel() {
        CancelledState outcome;
        synchronized (this) {
            switch (state) {
                case IDLE -> {
                    state = ExecutionState.CANCELLED;
                    outcome = CancelledState.CANCELLED_BY_CALLER;
                }
                case RUNNING -> {
                    if (period <= 0) {
                        return CancelledState.RUNNING;
                    }
                    state = ExecutionState.CANCELLED_RUNNING;
                    return CancelledState.NEXT_RUNS_CANCELLED;
                }
                case CANCELLED_RUNNING -> {
                    return CancelledState.NEXT_RUNS_CANCELLED_ALREADY;
                }
                case FINISHED -> {
                    return CancelledState.ALREADY_EXECUTED;
                }
                default -> {
                    return CancelledState.CANCELLED_ALREADY;
                }
            }
        }
        onEnd.run();
        return outcome;
    }

    @Override
    public synchronized boolean isCancelled() {
        return state == ExecutionState.CANCELLED || state == ExecutionState.CANCELLED_RUNNING;
    }

    /** Runs the task now. Whatever it throws is logged, so that others go on. */
    void run() {
        if (!plugin.isEnabled()) {
            cancel();
            return;
        }
        if (!begin()) {
            return;
        }
        if (sync) {
            PluginHost.current().activity().enter(plugin, action instanceof Code code ? code.of() : action);
        }
        try {
            action.accept(this);
        } catch (Throwable e) {
            report(e);
        } finally {
            if (sync) {
                PluginHost.current().activity().leave();
            }
            end();
        }
    }

    private void report(Throwable failure) {
        try {
            plugin.getLogger().log(Level.WARNING, "Task #" + id + " for " + plugin.getPluginMeta().getDisplayName()
                    + " generated an exception", failure);
        } catch (Throwable e) {
            Live.logger().warning("Task #" + id + " failed, and so did its report: " + e);
        }
    }

    /** By the tick in which they are due, then in the order in which they were made. */
    @Override
    public int compareTo(Task other) {
        return due != other.due ? Long.compare(due, other.due) : Integer.compare(id, other.id);
    }
}
