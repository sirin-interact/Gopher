package gopher.nms;

import gopher.live.Lent;

/** Everything of the core that plugins may change in official objects. */
final class Loans implements Lent.Lender {
    @Override
    public void hurry() {
        LiveItems.collectNewest();
    }

    @Override
    public void collect(boolean isLast) {
        StackTwin.settle();
        TileAccess.collect();
        LiveItems.collectAll();
        LiveItems.changed();
        if (isLast) {
            LiveItems.handOver();
        }
    }

    @Override
    public void changed() {
        LiveItems.changed();
    }

    /** Runs once per tick, for plugins that have kept something longer than for one call. */
    static void tick() {
        StackTwin.tick();
        TileAccess.settle();
        LiveItems.tick();
    }
}
