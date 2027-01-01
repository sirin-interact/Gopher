package gopher.live;

import static gopher.live.LiveChecks.elsewhere;
import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.same;

import com.sun.management.OperatingSystemMXBean;
import gopher.live.core.MemoryCore;
import gopher.live.schedule.Schedulers;
import io.papermc.paper.threadedregions.scheduler.ScheduledTask;
import java.lang.management.ManagementFactory;
import java.lang.management.MemoryUsage;
import java.lang.ref.WeakReference;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import java.util.concurrent.Callable;
import java.util.concurrent.CancellationException;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.locks.LockSupport;
import java.util.function.Consumer;
import javax.management.JMException;
import javax.management.MBeanServer;
import javax.management.NotificationEmitter;
import javax.management.ObjectName;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.entity.Cow;
import org.bukkit.plugin.Plugin;
import org.bukkit.scheduler.BukkitRunnable;
import org.bukkit.scheduler.BukkitTask;

/** Tasks of both kinds. */
final class ScheduleChecks {
    private ScheduleChecks() {}

    public static void asyncTimersCanOverlapAndCancel() throws Exception {
        var schedulers = new Schedulers();
        var first = new CountDownLatch(1);
        var second = new CountDownLatch(1);
        var release = new CountDownLatch(1);
        var count = new AtomicInteger();
        var server = Thread.currentThread();
        try {
            var ticks = schedulers.ticks();
            var timer = ticks.runTaskTimerAsynchronously(Anybody.PLUGIN, () -> {
                if (Thread.currentThread() == server) {
                    return;
                }
                if (count.incrementAndGet() == 1) {
                    first.countDown();
                    try {
                        release.await();
                    } catch (InterruptedException stop) {
                        Thread.currentThread().interrupt();
                    }
                } else {
                    second.countDown();
                }
            }, 1, 1);
            schedulers.tick();
            holds(first.await(5, TimeUnit.SECONDS), "first timer run started");
            schedulers.tick();
            holds(second.await(5, TimeUnit.SECONDS), "a busy run did not prevent the next one");
            timer.cancel();
            holds(!ticks.isQueued(timer.getTaskId()), "cancelled timer is no longer queued");
            holds(ticks.isCurrentlyRunning(timer.getTaskId()), "the first run is still active");
            schedulers.tick();
        } finally {
            release.countDown();
            schedulers.stop();
        }
        same(2, count.get());
    }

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

    /** Java alone knows nothing of the process with the worlds. */
    public static void theWholeServerCounts() throws JMException {
        OperatingSystemMXBean java = (OperatingSystemMXBean) ManagementFactory.getOperatingSystemMXBean();
        OperatingSystemMXBean all = (OperatingSystemMXBean) WholeServer.getOperatingSystemMXBean();
        long busy = MemoryCore.ELSEWHERE.busy();
        holds(all.getProcessCpuTime() >= java.getProcessCpuTime() - busy / 100 + busy, "processor time");
        same(java.getAvailableProcessors(), all.getAvailableProcessors());
        same(java.getTotalMemorySize(), all.getTotalMemorySize());
        MBeanServer beans = WholeServer.getPlatformMBeanServer();
        long asked = (long) beans.getAttribute(ObjectName.getInstance(ManagementFactory.OPERATING_SYSTEM_MXBEAN_NAME), "ProcessCpuTime");
        holds(asked >= busy, "processor time of the bean");

        MemoryUsage heap = ManagementFactory.getMemoryMXBean().getHeapMemoryUsage();
        MemoryUsage memory = WholeServer.getMemoryMXBean().getHeapMemoryUsage();
        same(heap.getMax() + MemoryCore.ELSEWHERE.most(), memory.getMax());
        holds(memory.getUsed() > MemoryCore.ELSEWHERE.memory(), "memory");
        holds(WholeServer.getMemoryMXBean() instanceof NotificationEmitter, "tells when memory is short");
    }

    public static void theLoadIsThatSinceTheLastQuestion() {
        long second = 1_000_000_000;
        WholeServer.Load load = new WholeServer.Load(4);
        same(0.0, load.now(second, 100 * second));
        same(0.5, load.now(2 * second, 102 * second));
        same(0.5, load.now(2 * second + 1, 103 * second));
        same(1.0, load.now(3 * second, 200 * second));
        same(0.0, load.now(4 * second, 150 * second));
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
        Thread.sleep(50);
        holds(!primary.isDone(), "not before the next tick");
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

    /** Either the task or what is there instead of it, never both. */
    public static void aTaskMayRemoveItsEntity() {
        List<String> seen = new ArrayList<>();
        Cow cow = world().spawn(new Location(world(), 20, 64, 20), Cow.class);
        cow.getScheduler().run(Anybody.PLUGIN, task -> {
            seen.add("ran");
            cow.remove();
        }, () -> seen.add("retired"));
        cow.getScheduler().run(Anybody.PLUGIN, task -> seen.add("too late"), () -> seen.add("instead"));
        ticks(2);
        same(List.of("ran", "instead"), seen);
    }

    /** Runs until it reads that it was called off, or gives up after some seconds. */
    private static final class Loop extends BukkitRunnable {
        private final CountDownLatch begun = new CountDownLatch(1);
        private final CompletableFuture<Boolean> heard = new CompletableFuture<>();

        @Override
        public void run() {
            begun.countDown();
            for (int i = 0; i < 3000 && !isCancelled(); i++) {
                LockSupport.parkNanos(1_000_000);
            }
            heard.complete(isCancelled());
        }
    }

    /** Plugins stop the loops of their own threads this way. */
    public static void whatIsRunningReadsThatItWasCalledOff() throws Exception {
        for (Consumer<Loop> end : List.<Consumer<Loop>>of(Loop::cancel, loop -> Bukkit.getScheduler().cancelTask(loop.getTaskId()),
                loop -> Bukkit.getScheduler().cancelTasks(Anybody.PLUGIN))) {
            Loop loop = new Loop();
            loop.runTaskAsynchronously(Anybody.PLUGIN);
            ticks(1);
            holds(loop.begun.await(5, TimeUnit.SECONDS), "started");
            end.accept(loop);
            same(true, loop.heard.get(10, TimeUnit.SECONDS));
        }
        List<Boolean> seen = new ArrayList<>();
        new BukkitRunnable() {
            @Override
            public void run() {
                seen.add(isCancelled());
                cancel();
                seen.add(isCancelled());
            }
        }.runTask(Anybody.PLUGIN);
        ticks(1);
        same(List.of(false, true), seen);
    }

    /** The timer ends itself, because a second run at once would have no end either. */
    public static void neverIsNotAtOnce() {
        ticks(1);
        int[] runs = {0, 0};
        Bukkit.getScheduler().runTaskTimer(Anybody.PLUGIN, task -> {
            if (++runs[0] > 1) {
                task.cancel();
            }
        }, 1, Long.MAX_VALUE);
        Bukkit.getScheduler().runTaskLater(Anybody.PLUGIN, () -> runs[1]++, Long.MAX_VALUE);
        ticks(3);
        same(List.of(1, 0), List.of(runs[0], runs[1]));
        Bukkit.getScheduler().cancelTasks(Anybody.PLUGIN);
    }

    public static void schedulersOnlyEndTheirOwnTasks() {
        boolean[] enabled = {true};
        Plugin plugin = Anybody.enabledWhile(() -> enabled[0]);
        Set<String> seen = new TreeSet<>();
        Cow cow = world().spawn(new Location(world(), 20, 64, 20), Cow.class);
        Bukkit.getScheduler().runTaskTimer(plugin, () -> seen.add("ticks"), 1, 1);
        Bukkit.getGlobalRegionScheduler().runAtFixedRate(plugin, task -> seen.add("global"), 1, 1);
        Bukkit.getRegionScheduler().runAtFixedRate(plugin, cow.getLocation(), task -> seen.add("region"), 1, 1);
        cow.getScheduler().runAtFixedRate(plugin, task -> seen.add("entity"), null, 1, 1);
        ScheduledTask tomorrow = Bukkit.getAsyncScheduler().runDelayed(plugin, task -> { }, 1, TimeUnit.DAYS);
        Bukkit.getScheduler().cancelTasks(plugin);
        ticks(1);
        same(Set.of("global", "region", "entity"), seen);
        holds(!tomorrow.isCancelled(), "that of the clock waits");
        seen.clear();
        Bukkit.getGlobalRegionScheduler().cancelTasks(plugin);
        ticks(1);
        same(Set.of("region", "entity"), seen);
        holds(!tomorrow.isCancelled(), "that of the clock still waits");
        Bukkit.getAsyncScheduler().cancelTasks(plugin);
        holds(tomorrow.isCancelled(), "called off");
        seen.clear();
        ticks(1);
        same(Set.of("region", "entity"), seen);
        enabled[0] = false;
        Bukkit.getScheduler().cancelTasks(plugin);
        same(List.of(), Bukkit.getScheduler().getPendingTasks().stream().filter(task -> task.getOwner() == plugin).toList());
        cow.remove();
    }

    /** A task may have days to wait. Nobody keeps it that long after it was called off. */
    public static void cancelledTasksAreForgotten() throws InterruptedException {
        Object held = new Object();
        WeakReference<Object> forgotten = new WeakReference<>(held);
        start(held).cancel();
        held = null;
        for (int i = 0; i < 100 && forgotten.get() != null; i++) {
            System.gc();
            Thread.sleep(10);
        }
        same(null, forgotten.get());
    }

    private static ScheduledTask start(Object held) {
        return Bukkit.getAsyncScheduler().runDelayed(Anybody.PLUGIN, task -> held.hashCode(), 1, TimeUnit.DAYS);
    }

    /** Another thread gives an entity work while the server runs it. What has run is not called off later. */
    public static void tasksOfEntitiesEndOnce() throws InterruptedException {
        Cow cow = world().spawn(new Location(world(), 20, 64, 20), Cow.class);
        AtomicInteger ran = new AtomicInteger();
        AtomicInteger retired = new AtomicInteger();
        elsewhere(() -> {
            for (int i = 0; i < 20_000; i++) {
                cow.getScheduler().run(Anybody.PLUGIN, task -> ran.incrementAndGet(), retired::incrementAndGet);
            }
        });
        ticks(2);
        same(20_000, ran.get());
        cow.remove();
        same(0, retired.get());
    }

    /** Work for the server thread waits for the next tick, unless that thread itself waits for the work. */
    public static void callsWaitForTheirTick() throws Exception {
        List<String> seen = new ArrayList<>();
        Future<Integer> later = Bukkit.getScheduler().callSyncMethod(Anybody.PLUGIN, () -> {
            seen.add("later");
            return 1;
        });
        seen.add("first");
        holds(!later.isDone(), "not yet");
        ticks(1);
        same(List.of("first", "later"), seen);
        same(1, later.get());
        Future<Integer> needed = Bukkit.getScheduler().callSyncMethod(Anybody.PLUGIN, () -> {
            seen.add("needed");
            return 2;
        });
        same(2, needed.get(1, TimeUnit.SECONDS));
        ticks(1);
        same(List.of("first", "later", "needed"), seen);
    }

    /** Otherwise the thread that waits for the answer would do so for ever. */
    public static void callsEndWithTheirTasks() throws Exception {
        Future<Integer> lost = Bukkit.getScheduler().callSyncMethod(Anybody.PLUGIN, () -> 1);
        Bukkit.getScheduler().cancelTasks(Anybody.PLUGIN);
        holds(lost.isCancelled(), "nobody will make the call");
        ticks(1);
        fails(CancellationException.class, () -> {
            try {
                lost.get(1, TimeUnit.SECONDS);
            } catch (InterruptedException | ExecutionException | TimeoutException e) {
                throw new IllegalStateException(e);
            }
        });
        Callable<Integer> last = () -> {
            Bukkit.getScheduler().cancelTasks(Anybody.PLUGIN);
            return 2;
        };
        same(2, Bukkit.getScheduler().callSyncMethod(Anybody.PLUGIN, last).get());
        Future<Integer> ticked = Bukkit.getScheduler().callSyncMethod(Anybody.PLUGIN, last);
        ticks(1);
        holds(ticked.isDone() && !ticked.isCancelled(), "made");
        same(2, ticked.get());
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
