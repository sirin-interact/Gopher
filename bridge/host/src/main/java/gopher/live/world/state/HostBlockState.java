package gopher.live.world.state;

import gopher.gen.OpException;
import gopher.live.Fields;
import gopher.live.Live;
import gopher.live.inventory.LocalInventory;
import gopher.live.world.HostWorld;
import gopher.live.world.OldData;
import gopher.value.block.BlockNumbers;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtWriter;
import gopher.value.persistent.DataContainer;
import java.util.Collection;
import java.util.List;
import java.util.Objects;
import java.util.function.UnaryOperator;
import org.bukkit.Chunk;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.block.data.BlockData;
import org.bukkit.entity.Entity;
import org.bukkit.inventory.ItemStack;
import org.bukkit.material.MaterialData;
import org.bukkit.metadata.MetadataValue;
import org.bukkit.persistence.PersistentDataContainer;
import org.bukkit.plugin.Plugin;

/**
 * A copy of a block with everything in it. Changes reach the world with update, or at once when the state was asked for
 * without a snapshot.
 */
public abstract class HostBlockState implements BlockState, Fields {
    private static final int[] NOWHERE = new int[3];

    /** Land that is still being made, seen from one of its blocks. */
    public interface Home {
        HostWorld world();

        /** What an update of the state does. */
        boolean update(boolean force);

        /** What is inside of the block now, or null. */
        Compound tile();

        void tile(Compound now);
    }

    /** Null when the block is in no world. */
    private Block block;
    private int[] offset = NOWHERE;
    /** The land of the block while it is not in the world yet, or null. */
    private Home home;
    private BlockData data;
    private Compound tile;
    private UnaryOperator<Compound> twin;
    /** The type of that block entity. */
    private String kind;
    private boolean snapshot = true;
    /** When the world was asked last for what is inside. */
    private long moment;
    /** The number of the inventory that the block had then, or 0. */
    private int held;
    /** Somebody has exchanged all that is inside, and the world does not know yet. */
    private boolean replaced;
    private DataContainer container;
    private LocalInventory shown;

    void fill(Block block, BlockData data, String kind, Compound tile, boolean snapshot, int held) {
        this.block = block;
        this.data = data;
        this.tile = tile;
        this.kind = kind;
        this.snapshot = snapshot;
        this.held = held;
        moment = Live.core().lastMoment();
    }

    final int held() {
        return held;
    }

    /** The core has forgotten the inventory. What a plugin puts into this state from now on stays. */
    final void forget() {
        held = 0;
    }

    /** Where a block is inside of something that is in no world. */
    public final void at(int x, int y, int z) {
        offset = new int[] {x, y, z};
    }

    public final void home(Home home) {
        this.home = home;
    }

    final Home home() {
        return home;
    }

    /** What the block entity saves, or null for a block without one. */
    public final Compound tile() {
        if (!snapshot) {
            catchUp();
        }
        return localTile();
    }

    /** The same for a copy. A thread that only looks at this state gets what it has seen last, but that may have gone since. */
    public final Compound tileToCopy() {
        if (snapshot || replaced || kind == null || !hasPlace() || Live.onServerThread()) {
            return tile();
        }
        Compound now;
        try {
            now = BlockStates.insideOf(block, kind);
        } catch (OpException e) {
            Live.requireGone(e); // together with its world
            return tile();
        }
        if (now == null) {
            now = ContainerTraits.left(this, tile);
        }
        return twin == null ? now : twin.apply(now);
    }

    /** Saving a change must not fetch the old contents again. In particular a
     * forced update may have just placed a new, empty block. */
    private Compound localTile() {
        if (twin != null) {
            tile = twin.apply(tile);
        }
        return tile;
    }

    /** This is no copy, so it shows what others have changed since. What has left the world stays as it was last, but for its items. */
    private void catchUp() {
        if (kind == null || replaced || !hasPlace() || !Live.onServerThread()) {
            return;
        }
        long now = Live.core().moment();
        if (now == moment || !block.getWorld().isChunkLoaded(block.getX() >> 4, block.getZ() >> 4)) {
            return;
        }
        Compound inside = BlockStates.insideOf(block, kind);
        moment = Live.core().lastMoment();
        tile = inside != null ? inside : ContainerTraits.left(this, tile);
    }

    /** Somebody has the content in another form, too, and may change it there. The function adds what is new. */
    public final void twin(UnaryOperator<Compound> twin) {
        this.twin = twin;
    }

    /** Replaces all of it. The world changes with the next update. */
    public final void tile(Compound tile) {
        this.tile = tile;
        container = null;
        replaced = true;
    }

    /** The items of this copy that a player looks at and may change, or null. */
    final LocalInventory shown() {
        return shown;
    }

    final void shown(LocalInventory shown) {
        this.shown = shown;
    }

    /** The type of the block entity, or null. */
    public final String kindOfTile() {
        return kind;
    }

    /** Whether there is a world behind this copy. */
    public final boolean hasPlace() {
        return block != null;
    }

    @Override
    public final Object field(String name) {
        Object value = tile() == null ? null : tile.get(name);
        return value == null ? Compound.EMPTY : value;
    }

    @Override
    public final void field(String name, Object value) {
        change(before -> value instanceof Compound nothing && nothing.isEmpty() ? before.without(name) : before.with(name, value));
    }

    /** Changes what is inside, at once in the world when this is no copy. */
    final void change(UnaryOperator<Compound> change) {
        boolean live = !snapshot && hasPlace() && kind != null;
        // What this copy has seen can be old. Writing all of it would bring back items that somebody has taken out.
        Compound now = live ? BlockStates.insideOf(block, kind) : null;
        if (now != null) {
            tile = now;
        }
        tile = change.apply(localTile() == null ? Compound.EMPTY : tile);
        if (now != null && !tile.equals(now)) {
            saveTile();
        }
    }

    /** A plugin may have made another block of this copy, which cannot take what the old one had inside. */
    private void saveTile() {
        if (localTile() == null || kind == null || !kind.equals(BlockStates.entityOf(data))) {
            return;
        }
        Live.core().blockSetEntity(getWorld().id(), block.getX(), block.getY(), block.getZ(), NbtWriter.network(tile));
    }

    public boolean isSnapshot() {
        return snapshot;
    }

    public PersistentDataContainer getPersistentDataContainer() {
        if (container == null) {
            container = DataContainer.of(dataOfPlugins()).onChange(changed -> field(DataContainer.STORED, changed));
            if (!snapshot) {
                container.follow(this::dataOfPlugins);
            }
        }
        return container;
    }

    private Compound dataOfPlugins() {
        return field(DataContainer.STORED) instanceof Compound stored ? stored : Compound.EMPTY;
    }

    private Block place() {
        if (block == null) {
            throw new IllegalStateException("this state belongs to no block in a world");
        }
        return block;
    }

    @Override
    public Block getBlock() {
        return place();
    }

    @Override
    public HostWorld getWorld() {
        return block == null && home != null ? home.world() : (HostWorld) place().getWorld();
    }

    @Override
    public Chunk getChunk() {
        return place().getChunk();
    }

    @Override
    public int getX() {
        return block == null ? offset[0] : block.getX();
    }

    @Override
    public int getY() {
        return block == null ? offset[1] : block.getY();
    }

    @Override
    public int getZ() {
        return block == null ? offset[2] : block.getZ();
    }

    @Override
    public Location getLocation() {
        return block == null ? new Location(home == null ? null : home.world(), getX(), getY(), getZ()) : block.getLocation();
    }

    @Override
    public Location getLocation(Location target) {
        return block == null ? target : block.getLocation(target);
    }

    @Override
    public boolean isPlaced() {
        return block != null || home != null;
    }

    @Override
    public Material getType() {
        return data.getMaterial();
    }

    @Override
    public void setType(Material type) {
        if (type != getType()) {
            data = type.createBlockData();
        }
    }

    @Override
    public BlockData getBlockData() {
        return data.clone();
    }

    @Override
    public void setBlockData(BlockData data) {
        this.data = data.clone();
    }

    @Override
    @SuppressWarnings("deprecation")
    public MaterialData getData() {
        return OldData.dataOf(data);
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setData(MaterialData old) {
        data = BlockNumbers.block(old.getItemType(), old.getData());
    }

    @Override
    @SuppressWarnings("deprecation")
    public byte getRawData() {
        return OldData.of(data);
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setRawData(byte old) {
        data = BlockNumbers.block(getType(), old);
    }

    @Override
    public byte getLightLevel() {
        return place().getLightLevel();
    }

    @Override
    public boolean isCollidable() {
        return getType().isCollidable();
    }

    @Override
    public boolean isSuffocating() {
        return getType().isOccluding();
    }

    @Override
    public Collection<ItemStack> getDrops(ItemStack tool, Entity entity) {
        return place().getDrops(tool, entity);
    }

    @Override
    public boolean update() {
        return update(false);
    }

    @Override
    public boolean update(boolean force) {
        return update(force, true);
    }

    /** Fails when somebody has put another block there, unless forced. */
    @Override
    public boolean update(boolean force, boolean physics) {
        if (block == null) {
            return home == null || home.update(force);
        }
        BlockData now = block.getBlockData();
        if (now.getMaterial() != getType() && !force) {
            return false;
        }
        boolean gone = !snapshot && !replaced && kind != null && !kind.equals(BlockStates.entityOf(now));
        Compound left = gone ? ContainerTraits.left(this, tile()) : null;
        if (!now.equals(data)) {
            block.setBlockData(data, physics);
        }
        if (gone) {
            tile = left;
        }
        // The world has every change of a live state already, unless the block had gone.
        if (snapshot || replaced || gone) {
            saveTile();
            replaced = false;
        }
        if (getType() == Material.LECTERN) {
            StationTraits.OfLectern.signal(block);
        }
        return true;
    }

    @Override
    public BlockState copy() {
        return BlockStates.create(block, data.clone(), tileToCopy(), true);
    }

    @Override
    public BlockState copy(Location to) {
        return BlockStates.create(to.getBlock(), data.clone(), tileToCopy(), true);
    }

    @Override
    public void setMetadata(String name, MetadataValue value) {
        place().setMetadata(name, value);
    }

    @Override
    public List<MetadataValue> getMetadata(String name) {
        return place().getMetadata(name);
    }

    @Override
    public boolean hasMetadata(String name) {
        return place().hasMetadata(name);
    }

    @Override
    public void removeMetadata(String name, Plugin plugin) {
        place().removeMetadata(name, plugin);
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostBlockState state && state.data.equals(data)
                && Objects.equals(state.block, block) && Objects.equals(state.tile(), tile());
    }

    @Override
    public int hashCode() {
        return data.hashCode() * 31 + (block == null ? 0 : block.hashCode());
    }

    @Override
    public String toString() {
        return getClass().getSimpleName() + "{data=" + data + ", place=" + block + "}";
    }
}
