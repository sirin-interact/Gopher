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
    void minuteReportSortsACopy() {
        long[] current = {7, 2, 8, 2};
        TickHistory history = new TickHistory(() -> current, STEP);
        for (int i = 0; i < STEP; i++) {
            history.tick();
        }
        assertArrayEquals(new long[] {2, 2, 7, 8}, history.sortedMinute());
        assertArrayEquals(new long[] {7, 2, 8, 2}, history.last(STEP));
        current[0] = 1;
        current[1] = 3;
        current[2] = 9;
        current[3] = 4;
        for (int i = 0; i < STEP; i++) {
            history.tick();
        }
        assertArrayEquals(new long[] {1, 2, 2, 3, 4, 7, 8, 9}, history.sortedMinute());
        assertArrayEquals(new long[] {7, 2, 8, 2, 1, 3, 9, 4}, history.last(8));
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
