package gopher.live.terrain;

import gopher.boot.HostContext;
import gopher.live.Registries;
import gopher.live.world.HostWorld;
import gopher.live.world.state.BlockStates;
import gopher.value.Values;
import gopher.value.block.BlockForms;
import gopher.value.nbt.Compound;
import java.util.ArrayList;
import java.util.List;
import org.bukkit.HeightMap;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.block.Biome;
import org.bukkit.block.BlockState;
import org.bukkit.block.data.BlockData;
import org.bukkit.generator.LimitedRegion;

/** A chunk with those around it, as populators see them before they are in the world. */
public abstract class HostRegion implements LimitedRegion {
    static final String CLASS = "org.bukkit.craftbukkit.generator.CraftLimitedRegion";
    static final int CHUNKS = 9;
    private static final int SIDE = 3;
    private static final int BUFFER = 16;

    private HostWorld world;
    private int centerX;
    private int centerZ;
    private int minY;
    /** By rows from the north west. Somebody else may read them too. */
    private Draft[] land;
    private Decoration[] changes;

    static HostRegion around(HostWorld world, int centerX, int centerZ, Draft[] land) {
        HostRegion region = HostContext.current().synthesizer().create(CLASS);
        region.world = world;
        region.centerX = centerX;
        region.centerZ = centerZ;
        region.minY = world.getMinHeight();
        region.land = land;
        region.changes = new Decoration[CHUNKS];
        for (int i = 0; i < CHUNKS; i++) {
            region.changes[i] = new Decoration();
        }
        return region;
    }

    Decoration[] changes() {
        return changes;
    }

    private int chunkAt(int x, int z) {
        return ((z >> 4) - centerZ + 1) * SIDE + (x >> 4) - centerX + 1;
    }

    private void check(int x, int y, int z) {
        if (!isInRegion(x, y, z)) {
            throw new IllegalArgumentException(x + ", " + y + ", " + z + " is outside of the region around the chunk "
                    + centerX + ", " + centerZ);
        }
    }

    private int state(int x, int y, int z) {
        int chunk = chunkAt(x, z);
        Integer changed = changes[chunk].state(Decoration.key(x, y - minY, z));
        return changed == null ? land[chunk].get(x & 15, y - minY, z & 15) : changed;
    }

    @Override
    public HostWorld getWorld() {
        return world;
    }

    @Override
    public NamespacedKey getKey() {
        return world.getKey();
    }

    @Override
    public int getBuffer() {
        return BUFFER;
    }

    @Override
    public int getCenterChunkX() {
        return centerX;
    }

    @Override
    public int getCenterChunkZ() {
        return centerZ;
    }

    @Override
    public boolean isInRegion(Location at) {
        return isInRegion(at.getBlockX(), at.getBlockY(), at.getBlockZ());
    }

    @Override
    public boolean isInRegion(int x, int y, int z) {
        return Math.abs((x >> 4) - centerX) <= 1 && Math.abs((z >> 4) - centerZ) <= 1
                && y >= minY && y < minY + land[0].height();
    }

    @Override
    public Material getType(int x, int y, int z) {
        check(x, y, z);
        return Values.current().blocks().ofState(state(x, y, z)).material();
    }

    @Override
    public BlockData getBlockData(int x, int y, int z) {
        check(x, y, z);
        return BlockForms.of(state(x, y, z));
    }

    @Override
    public void setBlockData(int x, int y, int z, BlockData block) {
        check(x, y, z);
        changes[chunkAt(x, z)].state(Decoration.key(x, y - minY, z), BlockForms.stateOf(block));
    }

    @Override
    public BlockState getBlockState(int x, int y, int z) {
        BlockData data = getBlockData(x, y, z);
        int chunk = chunkAt(x, z);
        int key = Decoration.key(x, y - minY, z);
        Compound tile = changes[chunk].tile(key);
        if (tile == null && changes[chunk].state(key) == null) {
            tile = land[chunk].tile(x & 15, y - minY, z & 15);
        }
        return BlockStates.loose(data, tile);
    }

    @Override
    public void setBlockState(int x, int y, int z, BlockState block) {
        setBlockData(x, y, z, block.getBlockData());
        Compound tile = BlockStates.tileOf(block);
        if (tile != null) {
            changes[chunkAt(x, z)].tile(Decoration.key(x, y - minY, z), tile);
        }
    }

    @Override
    public List<BlockState> getTileEntities() {
        List<BlockState> found = new ArrayList<>();
        for (int i = 0; i < CHUNKS; i++) {
            int cornerX = centerX - 1 + i % SIDE << 4;
            int cornerZ = centerZ - 1 + i / SIDE << 4;
            land[i].tiles().keySet().forEach(key ->
                    found.add(getBlockState(cornerX + (key & 15), minY + (key >> 8), cornerZ + (key >> 4 & 15))));
        }
        return found;
    }

    @Override
    public Biome getBiome(int x, int y, int z) {
        check(x, y, z);
        int chunk = chunkAt(x, z);
        Integer changed = changes[chunk].biome(Decoration.key(x, y - minY, z));
        return Registries.BIOMES.get(changed == null ? land[chunk].biome(x & 15, y - minY, z & 15) : changed);
    }

    @Override
    public Biome getComputedBiome(int x, int y, int z) {
        return getBiome(x, y, z);
    }

    @Override
    public void setBiome(int x, int y, int z, Biome biome) {
        check(x, y, z);
        changes[chunkAt(x, z)].biome(Decoration.key(x, y - minY, z), Registries.BIOMES.of(biome));
    }

    @Override
    public int getHighestBlockYAt(int x, int z) {
        return getHighestBlockYAt(x, z, HeightMap.MOTION_BLOCKING);
    }

    @Override
    public int getHighestBlockYAt(Location at) {
        return getHighestBlockYAt(at.getBlockX(), at.getBlockZ());
    }

    @Override
    public int getHighestBlockYAt(Location at, HeightMap map) {
        return getHighestBlockYAt(at.getBlockX(), at.getBlockZ(), map);
    }

    @Override
    public int getHighestBlockYAt(int x, int z, HeightMap map) {
        check(x, minY, z);
        return minY + Heights.above(map, land[0].height(), y -> state(x, minY + y, z)) - 1;
    }
}
