package gopher.live.world;

import gopher.gen.Box;
import gopher.gen.Vec;
import gopher.live.Live;
import gopher.live.world.state.BlockStates;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import gopher.value.persistent.DataContainer;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.function.Predicate;
import org.bukkit.Chunk;
import org.bukkit.ChunkSnapshot;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.block.data.BlockData;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.persistence.PersistentDataContainer;
import org.bukkit.plugin.Plugin;

/** A column of a world. Like a block it only names a place. */
public abstract class HostChunk implements Chunk {
    static final String CLASS = "org.bukkit.craftbukkit.CraftChunk";
    private static final int WIDTH = 16;
    /** Slime chunks come from this formula over the seed of the world, which players know by heart. */
    private static final long SLIME_SALT = 987234911L;

    private HostWorld world;
    private int x;
    private int z;

    HostChunk at(HostWorld world, int x, int z) {
        this.world = world;
        this.x = x;
        this.z = z;
        return this;
    }

    @Override
    public int getX() {
        return x;
    }

    @Override
    public int getZ() {
        return z;
    }

    @Override
    public HostWorld getWorld() {
        return world;
    }

    @Override
    public Block getBlock(int blockX, int y, int blockZ) {
        if (blockX < 0 || blockX >= WIDTH || blockZ < 0 || blockZ >= WIDTH
                || y < world.getMinHeight() || y >= world.getMaxHeight()) {
            throw new IllegalArgumentException("no block of a chunk is at " + blockX + ", " + y + ", " + blockZ);
        }
        return world.getBlockAt(x << 4 | blockX, y, z << 4 | blockZ);
    }

    @Override
    public ChunkSnapshot getChunkSnapshot(
            boolean includeMaxBlockY, boolean includeBiome, boolean includeTemperatureRainfall, boolean includeLight) {
        return HostChunkSnapshot.of(world, x, z, includeBiome || includeTemperatureRainfall, includeLight);
    }

    @Override
    public boolean isEntitiesLoaded() {
        return isLoaded();
    }

    @Override
    public Entity[] getEntities() {
        Box box = new Box(new Vec(x << 4, -HostWorld.FAR, z << 4), new Vec((x << 4) + WIDTH, HostWorld.FAR, (z << 4) + WIDTH));
        List<Entity> inside = new ArrayList<>();
        for (Entity entity : world.entitiesIn(box)) {
            var at = entity.getLocation();
            if (at.getBlockX() >> 4 == x && at.getBlockZ() >> 4 == z) {
                inside.add(entity);
            }
        }
        return inside.toArray(Entity[]::new);
    }

    @Override
    public BlockState[] getTileEntities(boolean snapshot) {
        return getTileEntities(block -> true, snapshot).toArray(BlockState[]::new);
    }

    @Override
    public Collection<BlockState> getTileEntities(Predicate<? super Block> filter, boolean snapshot) {
        List<BlockState> states = new ArrayList<>();
        for (var place : Live.core().worldTiles(world.id(), x, z)) {
            Block block = world.getBlockAt(place.x(), place.y(), place.z());
            if (filter.test(block)) {
                states.add(BlockStates.of(block, snapshot));
            }
        }
        return states;
    }

    @Override
    public boolean isGenerated() {
        return world.isChunkGenerated(x, z);
    }

    @Override
    public boolean isLoaded() {
        return world.isChunkLoaded(x, z);
    }

    @Override
    public boolean load() {
        return load(true);
    }

    @Override
    public boolean load(boolean generate) {
        return world.loadChunk(x, z, generate);
    }

    @Override
    public boolean unload() {
        return unload(true);
    }

    @Override
    public boolean unload(boolean save) {
        return world.unloadChunk(x, z, save);
    }

    @Override
    public boolean isForceLoaded() {
        return world.isChunkForceLoaded(x, z);
    }

    @Override
    public void setForceLoaded(boolean forced) {
        world.setChunkForceLoaded(x, z, forced);
    }

    @Override
    public boolean addPluginChunkTicket(Plugin plugin) {
        return world.addPluginChunkTicket(x, z, plugin);
    }

    @Override
    public boolean removePluginChunkTicket(Plugin plugin) {
        return world.removePluginChunkTicket(x, z, plugin);
    }

    @Override
    public Collection<Plugin> getPluginChunkTickets() {
        return world.getPluginChunkTickets(x, z);
    }

    @Override
    public Collection<Player> getPlayersSeeingChunk() {
        return world.getPlayersSeeingChunk(x, z);
    }

    @Override
    public boolean isSlimeChunk() {
        return new java.util.Random(world.getSeed() + (long) (x * x * 4987142) + (long) (x * 5947611)
                + (long) (z * z) * 4392871L + (long) (z * 389711) ^ SLIME_SALT).nextInt(10) == 0;
    }

    @Override
    public boolean contains(BlockData block) {
        return getChunkSnapshot(false, false, false, false).contains(block);
    }

    @Override
    public PersistentDataContainer getPersistentDataContainer() {
        Compound stored = (Compound) NbtReader.network(Live.core().worldChunkData(world.id(), x, z));
        return DataContainer.of(stored).onChange(changed ->
                Live.core().worldSetChunkData(world.id(), x, z, NbtWriter.network(changed)));
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostChunk chunk && chunk.x == x && chunk.z == z && chunk.world == world;
    }

    @Override
    public int hashCode() {
        return (x * 31 + z) * 31 + world.id();
    }

    @Override
    public String toString() {
        return "CraftChunk{x=" + x + ", z=" + z + ", world=" + world.getName() + "}";
    }
}
