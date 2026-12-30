package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertArrayEquals;
import static org.junit.jupiter.api.Assertions.assertEquals;

import java.util.stream.LongStream;
import org.junit.jupiter.api.Test;

class TickHistoryTest {
    private static final int STEP = 4;
    private long tick;

    /** Every tick takes as long as its number. */
    private long[] last(int ticks) {
        return LongStream.rangeClosed(Math.max(1, tick - ticks + 1), tick).toArray();
    }

    @Test
    void remembersMoreThanTheServer() {
        TickHistory history = new TickHistory(() -> last(STEP), STEP);
        assertEquals(0, history.last(10).length);
        for (tick = 1; tick < 60 * TickHistory.SECOND + 50; tick++) {
            history.tick();
            for (int wanted : new int[] {1, STEP, 10, 60 * TickHistory.SECOND}) {
                assertArrayEquals(last(wanted), history.last(wanted), "after " + tick);
            }
            tick++; // the server tells first
            assertEquals(tick, history.last(1)[0]);
            long[] sample = history.last(STEP);
            assertArrayEquals(last(STEP), sample);
            sample[sample.length - 1] = -1;
            assertEquals(tick, history.last(1)[0]);
            tick--;
        }
    }
}
