package gopher.live.schedule;

import io.papermc.paper.threadedregions.scheduler.GlobalRegionScheduler;
import io.papermc.paper.threadedregions.scheduler.RegionScheduler;
import io.papermc.paper.threadedregions.scheduler.ScheduledTask;
import java.util.function.Consumer;
import org.bukkit.World;
import org.bukkit.plugin.Plugin;

/** The schedulers for parts of the world. All of it is ticked by the one server thread. */
final class Regions {
    private Regions() {}

    private static ScheduledTask add(
            TickQueue queue, Class<?> scheduler, Plugin plugin, Consumer<ScheduledTask> action, long delay, long period) {
        if (action == null) {
            throw new IllegalArgumentException("no task");
        }
        return queue.add(scheduler, plugin, new Task.Code(action, action::accept), true, delay, period);
    }

    private static long positive(long ticks, String what) {
        if (ticks <= 0) {
            throw new IllegalArgumentException(what + " has to be at least one tick");
        }
        return ticks;
    }

    public record Global(TickQueue queue) implements GlobalRegionScheduler {
        @Override
        public void execute(Plugin plugin, Runnable action) {
            add(queue, GlobalRegionScheduler.class, plugin, task -> action.run(), 1, 0);
        }

        @Override
        public ScheduledTask run(Plugin plugin, Consumer<ScheduledTask> action) {
            return add(queue, GlobalRegionScheduler.class, plugin, action, 1, 0);
        }

        @Override
        public ScheduledTask runDelayed(Plugin plugin, Consumer<ScheduledTask> action, long delay) {
            return add(queue, GlobalRegionScheduler.class, plugin, action, positive(delay, "Delay"), 0);
        }

        @Override
        public ScheduledTask runAtFixedRate(Plugin plugin, Consumer<ScheduledTask> action, long delay, long period) {
            return add(queue, GlobalRegionScheduler.class, plugin, action, positive(delay, "Initial delay"), positive(period, "Period"));
        }

        @Override
        public void cancelTasks(Plugin plugin) {
            queue.cancel(GlobalRegionScheduler.class, plugin);
        }
    }

    public record Region(TickQueue queue) implements RegionScheduler {
        private static void require(World world) {
            if (world == null) {
                throw new IllegalArgumentException("no world");
            }
        }

        @Override
        public void execute(Plugin plugin, World world, int x, int z, Runnable action) {
            run(plugin, world, x, z, task -> action.run());
        }

        @Override
        public ScheduledTask run(Plugin plugin, World world, int x, int z, Consumer<ScheduledTask> action) {
            return runDelayed(plugin, world, x, z, action, 1);
        }

        @Override
        public ScheduledTask runDelayed(
                Plugin plugin, World world, int x, int z, Consumer<ScheduledTask> action, long delay) {
            require(world);
            return add(queue, RegionScheduler.class, plugin, action, positive(delay, "Delay"), 0);
        }

        @Override
        public ScheduledTask runAtFixedRate(
                Plugin plugin, World world, int x, int z, Consumer<ScheduledTask> action, long delay, long period) {
            require(world);
            return add(queue, RegionScheduler.class, plugin, action, positive(delay, "Initial delay"), positive(period, "Period"));
        }
    }
}
