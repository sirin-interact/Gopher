package gopher.live.world;

import gopher.gen.Err;
import gopher.gen.OpException;
import gopher.live.Live;
import java.util.logging.Level;

/** What the server thread has not told the core yet about the blocks it has changed. */
public final class Edits {
    private Edits() {}

    /** Has to run before every op of the server thread and before it hands over to the core. */
    public static void flush() {
        if (SectionCache.overtakes()) {
            return;
        }
        while (SectionCache.isWaiting()) {
            SectionCache.flushAll();
        }
        if (Reactions.isWaiting()) {
            try {
                Reactions.flush();
            } catch (RuntimeException e) {
                lost(e);
            }
        }
    }

    /** What belongs to an earlier change must not hit the op that comes next. Nobody misses a block in a world that is closed. */
    static void lost(RuntimeException failure) {
        if (!(failure instanceof OpException refused) || refused.code != Err.GONE) {
            Live.logger().log(Level.WARNING, "Some blocks could not be changed", failure);
        }
    }
}
