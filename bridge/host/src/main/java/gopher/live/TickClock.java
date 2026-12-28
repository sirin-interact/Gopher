package gopher.live;

/** Ticks per second over the last one, five and fifteen minutes. */
final class TickClock {
    private static final long[] SPANS = {60_000_000_000L, 300_000_000_000L, 900_000_000_000L};
    private static final double WANTED = 20;
    private static final double SECOND = 1e9;

    private final double[] averages = {WANTED, WANTED, WANTED};
    private long last;

    /** Each tick counts as much as it took of the span. Older ones fade away. */
    synchronized void tick() {
        long now = System.nanoTime();
        if (last != 0) {
            long took = Math.max(1, now - last);
            double rate = Math.min(WANTED, SECOND / took);
            for (int i = 0; i < SPANS.length; i++) {
                double weight = Math.exp(-(double) took / SPANS[i]);
                averages[i] = averages[i] * weight + rate * (1 - weight);
            }
        }
        last = now;
    }

    synchronized double[] averages() {
        return averages.clone();
    }
}
