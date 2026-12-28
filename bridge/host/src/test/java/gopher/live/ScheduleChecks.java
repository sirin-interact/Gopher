package gopher.live;

import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.same;

import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.entity.Cow;
import org.bukkit.scheduler.BukkitRunnable;
import org.bukkit.scheduler.BukkitTask;

/** Tasks of both kinds. */
final class ScheduleChecks {
    private ScheduleChecks() {}

    public static void tasksRepeatUntilTheyAreCancelled() {
        int[] runs = {0};
        BukkitTask task = Bukkit.getScheduler().runTaskTimer(Anybody.PLUGIN, () -> runs[0]++, 3, 2);
        holds(Bukkit.getScheduler().isQueued(task.getTaskId()), "queued");
        ticks(2);
        same(0, runs[0]);
        ticks(5);
        same(3, runs[0]);
        task.cancel();
        ticks(5);
        same(3, runs[0]);
        holds(task.isCancelled() && !Bukkit.getScheduler().isQueued(task.getTaskId()), "cancelled");
        new BukkitRunnable() {
            private int left = 2;

            @Override
            public void run() {
                runs[0]++;
                if (--left == 0) {
                    cancel();
                }
            }
        }.runTaskTimer(Anybody.PLUGIN, 0, 1);
        ticks(5);
        same(5, runs[0]);
    }

    /** A task that throws does not stop the others, nor itself when it repeats. */
    public static void tasksFailAlone() {
        List<String> ran = new ArrayList<>();
        BukkitTask broken = Bukkit.getScheduler().runTaskTimer(Anybody.PLUGIN, () -> {
            ran.add("broken");
            throw new IllegalStateException("on purpose");
        }, 1, 1);
        Bukkit.getScheduler().runTaskLater(Anybody.PLUGIN, () -> ran.add("fine"), 1);
        ticks(2);
        broken.cancel();
        same(List.of("broken", "fine", "broken"), ran);
    }

    public static void tasksRunElsewhere() throws Exception {
        CompletableFuture<Boolean> primary = new CompletableFuture<>();
        Bukkit.getScheduler().runTaskAsynchronously(Anybody.PLUGIN, () -> primary.complete(Bukkit.isPrimaryThread()));
        ticks(1);
        same(false, primary.get(5, TimeUnit.SECONDS));
        CountDownLatch often = new CountDownLatch(3);
        var timed = Bukkit.getAsyncScheduler().runAtFixedRate(
                Anybody.PLUGIN, task -> often.countDown(), 1, 5, TimeUnit.MILLISECONDS);
        holds(often.await(5, TimeUnit.SECONDS), "three times");
        timed.cancel();
        holds(timed.isCancelled(), "cancelled");
    }

    /** The task of an entity ends with it, and says so. */
    public static void tasksEndWithTheirEntity() {
        List<String> seen = new ArrayList<>();
        Cow cow = world().spawn(new Location(world(), 20, 64, 20), Cow.class);
        cow.getScheduler().runAtFixedRate(Anybody.PLUGIN, task -> seen.add("ran"), () -> seen.add("retired"), 1, 1);
        cow.getScheduler().run(Anybody.PLUGIN, task -> seen.add("once"), () -> seen.add("never"));
        ticks(2);
        cow.remove();
        ticks(2);
        same(List.of("ran", "once", "ran", "retired"), seen);
        same(null, cow.getScheduler().run(Anybody.PLUGIN, task -> { }, null));
        fails(IllegalArgumentException.class, () -> cow.getScheduler().runDelayed(Anybody.PLUGIN, task -> { }, null, 0));
    }

    public static void regionsAreTheWholeServer() {
        List<String> seen = new ArrayList<>();
        Bukkit.getGlobalRegionScheduler().run(Anybody.PLUGIN, task -> seen.add("global"));
        Bukkit.getRegionScheduler().runDelayed(
                Anybody.PLUGIN, new Location(world(), 0, 0, 0), task -> seen.add("region"), 2);
        holds(Bukkit.isOwnedByCurrentRegion(world(), 0, 0) && Bukkit.isGlobalTickThread(), "one thread for all");
        ticks(1);
        same(List.of("global"), seen);
        ticks(1);
        same(List.of("global", "region"), seen);
        Bukkit.getGlobalRegionScheduler().runAtFixedRate(Anybody.PLUGIN, task -> seen.add("more"), 1, 1);
        Bukkit.getGlobalRegionScheduler().cancelTasks(Anybody.PLUGIN);
        ticks(3);
        same(2, seen.size());
    }
}
