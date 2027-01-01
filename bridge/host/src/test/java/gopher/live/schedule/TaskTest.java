package gopher.live.schedule;

import static java.util.concurrent.TimeUnit.SECONDS;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

import io.papermc.paper.threadedregions.scheduler.ScheduledTask.ExecutionState;
import java.lang.reflect.Proxy;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicInteger;
import org.bukkit.plugin.Plugin;
import org.bukkit.scheduler.BukkitScheduler;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.Timeout;

@Timeout(10)
class TaskTest {
    @Test
    void cancellingOverlappingRunsFinishesOnlyOnce() throws Exception {
        Plugin owner = (Plugin) Proxy.newProxyInstance(Plugin.class.getClassLoader(), new Class<?>[] {Plugin.class},
                (proxy, method, args) -> {
                    if (method.getName().equals("isEnabled")) {
                        return true;
                    }
                    throw new AssertionError(method);
                });
        var started = new CountDownLatch(1);
        var release = new CountDownLatch(1);
        var calls = new AtomicInteger();
        var ended = new AtomicInteger();
        Task timer = new Task(1, BukkitScheduler.class, owner, task -> {
            if (calls.incrementAndGet() == 1) {
                started.countDown();
                try {
                    release.await();
                } catch (InterruptedException stop) {
                    Thread.currentThread().interrupt();
                }
            }
        }, false, 0, 1);
        timer.onEnd(ended::incrementAndGet);
        try (var pool = Executors.newSingleThreadExecutor()) {
            var first = pool.submit(timer::run);
            try {
                assertTrue(started.await(5, SECONDS));
                timer.run();
                assertEquals(ExecutionState.RUNNING, timer.getExecutionState());
                timer.cancel();
                assertEquals(ExecutionState.CANCELLED_RUNNING, timer.getExecutionState());
                assertEquals(0, ended.get());
                timer.run();
                assertEquals(2, calls.get());
            } finally {
                release.countDown();
            }
            first.get(5, SECONDS);
        }
        assertEquals(ExecutionState.CANCELLED, timer.getExecutionState());
        assertEquals(1, ended.get());
    }
}
