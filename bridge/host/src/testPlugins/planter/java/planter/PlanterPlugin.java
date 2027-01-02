package planter;

import java.util.ArrayList;
import java.util.List;
import java.util.Random;
import org.bukkit.Bukkit;
import org.bukkit.Chunk;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.WorldCreator;
import org.bukkit.block.Biome;
import org.bukkit.block.Block;
import org.bukkit.block.Chest;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Pig;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason;
import org.bukkit.event.world.WorldInitEvent;
import org.bukkit.generator.BiomeProvider;
import org.bukkit.generator.BlockPopulator;
import org.bukkit.generator.LimitedRegion;
import org.bukkit.generator.WorldInfo;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.java.JavaPlugin;

/** Puts ores and a small building into the chunks of the game, and looks for them later. */
public final class PlanterPlugin extends JavaPlugin implements Listener {
    private static final int SKY = 300;
    private static final int DEEP = -40;

    @Override
    public void onEnable() {
        Bukkit.getPluginManager().registerEvents(this, this);
    }

    @EventHandler
    public void onInit(WorldInitEvent e) {
        if (e.getWorld().getEnvironment() == World.Environment.NORMAL) {
            e.getWorld().getPopulators().addAll(List.of(new Ores(), new Broken(), new Bridges()));
        }
    }

    @Override
    public BiomeProvider getDefaultBiomeProvider(String worldName, String id) {
        getLogger().info("asked for the biomes " + id + " of " + worldName);
        return "stripes".equals(id) ? new Stripes() : null;
    }

    /** Every second chunk is a desert, and deep down all are caves. */
    private static final class Stripes extends BiomeProvider {
        @Override
        public Biome getBiome(WorldInfo world, int x, int y, int z) {
            return y < 0 ? Biome.LUSH_CAVES : (x >> 4 & 1) == 0 ? Biome.DESERT : Biome.CHERRY_GROVE;
        }

        @Override
        public List<Biome> getBiomes(WorldInfo world) {
            return List.of(Biome.DESERT, Biome.CHERRY_GROVE, Biome.LUSH_CAVES);
        }
    }

    /** One block of emerald deep in the ground of each chunk. */
    private static final class Ores extends BlockPopulator {
        @Override
        public void populate(WorldInfo world, Random random, int x, int z, LimitedRegion region) {
            region.setType(x * 16 + 3, DEEP, z * 16 + 3, Material.EMERALD_BLOCK);
        }
    }

    /** Fails in every second chunk, after it has done some harm. */
    private static final class Broken extends BlockPopulator {
        @Override
        public void populate(WorldInfo world, Random random, int x, int z, LimitedRegion region) {
            if ((x + z & 1) == 0) {
                region.setType(x * 16 + 3, DEEP, z * 16 + 3, Material.TNT);
                region.spawnEntity(new Location(null, x * 16 + 5, SKY + 2, z * 16 + 5), EntityType.CREEPER, false);
                throw new IllegalStateException("the planter does this on purpose");
            }
        }
    }

    /** A beam from the middle of each chunk to that of the next one in the east, with a chest and a pig. */
    private static final class Bridges extends BlockPopulator {
        @Override
        public void populate(WorldInfo world, Random random, int x, int z, LimitedRegion region) {
            int y = SKY + (x & 1);
            for (int i = 8; i < 24; i++) {
                region.setType(x * 16 + i, y, z * 16 + 8, Material.OAK_PLANKS);
            }
            region.setBlockData(x * 16 + 8, y + 1, z * 16 + 8, Material.CHEST.createBlockData());
            Chest chest = (Chest) region.getBlockState(x * 16 + 8, y + 1, z * 16 + 8);
            chest.getSnapshotInventory().setItem(4, new ItemStack(Material.DIAMOND, 3));
            chest.update();
            region.spawn(new Location(null, x * 16 + 10.5, y + 1, z * 16 + 8.5), Pig.class, pig -> {
                pig.setAI(false);
                pig.setPersistent(true);
                pig.addScoreboardTag("planted");
            });
        }
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] args) {
        World world = Bukkit.getWorlds().getFirst();
        List<String> wrong = new ArrayList<>();
        switch (args[0]) {
            case "look" -> look(world, Integer.parseInt(args[1]), Integer.parseInt(args[2]), wrong);
            case "late" -> world.getPopulators().add(new Late());
            case "signs" -> {
                Chunk chunk = world.getChunkAt(Integer.parseInt(args[1]), Integer.parseInt(args[2]));
                expect(wrong, Material.LAPIS_BLOCK, chunk.getBlock(1, SKY, 1));
                expect(wrong, Material.COAL_BLOCK, chunk.getBlock(1, SKY + 1, 1));
            }
            case "stripes" -> {
                int x = Integer.parseInt(args[1]) * 16;
                int z = Integer.parseInt(args[2]) * 16;
                for (int i = 0; i < 32; i += 4) {
                    for (int y : new int[] {world.getMinHeight(), -4, 0, world.getMaxHeight() - 1}) {
                        Biome want = new Stripes().getBiome(world, x + i, y, z + i);
                        Biome is = world.getBiome(x + i, y, z + i);
                        if (is != want) {
                            wrong.add(y + " is " + is + " and not " + want);
                        }
                    }
                }
                if (!(world.getBiomeProvider() instanceof Stripes) || Bukkit.getWorlds().get(1).getBiomeProvider() != null) {
                    wrong.add("the providers are " + world.getBiomeProvider() + " and " + Bukkit.getWorlds().get(1).getBiomeProvider());
                }
                if (world.getGenerator() == null && world.getBlockAt(x, world.getMinHeight(), z).getType() != Material.BEDROCK) {
                    wrong.add("the land is not that of the game");
                }
            }
            case "both" -> { // the settings name a generator for this world
                World both = new WorldCreator("both").biomeProvider(new Stripes()).createWorld();
                if (both.getGenerator() == null || !(both.getBiomeProvider() instanceof Stripes)) {
                    wrong.add("they are " + both.getGenerator() + " and " + both.getBiomeProvider());
                }
                Bukkit.unloadWorld(both, false);
            }
            default -> wrong.add("nobody knows " + args[0]);
        }
        getLogger().info(String.join(" ", args) + (wrong.isEmpty() ? " is well" : " is wrong: " + wrong));
        return true;
    }

    private static void expect(List<String> wrong, Material want, Block block) {
        if (block.getType() != want) {
            wrong.add(block.getX() + " " + block.getY() + " " + block.getZ() + " is " + block.getType() + " and not " + want);
        }
    }

    private static void look(World world, int x, int z, List<String> wrong) {
        Chunk chunk = world.getChunkAt(x, z);
        int y = SKY + (x & 1);
        int before = SKY + (x - 1 & 1);
        expect(wrong, Material.EMERALD_BLOCK, chunk.getBlock(3, DEEP, 3));
        expect(wrong, Material.BEDROCK, chunk.getBlock(3, world.getMinHeight(), 3));
        for (int i = 0; i < 16; i++) {
            expect(wrong, Material.OAK_PLANKS, chunk.getBlock(i, i < 8 ? before : y, 8));
        }
        if (!(chunk.getBlock(8, y + 1, 8).getState() instanceof Chest chest) || chest.getBlockInventory().getItem(4) == null
                || chest.getBlockInventory().getItem(4).getAmount() != 3) {
            wrong.add("the chest is " + chunk.getBlock(8, y + 1, 8).getState());
        }
        chunk.load();
        long pigs = List.of(chunk.getEntities()).stream().filter(being -> being.getScoreboardTags().contains("planted")
                && being.getEntitySpawnReason() == SpawnReason.NATURAL).count(); // as on Paper
        if (pigs != 1) {
            wrong.add(pigs + " pigs");
        }
        if (List.of(chunk.getEntities()).stream().anyMatch(being -> being.getType() == EntityType.CREEPER && being.getLocation().getY() > SKY)) {
            wrong.add("a creeper of a populator that failed");
        }
    }

    /** Both kinds at once. */
    private static final class Late extends BlockPopulator {
        @Override
        public void populate(WorldInfo world, Random random, int x, int z, LimitedRegion region) {
            region.setType(x * 16 + 1, SKY, z * 16 + 1, Material.LAPIS_BLOCK);
        }

        @Override
        @SuppressWarnings("deprecation")
        public void populate(World world, Random random, Chunk chunk) {
            chunk.getBlock(1, SKY + 1, 1).setType(chunk.getBlock(1, SKY, 1).getType() == Material.LAPIS_BLOCK ? Material.COAL_BLOCK : Material.DIRT);
        }
    }
}
