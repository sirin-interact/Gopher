package digger;

import java.util.List;
import java.util.Map;
import java.util.Random;
import java.util.Set;
import java.util.TreeMap;
import org.bukkit.Bukkit;
import org.bukkit.Chunk;
import org.bukkit.ChunkSnapshot;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.WorldCreator;
import org.bukkit.block.Biome;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Animals;
import org.bukkit.entity.Entity;
import org.bukkit.generator.BiomeProvider;
import org.bukkit.generator.ChunkGenerator;
import org.bukkit.generator.WorldInfo;
import org.bukkit.plugin.java.JavaPlugin;

/** Has worlds of which the game makes only the parts that somebody names. */
public final class DiggerPlugin extends JavaPlugin {
    private static final long SEED = 4711;
    private static final int SIDE = 6;

    @Override
    public ChunkGenerator getDefaultWorldGenerator(String world, String id) {
        return new Chosen(Set.of(id.split(",")));
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        String name = arguments[1];
        if (arguments[0].equals("open")) {
            Set<String> parts = Set.of(arguments[2].split(","));
            ChunkGenerator generator = parts.contains("chunkwise") ? new Chunkwise(parts) : new Chosen(parts);
            World world = new WorldCreator(name).seed(SEED).generator(generator).createWorld();
            getLogger().info("opened " + world.getName());
        } else {
            getLogger().info("in " + name + " are " + count(Bukkit.getWorld(name), Integer.parseInt(arguments[2]), Integer.parseInt(arguments[3])) + " done");
        }
        return true;
    }

    private static int hill(int x, int z) {
        return (int) (75 + 10 * Math.sin(x / 12D) * Math.cos(z / 12D));
    }

    private static Map<String, Integer> count(World world, int fromX, int fromZ) {
        Map<String, Integer> found = new TreeMap<>();
        for (int i = 0; i < SIDE * SIDE; i++) {
            Chunk chunk = world.getChunkAt(fromX + i % SIDE, fromZ + i / SIDE);
            ChunkSnapshot blocks = chunk.getChunkSnapshot(false, false, false);
            for (int y = world.getMinHeight(); y < world.getMaxHeight(); y++) {
                for (int column = 0; column < 256 && !blocks.isSectionEmpty(y - world.getMinHeight() >> 4); column++) {
                    int x = column & 15;
                    int z = column >> 4;
                    Material block = blocks.getBlockType(x, y, z);
                    found.merge(kind(block), 1, Integer::sum);
                    if (block.isSolid() != y < hill((chunk.getX() << 4) + x, (chunk.getZ() << 4) + z)) {
                        found.merge("strange", 1, Integer::sum);
                    }
                }
            }
            for (Entity entity : chunk.getEntities()) {
                found.merge(entity instanceof Animals ? "animals" : "others", 1, Integer::sum);
            }
            found.merge("structures", chunk.getStructures().size(), Integer::sum);
        }
        return found;
    }

    private static String kind(Material block) {
        String name = block.name();
        return switch (block) {
            case BEDROCK, CHEST, GRASS_BLOCK, LAVA, WATER -> name.toLowerCase();
            default -> name.endsWith("_LEAVES") ? "leaves" : name.endsWith("COAL_ORE") ? "coal" : name.endsWith("RAIL") ? "rails" : "rest";
        };
    }

    private static class Chosen extends ChunkGenerator {
        final Set<String> parts;

        Chosen(Set<String> parts) {
            this.parts = parts;
        }

        /** Hills of stone with a chest in each chunk, when the game makes no ground. */
        @Override
        public void generateNoise(WorldInfo world, Random random, int x, int z, ChunkData chunk) {
            if (parts.contains("noise")) {
                return;
            }
            for (int column = 0; column < 256; column++) {
                int top = hill((x << 4) + (column & 15), (z << 4) + (column >> 4));
                chunk.setRegion(column & 15, world.getMinHeight(), column >> 4, (column & 15) + 1, top, (column >> 4) + 1, Material.STONE);
                if (parts.contains("meadow")) {
                    chunk.setBlock(column & 15, top, column >> 4, Material.GRASS_BLOCK);
                }
            }
            chunk.setBlock(8, 20, 8, Material.CHEST);
        }

        @Override
        public BiomeProvider getDefaultBiomeProvider(WorldInfo world) {
            return parts.contains("noise") ? null : new BiomeProvider() {
                @Override
                public Biome getBiome(WorldInfo world, int x, int y, int z) {
                    return Biome.FOREST;
                }

                @Override
                public List<Biome> getBiomes(WorldInfo world) {
                    return List.of(Biome.FOREST);
                }
            };
        }

        @Override
        public boolean shouldGenerateNoise() {
            return parts.contains("noise");
        }

        @Override
        public boolean shouldGenerateSurface() {
            return parts.contains("surface");
        }

        @Override
        public boolean shouldGenerateCaves() {
            return parts.contains("caves");
        }

        @Override
        public boolean shouldGenerateDecorations() {
            return parts.contains("decorations");
        }

        @Override
        public boolean shouldGenerateMobs() {
            return parts.contains("mobs");
        }

        @Override
        public boolean shouldGenerateStructures() {
            return parts.contains("structures");
        }
    }

    /** Says the same for each chunk, which counts more than what the others say. */
    private static final class Chunkwise extends ChunkGenerator {
        private final Set<String> parts;

        Chunkwise(Set<String> parts) {
            this.parts = parts;
        }

        @Override
        public boolean shouldGenerateNoise(WorldInfo world, Random random, int x, int z) {
            return parts.contains("noise");
        }

        @Override
        public boolean shouldGenerateSurface(WorldInfo world, Random random, int x, int z) {
            return parts.contains("surface");
        }

        @Override
        public boolean shouldGenerateCaves() {
            return true;
        }

        @Override
        public boolean shouldGenerateCaves(WorldInfo world, Random random, int x, int z) {
            return parts.contains("caves");
        }
    }
}
