package gopher.adapter;

import gopher.gen.Err;
import gopher.gen.OpException;
import gopher.live.Live;
import gopher.live.world.HostWorld;
import gopher.live.world.Reactions;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtWriter;

/** How an editor reaches the blocks of one world. A chunk is nothing here, a place is a Spot and a block the number of its state. */
public class EditorAccess {
    private static final Object UPDATE = Editor.effects("UPDATE").stream().findFirst().orElse(null);

    private HostWorld world;
    private boolean updates;

    private record Spot(int x, int y, int z) {}

    final EditorAccess of(HostWorld world) {
        this.world = world;
        return this;
    }

    public void setCurrentSideEffectSet(Object effects) {
        updates = UPDATE != null && Editor.applies(effects, UPDATE);
    }

    public Object getChunk(int x, int z) {
        return this;
    }

    public boolean isChunkTicking(Object chunk) {
        return true;
    }

    public Object getPosition(int x, int y, int z) {
        return new Spot(x, y, z);
    }

    public Object toNative(Object state) {
        return Editor.number(Editor.idOf(state));
    }

    public Object getBlockState(Object chunk, Object at) {
        Spot spot = (Spot) at;
        return Editor.number(world.stateAt(spot.x, spot.y, spot.z));
    }

    /** Answers what was there, or null when nothing has changed. */
    public Object setBlockState(Object chunk, Object at, Object state) {
        Spot spot = (Spot) at;
        int old = world.stateAt(spot.x, spot.y, spot.z);
        int wanted = (Integer) state;
        if (old == wanted || spot.y < world.getMinHeight() || spot.y >= world.getMaxHeight()) {
            return null;
        }
        world.setState(spot.x, spot.y, spot.z, wanted, false);
        if (updates) {
            Reactions.settle(world, spot.x, spot.y, spot.z, old);
        }
        return Editor.number(old);
    }

    public Object getValidBlockForPosition(Object state, Object at) {
        Spot spot = (Spot) at;
        return Editor.number(Live.core().blockFit(world.id(), spot.x, spot.y, spot.z, (Integer) state));
    }

    public boolean updateTileEntity(Object at, Object tag) {
        Spot spot = (Spot) at;
        Compound data = Editor.data(tag).without("id").without("x").without("y").without("z");
        try {
            Live.core().blockSetEntity(world.id(), spot.x, spot.y, spot.z, NbtWriter.network(data));
            return true;
        } catch (OpException e) {
            if (e.code != Err.STATE) {
                throw e;
            }
            return false; // the block has no room for data
        }
    }

    public void updateBlock(Object at, Object old, Object now) {
        if (old != now) {
            Spot spot = (Spot) at;
            Reactions.settle(world, spot.x, spot.y, spot.z, (Integer) old);
        }
    }

    public void notifyNeighbors(Object at, Object old, Object now) {
        if (old != now) {
            Spot spot = (Spot) at;
            Reactions.answer(world, spot.x, spot.y, spot.z, (Integer) old);
        }
    }

    // Light, clients, mobs and points of interest follow every change by themselves, and shapes follow notifyNeighbors.

    public void updateLightingForBlock(Object at) {}

    public void notifyBlockUpdate(Object chunk, Object at, Object old, Object now) {}

    public void markBlockChanged(Object chunk, Object at) {}

    public void updateNeighbors(Object at, Object old, Object now, int depth) {}

    public void onBlockStateChange(Object at, Object old, Object now) {}
}
