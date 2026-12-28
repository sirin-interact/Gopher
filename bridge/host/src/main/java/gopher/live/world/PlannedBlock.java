package gopher.live.world;

import gopher.gen.BlockView;
import gopher.gen.Pos;
import gopher.live.Live;
import gopher.value.Values;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import org.bukkit.Material;

/** A block that handlers of an event see although the core has not put it into the world yet. Server thread only. */
public final class PlannedBlock implements AutoCloseable {
    private static PlannedBlock latest;

    private final PlannedBlock outer;
    private final HostWorld world;
    private final Pos at;
    private final int state;
    private boolean replaced;
    /** What plugins have put inside, or null. */
    private Compound tile;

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

    /** What handlers have put inside of the block, or null. */
    public static Compound tileAt(HostWorld world, int x, int y, int z) {
        PlannedBlock planned = find(world, x, y, z);
        return planned == null ? null : planned.tile;
    }

    /** Keeps what a handler puts inside until the core has the block. Answers whether there is such a block. */
    public static boolean keep(HostWorld world, int x, int y, int z, Compound tile) {
        PlannedBlock planned = find(world, x, y, z);
        if (planned == null) {
            return false;
        }
        planned.tile = tile;
        return true;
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
        if (tile != null && !replaced) {
            Live.nextTick(this::saveTile);
        }
    }

    /** By now the core has the block, unless somebody has refused it. What its item had inside stays. */
    private void saveTile() {
        if (Live.worlds().byId(world.id()) != world) {
            return;
        }
        BlockView now = Live.core().blockView(world.id(), at.x(), at.y(), at.z());
        if (kindOf(now.s()) == kindOf(state)) {
            Compound.Builder merged = Compound.builder();
            if (now.data() != null) {
                merged.putAll((Compound) NbtReader.network(now.data()));
            }
            Live.core().blockSetEntity(
                    world.id(), at.x(), at.y(), at.z(), NbtWriter.network(merged.putAll(tile).build()));
        }
    }

    private static Material kindOf(int state) {
        return Values.current().blocks().ofState(state).material();
    }
}
