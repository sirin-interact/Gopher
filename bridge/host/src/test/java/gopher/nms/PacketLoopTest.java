package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertTrue;

import gopher.gen.Layout;
import gopher.link.TestRegion;
import java.nio.ByteBuffer;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.logging.Logger;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.Timeout;

class PacketLoopTest {
    private static final int DELAY_MILLIS = 300;

    /** Traffic published after a task was submitted cannot keep extending its wait. */
    @Test
    @Timeout(value = 60, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void tasksMakeProgressDuringContinuousOutput() throws Exception {
        var wire = TestRegion.wire();
        AtomicInteger count = new AtomicInteger();
        PacketLoop loop = new PacketLoop(wire.port, new PacketLoop.Sorter() {
            @Override
            public void record(int method, int connection, ByteBuffer body, boolean more) {
                count.incrementAndGet();
            }

            @Override
            public void handOver() {}

            @Override
            public boolean settle() {
                return false;
            }
        }, Logger.getAnonymousLogger());
        CountDownLatch held = new CountDownLatch(1);
        CountDownLatch free = new CountDownLatch(1);
        loop.open();
        try {
            loop.submit(() -> {
                held.countDown();
                return free.await(30, TimeUnit.SECONDS);
            });
            assertTrue(held.await(15, TimeUnit.SECONDS));
            wire.send(Layout.PACKET_OUT, 1, 0);
            Future<Integer> task = loop.submit(count::get);
            int total = 1 + 3 * PacketLoop.RECORDS_AT_ONCE;
            for (int i = 1; i < total; i++) {
                wire.send(Layout.PACKET_OUT, 1, 0);
            }
            free.countDown();
            int at = task.get();
            assertTrue(at >= 1 && at < total, () -> "task ran after " + at);
            assertTrue(loop.submit(count::get).get() == total);
        } finally {
            free.countDown();
            loop.shutdownGracefully(0, 1, TimeUnit.SECONDS);
        }
    }

    /** Plugins use the network thread for these, and all players wait while it is busy. */
    @Test
    @Timeout(value = 60, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void runsDelayedTasksWhenTheyAreDue() throws Exception {
        PacketLoop loop = new PacketLoop(TestRegion.packets(), null, Logger.getAnonymousLogger());
        long begin = System.nanoTime();
        Future<Long> later = loop.schedule(System::nanoTime, DELAY_MILLIS, TimeUnit.MILLISECONDS);
        CountDownLatch rounds = new CountDownLatch(3);
        Future<?> often = loop.scheduleAtFixedRate(rounds::countDown, 0, 10, TimeUnit.MILLISECONDS);
        loop.submit(() -> { }).get();
        rounds.await();
        assertTrue(later.get() - begin >= TimeUnit.MILLISECONDS.toNanos(DELAY_MILLIS));
        often.cancel(false);
        loop.shutdownGracefully();
    }
}
