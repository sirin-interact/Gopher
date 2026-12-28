package gopher.live.terrain;

import gopher.boot.HostContext;
import gopher.live.Registries;
import org.bukkit.block.Biome;
import org.bukkit.generator.ChunkGenerator;

/** The biomes of a chunk while a plugin makes it. */
@SuppressWarnings("deprecation")
public abstract class HostBiomeGrid implements ChunkGenerator.BiomeGrid {
    static final String CLASS = "org.bukkit.craftbukkit.generator.CustomChunkGenerator$CustomBiomeGrid";

    private Draft draft;
    private int minY;

    static HostBiomeGrid of(Draft draft, int minY) {
        HostBiomeGrid grid = HostContext.current().synthesizer().create(CLASS);
        grid.draft = draft;
        grid.minY = minY;
        return grid;
    }

    @Override
    public Biome getBiome(int x, int z) {
        return getBiome(x, minY, z);
    }

    @Override
    public Biome getBiome(int x, int y, int z) {
        return Registries.BIOMES.get(draft.biome(x, y - minY, z));
    }

    @Override
    public void setBiome(int x, int z, Biome biome) {
        for (int y = 0; y < draft.height(); y++) {
            draft.biome(x, y, z, Registries.BIOMES.of(biome));
        }
    }

    @Override
    public void setBiome(int x, int y, int z, Biome biome) {
        if (draft.holds(x, y - minY, z)) {
            draft.biome(x, y - minY, z, Registries.BIOMES.of(biome));
        }
    }
}
