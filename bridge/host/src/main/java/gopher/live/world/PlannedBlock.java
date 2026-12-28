package gopher.live.world;

import gopher.gen.Pos;
import gopher.live.Live;

/** A block that handlers of an event see although the core has not put it into the world yet. Server thread only. */
public final class PlannedBlock implements AutoCloseable {
    private static PlannedBlock latest;

    private final PlannedBlock outer;
    private final HostWorld world;
    private final Pos at;
    private final int state;
    private boolean replaced;

    private PlannedBlock(HostWorld world, Pos at, int state) {
        this.world = world;
        this.at = at;
        this.state = state;
        outer = latest;
    }

    public static PlannedBlock show(HostWorld world, Pos at, int state) {
        return latest = new PlannedBlock(world, at, state);
    }

    private static PlannedBlock find(HostWorld world, int x, int y, int z) {
        if (latest == null || !Live.onServerThread()) {
            return null;
        }
        for (PlannedBlock planned = latest; planned != null; planned = planned.outer) {
            if (!planned.replaced && planned.world == world && planned.at.x() == x && planned.at.y() == y
                    && planned.at.z() == z) {
                return planned;
            }
        }
        return null;
    }

    /** The state that handlers see at this place, or a negative number when nothing is planned there. */
    public static int at(HostWorld world, int x, int y, int z) {
        PlannedBlock planned = find(world, x, y, z);
        return planned == null ? -1 : planned.state;
    }

    /** A handler has put something else there. That counts from now on. */
    static void replaced(HostWorld world, int x, int y, int z) {
        PlannedBlock planned = find(world, x, y, z);
        if (planned != null) {
            planned.replaced = true;
        }
    }

    @Override
    public void close() {
        latest = outer;
    }
}
