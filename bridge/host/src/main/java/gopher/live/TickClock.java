package gopher.live;

/** Ticks per second over the last one, five and fifteen minutes. */
final class TickClock {
    private static final int[] SPANS = {60, 300, 900};
    private static final int LONGEST = SPANS[SPANS.length - 1];
    private static final int WANTED = 20;
    private static final double SECOND = 1e9;

    /** When each group of ticks that should take a second began. */
    private final long[] began = new long[LONGEST + 1];
    private int ticks;
    private int groups;

    void tick() {
        tick(System.nanoTime());
    }

    /** Only whole groups count, because a tick that comes late is followed by one that comes early. */
    synchronized void tick(long now) {
        if (ticks++ % WANTED == 0) {
            began[groups++ % began.length] = now;
        }
    }

    synchronized double[] averages() {
        double[] averages = new double[SPANS.length];
        for (int i = 0; i < SPANS.length; i++) {
            averages[i] = rate(Math.min(SPANS[i], groups - 1));
        }
        return averages;
    }

    private double rate(int seconds) {
        if (seconds < 1) {
            return WANTED;
        }
        int last = groups - 1;
        long took = Math.max(1, began[last % began.length] - began[(last - seconds) % began.length]);
        return Math.min(WANTED, seconds * WANTED * SECOND / took);
    }
}
