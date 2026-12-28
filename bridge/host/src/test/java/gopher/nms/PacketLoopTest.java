package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertTrue;

import gopher.link.TestRegion;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.logging.Logger;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.Timeout;

class PacketLoopTest {
    private static final int DELAY_MILLIS = 300;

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
