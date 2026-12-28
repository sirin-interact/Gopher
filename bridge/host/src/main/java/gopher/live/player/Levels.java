package gopher.live.player;

/** How much experience a level takes. */
final class Levels {
    private static final int SECOND_STAGE = 15;
    private static final int THIRD_STAGE = 30;

    private Levels() {}

    /** The points from this level to the next. */
    static int toNext(int level) {
        if (level >= THIRD_STAGE) {
            return 112 + (level - THIRD_STAGE) * 9;
        }
        return level >= SECOND_STAGE ? 37 + (level - SECOND_STAGE) * 5 : 7 + level * 2;
    }

    /** The points from nothing to this level. */
    static int upTo(int level) {
        if (level > THIRD_STAGE + 1) {
            return (int) (4.5 * level * level - 162.5 * level + 2220);
        }
        return level > SECOND_STAGE + 1 ? (int) (2.5 * level * level - 40.5 * level + 360) : level * level + 6 * level;
    }
}
