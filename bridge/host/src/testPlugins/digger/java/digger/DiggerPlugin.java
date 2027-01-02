package digger;

import java.util.Map;
import java.util.Random;
import java.util.Set;
import java.util.TreeMap;
import org.bukkit.Bukkit;
import org.bukkit.Chunk;
import org.bukkit.ChunkSnapshot;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.WorldCreator;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Animals;
import org.bukkit.entity.Entity;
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
            Location spawn = world.getSpawnLocation();
            getLogger().info("opened " + world.getName() + " with the spawn " + spawn.getBlockX() + ' ' + spawn.getBlockY() + ' ' + spawn.getBlockZ());
        } else {
            getLogger().info("in " + name + " are " + count(Bukkit.getWorld(name), Integer.parseInt(arguments[2]), Integer.parseInt(arguments[3])) + " done");
        }
        return true;
    }

    private static Map<String, Integer> count(World world, int fromX, int fromZ) {
        Map<String, Integer> found = new TreeMap<>();
        for (int i = 0; i < SIDE * SIDE; i++) {
            Chunk chunk = world.getChunkAt(fromX + i % SIDE, fromZ + i / SIDE);
            ChunkSnapshot blocks = chunk.getChunkSnapshot(false, false, false);
            for (int y = world.getMinHeight(); y < world.getMaxHeight(); y++) {
                for (int column = 0; column < 256 && !blocks.isSectionEmpty(y - world.getMinHeight() >> 4); column++) {
                    found.merge(kind(blocks.getBlockType(column & 15, y, column >> 4)), 1, Integer::sum);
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
            case BEDROCK, GRASS_BLOCK, LAVA, WATER -> name.toLowerCase();
            default -> name.endsWith("_LEAVES") ? "leaves" : name.endsWith("COAL_ORE") ? "coal" : name.endsWith("RAIL") ? "rails" : "rest";
        };
    }

    private static class Chosen extends ChunkGenerator {
        final Set<String> parts;

        Chosen(Set<String> parts) {
            this.parts = parts;
        }

        @Override
        public boolean canSpawn(World world, int x, int z) {
            return !parts.contains("remote") || x == 7 && z == -11;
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
