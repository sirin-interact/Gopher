package gopher.live.terrain;

import gopher.gen.Err;
import gopher.gen.OpException;
import gopher.live.Registries;
import gopher.live.world.HostWorld;
import io.papermc.paper.registry.keys.tags.BiomeTagKeys;
import java.util.List;
import org.bukkit.Registry;
import org.bukkit.block.Biome;
import org.bukkit.generator.BiomeProvider;
import org.bukkit.generator.WorldInfo;

/** The biomes that the game gives a world, whatever plugins make of them. It has to make whole chunks for them. */
public final class UsualBiomes extends BiomeProvider {
    private final HostWorld world;
    private final Wild land;

    public UsualBiomes(HostWorld world) {
        this.world = world;
        land = new Wild(world, (made, x, z) -> made.clear());
    }

    /** What the game has made there already. */
    void keep(long place, Draft made) {
        land.keep(place, made.biomesAlone());
    }

    void forget() {
        land.forget();
    }

    @Override
    public Biome getBiome(WorldInfo info, int x, int y, int z) {
        int height = Math.clamp(y, world.getMinHeight(), world.getMaxHeight() - 1) - world.getMinHeight();
        try {
            return Registries.BIOMES.get(land.at(List.of(Terrain.place(x >> 4, z >> 4))).getFirst().biome(x & 15, height, z & 15));
        } catch (IllegalStateException e) {
            if (e.getCause() instanceof OpException refused && refused.code == Err.UNSUPPORTED) {
                throw new UnsupportedOperationException("Minecraft makes no biomes for " + world.getName(), e);
            }
            throw e;
        }
    }

    @Override
    public List<Biome> getBiomes(WorldInfo info) {
        return List.copyOf(Registry.BIOME.getTagValues(switch (world.getEnvironment()) {
            case NETHER -> BiomeTagKeys.IS_NETHER;
            case THE_END -> BiomeTagKeys.IS_END;
            default -> BiomeTagKeys.IS_OVERWORLD;
        }));
    }
}
