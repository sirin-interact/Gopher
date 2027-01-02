package gopher.live.world;

import gopher.live.Live;
import org.bukkit.event.block.BlockPhysicsEvent;

/**
 * Which blocks take notice of a change with physics. The core knows that from what its blocks do, and tells it once. Server thread only.
 */
final class Notices {
    private static final int ANSWERS = 1;
    private static final int ACTS = 2;
    private static byte[] ofStates;

    private Notices() {}

    /** Whether all that matters is in the table. Who listens to physics wants to hear of every neighbour. */
    static boolean areAll() {
        return BlockPhysicsEvent.getHandlerList().getRegisteredListeners().length == 0;
    }

    private static int of(int state) {
        if (ofStates == null) {
            ofStates = Live.core().serverNotices();
        }
        return ofStates[state];
    }

    /** Whether a block may do something when one next to it changes. */
    static boolean answers(int state) {
        return (of(state) & ANSWERS) != 0;
    }

    /** Whether more happens than its neighbours notice when such a block comes or goes. */
    static boolean acts(int state) {
        return (of(state) & ACTS) != 0;
    }
}
