package stage;

import java.io.File;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.Random;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import org.bukkit.Bukkit;
import org.bukkit.Difficulty;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Server;
import org.bukkit.World;
import org.bukkit.WorldCreator;
import org.bukkit.block.Biome;
import org.bukkit.boss.BarColor;
import org.bukkit.boss.BarFlag;
import org.bukkit.boss.BarStyle;
import org.bukkit.boss.KeyedBossBar;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.generator.BiomeProvider;
import org.bukkit.generator.BlockPopulator;
import org.bukkit.generator.ChunkGenerator;
import org.bukkit.generator.LimitedRegion;
import org.bukkit.generator.WorldInfo;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.scoreboard.Criteria;
import org.bukkit.scoreboard.DisplaySlot;
import org.bukkit.scoreboard.Objective;
import org.bukkit.scoreboard.Scoreboard;
import org.bukkit.scoreboard.Team;

/** Has a stage of quartz with a chest every other chunk, on which players get a board of their own. */
public final class StagePlugin extends JavaPlugin {
    private static final int FLOOR = 20;
    /** Chunks from here on are never finished. */
    private static final int SWAMP = 1000;

    @Override
    public ChunkGenerator getDefaultWorldGenerator(String world, String id) {
        return new Stage();
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        switch (arguments[0]) {
            case "open" -> {
                World world = new WorldCreator(arguments[1]).seed(7).generator(new Stage()).createWorld();
                sender.sendMessage("opened " + world.getName() + " with seed " + world.getSeed());
                if (sender instanceof Player player) {
                    player.teleport(world.getSpawnLocation().add(0.5, 0, 0.5));
                }
            }
            case "where" -> {
                File container = Bukkit.getWorldContainer();
                File world = Bukkit.getWorlds().getFirst().getWorldFolder();
                sender.sendMessage("worlds are in " + container.getName() + ' ' + new File(container, "world/level.dat").exists() + ' '
                        + world.getAbsoluteFile().toPath().normalize().startsWith(container.getAbsoluteFile().toPath().normalize()) + ' '
                        + Files.exists(level().resolve("level.dat")));
            }
            case "close" -> {
                World world = Bukkit.getWorld(arguments[1]);
                Location home = Bukkit.getWorlds().getFirst().getSpawnLocation();
                world.getPlayers().forEach(player -> player.teleport(home));
                sender.sendMessage("closed " + Bukkit.unloadWorld(world, true) + ' ' + (Bukkit.getWorld(arguments[1]) == null));
            }
            case "reset" -> reset(sender, Bukkit.getWorld(arguments[1]));
            case "swamp" -> ((Player) sender).getWorld().getChunkAtAsync(SWAMP, 0)
                    .whenComplete((chunk, failure) -> getLogger().info("out of the swamp"));
            case "board" -> board((Player) sender);
            case "bars" -> bars((Player) sender);
            case "count" -> {
                Objective objective = ((Player) sender).getScoreboard().getObjective(DisplaySlot.SIDEBAR);
                objective.getScore("Songs").setScore(objective.getScore("Songs").getScore() + 1);
                ((Player) sender).getScoreboard().resetScores("Guests");
            }
            default -> throw new IllegalArgumentException(arguments[0]);
        }
        return true;
    }

    /** Throws a world away and makes it again under the same name, all at once, as games do between two rounds. */
    private static void reset(CommandSender sender, World old) {
        WorldCreator creator = new WorldCreator(old.getKey()).copy(old).seed(9);
        Path folder = old.getWorldFolder().toPath().toAbsolutePath().normalize();
        boolean closed = Bukkit.unloadWorld(old, false);
        try {
            Files.move(folder, folder.resolveSibling(folder.getFileName() + "-" + System.nanoTime()));
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
        World world = creator.createWorld();
        world.setDifficulty(Difficulty.HARD);
        old.setDifficulty(Difficulty.EASY); // others may still know it
        old.setTime(old.getTime() + 1);
        old.setSpawnLocation(old.getSpawnLocation());
        if (!old.getEntities().isEmpty() || !old.getPlayers().isEmpty()) {
            throw new IllegalStateException("The old world has " + old.getEntities() + old.getPlayers());
        }
        sender.sendMessage("reset " + world.getKey() + ' ' + closed + ' ' + (world != old) + ' ' + world.getDifficulty()
                + ' ' + (Bukkit.getWorld(old.key()) == world));
    }

    /** Servers have this since 26.1. */
    private static Path level() {
        try {
            return (Path) Server.class.getMethod("getLevelDirectory").invoke(Bukkit.getServer());
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    /** Works with a bar of a command, and leaves one for commands. */
    private static void bars(Player player) {
        KeyedBossBar theirs = Bukkit.getBossBar(NamespacedKey.fromString("crew:lights"));
        player.sendMessage("lights " + theirs.getTitle() + ' ' + theirs.getColor() + ' ' + theirs.getStyle() + ' ' + theirs.getProgress() + ' '
                + theirs.getPlayers().contains(player) + ' ' + theirs.isVisible());
        theirs.setTitle("Dimmed");
        theirs.setProgress(0.75);
        theirs.addFlag(BarFlag.CREATE_FOG);
        theirs.addPlayer(player);
        KeyedBossBar mine = Bukkit.createBossBar(new NamespacedKey("stage", "sound"), "Sound", BarColor.GREEN, BarStyle.SEGMENTED_10);
        mine.addPlayer(player);
        List<String> all = new ArrayList<>();
        Bukkit.getBossBars().forEachRemaining(bar -> all.add(bar.getKey().toString()));
        player.sendMessage("bars " + all + ' ' + (Bukkit.getBossBar(mine.getKey()) == mine) + ' ' + Bukkit.getBossBar(new NamespacedKey("stage", "none")));
    }

    private static void board(Player player) {
        Scoreboard board = Bukkit.getScoreboardManager().getNewScoreboard();
        Objective objective = board.registerNewObjective("stage", Criteria.DUMMY, Component.text("On stage"));
        objective.setDisplaySlot(DisplaySlot.SIDEBAR);
        objective.getScore("Songs").setScore(3);
        objective.getScore("Guests").setScore(Bukkit.getOnlinePlayers().size());
        Team band = board.registerNewTeam("band");
        band.prefix(Component.text("* ", NamedTextColor.GOLD));
        band.addEntry(player.getName());
        player.setScoreboard(board);
    }

    private static final class Stage extends ChunkGenerator {
        @Override
        public void generateNoise(WorldInfo world, Random random, int x, int z, ChunkData chunk) {
            if (x >= SWAMP) {
                sleepForever();
            }
            chunk.setRegion(0, FLOOR, 0, 16, FLOOR + 1, 16, Material.QUARTZ_BLOCK);
        }

        private static void sleepForever() {
            while (true) {
                try {
                    Thread.sleep(Long.MAX_VALUE);
                } catch (InterruptedException ignored) {
                    continue;
                }
            }
        }

        @Override
        public BiomeProvider getDefaultBiomeProvider(WorldInfo world) {
            return new BiomeProvider() {
                @Override
                public Biome getBiome(WorldInfo info, int x, int y, int z) {
                    return Biome.CHERRY_GROVE;
                }

                @Override
                public List<Biome> getBiomes(WorldInfo info) {
                    return List.of(Biome.CHERRY_GROVE);
                }
            };
        }

        @Override
        public List<BlockPopulator> getDefaultPopulators(World world) {
            return List.of(new BlockPopulator() {
                @Override
                public void populate(WorldInfo info, Random random, int x, int z, LimitedRegion region) {
                    region.setType(x * 16 - 1, FLOOR + 1, z * 16 + 8, Material.CHEST);
                }
            });
        }

        @Override
        public Location getFixedSpawnLocation(World world, Random random) {
            return new Location(world, 8, FLOOR + 1, 8);
        }
    }
}
