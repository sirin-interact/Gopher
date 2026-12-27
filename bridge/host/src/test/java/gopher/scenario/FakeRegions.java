package gopher.scenario;

import io.papermc.paper.threadedregions.scheduler.ScheduledTask;
import java.util.concurrent.TimeUnit;
import java.util.function.Consumer;
import org.bukkit.Bukkit;
import org.bukkit.World;
import org.bukkit.plugin.Plugin;
import org.bukkit.scheduler.BukkitTask;

/** Region schedulers on top of the one server thread. */
final class FakeRegions {
    private FakeRegions() {}

    private static final class Task implements ScheduledTask {
        private final Plugin plugin;
        private final boolean repeating;
        private BukkitTask task;
        private volatile ExecutionState state = ExecutionState.IDLE;

        Task(Plugin plugin, boolean repeating) {
            this.plugin = plugin;
            this.repeating = repeating;
        }

        void run(Consumer<ScheduledTask> action) {
            state = ExecutionState.RUNNING;
            action.accept(this);
            if (state == ExecutionState.RUNNING) {
                state = repeating ? ExecutionState.IDLE : ExecutionState.FINISHED;
            }
        }

        @Override
        public Plugin getOwningPlugin() {
            return plugin;
        }

        @Override
        public boolean isRepeatingTask() {
            return repeating;
        }

        @Override
        public ExecutionState getExecutionState() {
            return state;
        }

        @Override
        public CancelledState cancel() {
            if (state == ExecutionState.CANCELLED) {
                return CancelledState.CANCELLED_ALREADY;
            }
            task.cancel();
            state = ExecutionState.CANCELLED;
            return CancelledState.CANCELLED_BY_CALLER;
        }
    }

    private static ScheduledTask sync(Plugin plugin, Consumer<ScheduledTask> action, long delay, long period) {
        Task task = new Task(plugin, period > 0);
        task.task = period > 0
                ? Bukkit.getScheduler().runTaskTimer(plugin, () -> task.run(action), delay, period)
                : Bukkit.getScheduler().runTaskLater(plugin, () -> task.run(action), delay);
        return task;
    }

    private static ScheduledTask async(Plugin plugin, Consumer<ScheduledTask> action, long delay, long period) {
        Task task = new Task(plugin, period > 0);
        task.task = period > 0
                ? Bukkit.getScheduler().runTaskTimerAsynchronously(plugin, () -> task.run(action), delay, period)
                : Bukkit.getScheduler().runTaskLaterAsynchronously(plugin, () -> task.run(action), delay);
        return task;
    }

    private static long ticks(long time, TimeUnit unit) {
        return Math.max(1, unit.toMillis(time) / 50);
    }

    public static final class Region {
        private Region() {}

        public static void execute(Object self, Plugin plugin, World world, int x, int z, Runnable action) {
            Bukkit.getScheduler().runTask(plugin, action);
        }

        public static ScheduledTask run(
                Object self, Plugin plugin, World world, int x, int z, Consumer<ScheduledTask> action) {
            return sync(plugin, action, 1, 0);
        }

        public static ScheduledTask runDelayed(
                Object self, Plugin plugin, World world, int x, int z, Consumer<ScheduledTask> action, long delay) {
            return sync(plugin, action, delay, 0);
        }
    }

    public static final class Global {
        private Global() {}

        public static void execute(Object self, Plugin plugin, Runnable action) {
            Bukkit.getScheduler().runTask(plugin, action);
        }

        public static ScheduledTask run(Object self, Plugin plugin, Consumer<ScheduledTask> action) {
            return sync(plugin, action, 1, 0);
        }

        public static ScheduledTask runDelayed(
                Object self, Plugin plugin, Consumer<ScheduledTask> action, long delay) {
            return sync(plugin, action, delay, 0);
        }

        public static ScheduledTask runAtFixedRate(
                Object self, Plugin plugin, Consumer<ScheduledTask> action, long delay, long period) {
            return sync(plugin, action, delay, period);
        }

        public static void cancelTasks(Object self, Plugin plugin) {
            Bukkit.getScheduler().cancelTasks(plugin);
        }
    }

    public static final class Async {
        private Async() {}

        public static ScheduledTask runNow(Object self, Plugin plugin, Consumer<ScheduledTask> action) {
            return async(plugin, action, 1, 0);
        }

        public static ScheduledTask runDelayed(
                Object self, Plugin plugin, Consumer<ScheduledTask> action, long delay, TimeUnit unit) {
            return async(plugin, action, ticks(delay, unit), 0);
        }

        public static ScheduledTask runAtFixedRate(Object self, Plugin plugin, Consumer<ScheduledTask> action,
                long delay, long period, TimeUnit unit) {
            return async(plugin, action, ticks(delay, unit), ticks(period, unit));
        }

        public static void cancelTasks(Object self, Plugin plugin) {
            Bukkit.getScheduler().cancelTasks(plugin);
        }
    }
}
