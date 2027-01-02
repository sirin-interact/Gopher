package gopher.live;

import gopher.boot.HostRuntime;
import gopher.live.core.MemoryCore;
import gopher.live.entity.EntityKinds;
import gopher.live.inventory.HostView;
import gopher.live.inventory.Inventories;
import gopher.live.world.state.BlockStates;
import gopher.scenario.Scenario;
import gopher.value.Check;
import java.io.IOException;
import java.lang.reflect.Field;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.nio.file.Path;
import java.time.Duration;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.locks.LockSupport;
import org.bukkit.Bukkit;
import org.bukkit.World;
import org.bukkit.entity.Player;

/** Runs all checks of the live objects and reports those that fail. */
public final class LiveChecks {
    private static final List<Class<?>> GROUPS = List.of(WorldChecks.class, TerrainChecks.class, StateChecks.class, HeartChecks.class, EntityChecks.class, HerdChecks.class,
            PlayerChecks.class, BoardChecks.class, InventoryChecks.class, TradeChecks.class, ProgressChecks.class, ShownChecks.class, GuestChecks.class,
            PlaceChecks.class, ScheduleChecks.class, EventChecks.class, CoverageChecks.class,
            MapChecks.class, TripChecks.class, SharedChecks.class, WaitingChecks.class, CostChecks.class);

    static HostRuntime runtime;
    static MemoryCore core;
    static Path schema;
    private static long tick;

    private LiveChecks() {}

    public static void run(HostRuntime started, MemoryCore memory, Path idl) throws IOException {
        runtime = started;
        core = memory;
        core.meanwhile(() -> ticks(1));
        schema = idl;
        runtime.load();
        runtime.enable(false);
        core.addWorld("minecraft:overworld", "world", 0);
        core.addWorld("minecraft:the_nether", "world_nether", 1);
        runtime.enable(true);
        built(EntityKinds.class, "FACTORIES");
        built(BlockStates.class, "FACTORIES");
        built(Inventories.class, "CLASSES");
        built(HostView.class, "CLASSES");
        int passed = 0;
        for (Class<?> group : GROUPS) {
            for (Method check : group.getDeclaredMethods()) {
                if (Modifier.isPublic(check.getModifiers()) && check.getParameterCount() == 0) {
                    passed += run(group.getSimpleName() + '.' + check.getName(), check) ? 1 : 0;
                }
            }
        }
        Scenario.result("live.passed", passed);
        stop();
    }

    /** The first event of a kind must not have to build all of its classes. */
    private static void built(Class<?> owner, String known) {
        try {
            Field field = owner.getDeclaredField(known);
            field.setAccessible(true);
            if (((Map<?, ?>) field.get(null)).isEmpty()) {
                Scenario.result("live.failed", owner.getSimpleName() + " has nothing ready for the first event");
            }
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    /** A task that still writes when the server stops gets its time, and is not interrupted. */
    private static void stop() {
        CountDownLatch begun = new CountDownLatch(1);
        AtomicBoolean finished = new AtomicBoolean();
        Bukkit.getScheduler().runTaskAsynchronously(Anybody.PLUGIN, () -> {
            begun.countDown();
            LockSupport.parkNanos(Duration.ofMillis(300).toNanos());
            finished.set(!Thread.currentThread().isInterrupted());
        });
        ticks(1);
        try {
            begun.await();
        } catch (InterruptedException e) {
            throw new IllegalStateException(e);
        }
        runtime.disable();
        if (!finished.get()) {
            Scenario.result("live.failed", "a task was cut off when the server stopped");
        }
    }

    private static boolean run(String name, Method check) {
        try {
            check.invoke(null);
            return true;
        } catch (InvocationTargetException e) {
            if (e.getCause() instanceof Check.NeedsPack) {
                Scenario.result("live.skipped", name);
                return false;
            }
            Scenario.result("live.failed", name + ": " + e.getCause());
            e.getCause().printStackTrace();
        } catch (IllegalAccessException e) {
            Scenario.result("live.failed", name + ": " + e);
        }
        return false;
    }

    static World world() {
        return Bukkit.getWorlds().getFirst();
    }

    /** The player with this name, who joins when he is not here yet. */
    static Player player(String name) {
        Player known = Bukkit.getPlayerExact(name);
        if (known != null) {
            return known;
        }
        try {
            core.join(name);
        } catch (InterruptedException e) {
            throw new IllegalStateException(e);
        }
        return Bukkit.getPlayerExact(name);
    }

    static void ticks(int count) {
        for (int i = 0; i < count; i++) {
            runtime.heartbeat(++tick);
            core.tick();
        }
    }

    /** Lets another thread do something while the server goes on. */
    static void elsewhere(Runnable action) throws InterruptedException {
        elsewhere(action, 1);
    }

    static void elsewhere(Runnable action, int ticksAtOnce) throws InterruptedException {
        Throwable[] failure = new Throwable[1];
        Thread thread = new Thread(action, "Somebody else");
        thread.setUncaughtExceptionHandler((ignored, e) -> failure[0] = e);
        thread.start();
        while (!thread.join(Duration.ofMillis(1))) {
            ticks(ticksAtOnce);
        }
        if (failure[0] != null) {
            throw new IllegalStateException(failure[0]);
        }
    }
}
