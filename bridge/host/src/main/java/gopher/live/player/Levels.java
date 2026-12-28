package gopher.live.player;

/** How much experience a level takes. */
final class Levels {
    private static final int SECOND_STAGE = 15;
    private static final int THIRD_STAGE = 30;
    /** Points are counted in an int, which is full within this level. */
    private static final int MOST = 21863;

    private Levels() {}

    /** The points from this level to the next. */
    static int toNext(int level) {
        if (level >= THIRD_STAGE) {
            return (int) Math.min(Integer.MAX_VALUE, 112 + (level - THIRD_STAGE) * 9L);
        }
        return level >= SECOND_STAGE ? 37 + (level - SECOND_STAGE) * 5 : 7 + level * 2;
    }

    /** The points from nothing to this level. */
    static long upTo(int level) {
        if (level > THIRD_STAGE + 1) {
            return (long) (4.5 * level * level - 162.5 * level + 2220);
        }
        return level > SECOND_STAGE + 1 ? (long) (2.5 * level * level - 40.5 * level + 360) : level * level + 6L * level;
    }

    /** The highest level for which the points are enough. */
    static int reached(int points) {
        int from = 0;
        int to = MOST + 1;
        while (to - from > 1) {
            int middle = from + to >>> 1;
            if (upTo(middle) <= points) {
                from = middle;
            } else {
                to = middle;
            }
        }
        return from;
    }
}
