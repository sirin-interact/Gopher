package gopher.live;

import static org.junit.jupiter.api.Assertions.assertArrayEquals;
import static org.junit.jupiter.api.Assertions.assertEquals;

import org.junit.jupiter.api.Test;

class TickClockTest {
    private static final long MILLI = 1_000_000;

    private final TickClock clock = new TickClock();
    private long now = -5 * MILLI;

    private void ticks(int count, long... millis) {
        for (int i = 0; i < count; i++) {
            clock.tick(now);
            now += millis[i % millis.length] * MILLI;
        }
    }

    @Test
    void aServerThatHasJustBegunIsFast() {
        assertArrayEquals(new double[] {20, 20, 20}, clock.averages());
        ticks(1, 50);
        assertArrayEquals(new double[] {20, 20, 20}, clock.averages());
    }

    @Test
    void oneLongTickThatIsMadeUpForDoesNotCount() {
        ticks(2000, 90, 10);
        assertArrayEquals(new double[] {20, 20, 20}, clock.averages(), 1e-6);
    }

    @Test
    void slowTicksFadeAway() {
        ticks(20 * 60 * 14, 50);
        ticks(10 * 60, 100);
        double[] averages = clock.averages();
        assertEquals(10, averages[0], 0.5);
        assertEquals(17, averages[1], 1);
        assertEquals(19, averages[2], 0.5);
        ticks(20 * 60 * 16, 50);
        assertArrayEquals(new double[] {20, 20, 20}, clock.averages(), 1e-6);
    }
}
