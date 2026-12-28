package gopher.live.world;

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
        try {
            while (SectionCache.isWaiting()) {
                SectionCache.flushAll();
            }
            if (Reactions.isWaiting()) {
                Reactions.flush();
            }
        } catch (RuntimeException e) { // it belongs to an earlier change, not to the op that comes next
            Live.logger().log(Level.WARNING, "Some blocks could not be changed", e);
        }
    }
}
