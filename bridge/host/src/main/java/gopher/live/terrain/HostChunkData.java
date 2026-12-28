package gopher.live.terrain;

import gopher.boot.HostContext;
import gopher.live.Registries;
import gopher.live.world.OldData;
import gopher.value.Values;
import gopher.value.block.BlockForms;
import gopher.value.block.BlockNumbers;
import org.bukkit.HeightMap;
import org.bukkit.Material;
import org.bukkit.block.Biome;
import org.bukkit.block.data.BlockData;
import org.bukkit.generator.ChunkGenerator;
import org.bukkit.material.MaterialData;

/** The blocks of a chunk while a plugin makes it. What is outside of the chunk is ignored. */
@SuppressWarnings("deprecation")
public abstract class HostChunkData implements ChunkGenerator.ChunkData {
    static final String CLASS = "org.bukkit.craftbukkit.generator.CraftChunkData";

    private Draft draft;
    private int minY;

    static HostChunkData of(Draft draft, int minY) {
        HostChunkData data = HostContext.current().synthesizer().create(CLASS);
        data.draft = draft;
        data.minY = minY;
        return data;
    }

    Draft draft() {
        return draft;
    }

    @Override
    public int getMinHeight() {
        return minY;
    }

    @Override
    public int getMaxHeight() {
        return minY + draft.height();
    }

    @Override
    public Biome getBiome(int x, int y, int z) {
        return Registries.BIOMES.get(draft.biome(x, y - minY, z));
    }

    private int state(int x, int y, int z) {
        return draft.holds(x, y - minY, z) ? draft.get(x, y - minY, z) : stateOf(Material.AIR);
    }

    private void state(int x, int y, int z, int state) {
        if (draft.holds(x, y - minY, z)) {
            draft.set(x, y - minY, z, state);
        }
    }

    @Override
    public void setBlock(int x, int y, int z, Material material) {
        state(x, y, z, stateOf(material));
    }

    @Override
    public void setBlock(int x, int y, int z, MaterialData material) {
        state(x, y, z, stateOf(material));
    }

    @Override
    public void setBlock(int x, int y, int z, BlockData block) {
        state(x, y, z, BlockForms.stateOf(block));
    }

    @Override
    public void setRegion(int fromX, int fromY, int fromZ, int toX, int toY, int toZ, Material material) {
        draft.fill(fromX, fromY - minY, fromZ, toX, toY - minY, toZ, stateOf(material));
    }

    @Override
    public void setRegion(int fromX, int fromY, int fromZ, int toX, int toY, int toZ, MaterialData material) {
        draft.fill(fromX, fromY - minY, fromZ, toX, toY - minY, toZ, stateOf(material));
    }

    @Override
    public void setRegion(int fromX, int fromY, int fromZ, int toX, int toY, int toZ, BlockData block) {
        draft.fill(fromX, fromY - minY, fromZ, toX, toY - minY, toZ, BlockForms.stateOf(block));
    }

    static int stateOf(Material material) {
        return Values.current().blocks().of(material).defaultState();
    }

    private static int stateOf(MaterialData material) {
        return BlockForms.stateOf(BlockNumbers.block(material.getItemType(), material.getData()));
    }

    @Override
    public Material getType(int x, int y, int z) {
        return Values.current().blocks().ofState(state(x, y, z)).material();
    }

    @Override
    public MaterialData getTypeAndData(int x, int y, int z) {
        return OldData.dataOf(getBlockData(x, y, z));
    }

    @Override
    public BlockData getBlockData(int x, int y, int z) {
        return BlockForms.of(state(x, y, z));
    }

    @Override
    public byte getData(int x, int y, int z) {
        return OldData.of(getBlockData(x, y, z));
    }

    @Override
    public int getHeight(HeightMap map, int x, int z) {
        return minY + Heights.above(map, draft.height(), y -> draft.get(x, y, z));
    }
}
