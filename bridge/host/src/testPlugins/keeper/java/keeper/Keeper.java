package keeper;

import java.io.File;
import java.io.IOException;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.List;
import java.util.Locale;
import java.util.TreeSet;
import org.bukkit.Bukkit;
import org.bukkit.Chunk;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.OfflinePlayer;
import org.bukkit.Raid;
import org.bukkit.Statistic;
import org.bukkit.World;
import org.bukkit.WorldCreator;
import org.bukkit.WorldType;
import org.bukkit.attribute.Attribute;
import org.bukkit.block.Block;
import org.bukkit.block.Chest;
import org.bukkit.block.TileState;
import org.bukkit.boss.DragonBattle;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.ArmorStand;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.entity.Villager;
import org.bukkit.entity.memory.MemoryKey;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.map.MapView;
import org.bukkit.persistence.PersistentDataContainer;
import org.bukkit.persistence.PersistentDataHolder;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.plugin.java.JavaPlugin;

/** Leaves data of its own wherever a plugin can, in a world of its own too, and tells later what is there. */
public final class Keeper extends JavaPlugin {
    private static final int HEIGHT = 180;

    @Override
    public void onEnable() {
        if (new File(getDataFolder(), "made").exists()) {
            annex();
        }
    }

    private static World annex() {
        return new WorldCreator("annex").type(WorldType.FLAT).seed(99).generateStructures(false).createWorld();
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] args) {
        try {
            if (args[0].equals("make")) {
                make();
            } else {
                show();
            }
        } catch (IOException | RuntimeException e) {
            getSLF4JLogger().error("cannot " + args[0], e);
        }
        say("done with " + args[0]);
        return true;
    }

    private void say(String text) {
        getServer().getConsoleSender().sendMessage("KEEPS " + text);
    }

    private void mark(PersistentDataHolder holder, String text) {
        PersistentDataContainer data = holder.getPersistentDataContainer();
        PersistentDataContainer inner = data.getAdapterContext().newPersistentDataContainer();
        inner.set(key("deep"), PersistentDataType.LONG_ARRAY, new long[] {1, -2, 3L << 40});
        data.set(key("text"), PersistentDataType.STRING, text);
        data.set(key("numbers"), PersistentDataType.INTEGER_ARRAY, new int[] {7, 8, 9});
        data.set(key("small"), PersistentDataType.BYTE, (byte) 3);
        data.set(key("exact"), PersistentDataType.DOUBLE, 0.1);
        data.set(key("inner"), PersistentDataType.TAG_CONTAINER, inner);
        data.set(key("words"), PersistentDataType.LIST.strings(), List.of("one", "", "zwölf"));
    }

    private String read(PersistentDataHolder holder) {
        if (holder == null) {
            return "nothing there";
        }
        PersistentDataContainer data = holder.getPersistentDataContainer();
        PersistentDataContainer inner = data.get(key("inner"), PersistentDataType.TAG_CONTAINER);
        return data.get(key("text"), PersistentDataType.STRING) + " " + Arrays.toString(data.get(key("numbers"), PersistentDataType.INTEGER_ARRAY)) + " "
                + data.get(key("small"), PersistentDataType.BYTE) + " " + data.get(key("exact"), PersistentDataType.DOUBLE) + " "
                + (inner == null ? null : Arrays.toString(inner.get(key("deep"), PersistentDataType.LONG_ARRAY))) + " "
                + data.get(key("words"), PersistentDataType.LIST.strings());
    }

    private NamespacedKey key(String name) {
        return new NamespacedKey(this, name);
    }

    private void make() throws IOException {
        getDataFolder().mkdirs();
        new File(getDataFolder(), "made").createNewFile();
        World annex = annex();
        annex.setTime(13012);
        annex.setSpawnLocation(3, -60, 5);
        annex.getWorldBorder().setCenter(1, 2);
        annex.getWorldBorder().setSize(777);
        annex.setPVP(false);
        annex.setChunkForceLoaded(2, 3, true);
        for (World world : List.of(Bukkit.getWorlds().getFirst(), annex)) {
            mark(world, "of " + world.getName());
            Chunk chunk = world.getChunkAt(1, 1);
            mark(chunk, "chunk of " + world.getName());
            Block block = world.getBlockAt(20, HEIGHT, 20);
            block.setType(Material.CHEST);
            Chest chest = (Chest) block.getState();
            mark(chest, "chest of " + world.getName());
            chest.update();
            ItemStack item = new ItemStack(Material.PAPER, 3);
            ItemMeta meta = item.getItemMeta();
            mark(meta, "item of " + world.getName());
            item.setItemMeta(meta);
            ((Chest) block.getState()).getInventory().setItem(4, item);
            ArmorStand stand = world.spawn(new Location(world, 24.5, HEIGHT, 20.5), ArmorStand.class);
            stand.setGravity(false);
            stand.setInvulnerable(true);
            stand.addScoreboardTag("kept");
            stand.setCustomNameVisible(true);
            mark(stand, "stand of " + world.getName());
        }
        for (Player player : Bukkit.getOnlinePlayers()) {
            mark(player, "player " + player.getName());
            player.setStatistic(Statistic.JUMP, 33);
            player.setStatistic(Statistic.MINE_BLOCK, Material.STONE, 5);
        }
    }

    private void show() {
        for (World world : Bukkit.getWorlds()) {
            String name = world.getName() + ": ";
            say(name + world.getKey() + " " + world.getEnvironment() + " " + world.getSeed() + " " + world.getUID() + " " + world.getDifficulty()
                    + " border " + world.getWorldBorder().getSize() + "@" + world.getWorldBorder().getCenter().toVector() + " forced " + world.getForceLoadedChunks().size());
            say(name + "spawn " + world.getSpawnLocation().toVector());
            say(name + "rules " + rules(world));
            say(name + "data " + read(world));
            for (Raid raid : world.getRaids()) {
                say(name + "raid at " + raid.getLocation().toVector() + " " + raid.getStatus() + " level " + raid.getBadOmenLevel() + " waves " + raid.getSpawnedGroups() + "/" + raid.getTotalGroups() + "/" + raid.getTotalWaves()
                        + " heroes " + raid.getHeroes());
            }
            DragonBattle battle = world.getEnderDragonBattle();
            if (battle != null) {
                say(name + "dragon killed " + battle.hasBeenPreviouslyKilled() + " portal " + place(battle.getEndPortalLocation()) + " phase " + battle.getRespawnPhase());
            }
        }
        for (World world : Arrays.asList(Bukkit.getWorlds().getFirst(), Bukkit.getWorld("annex"))) {
            if (world == null) {
                say("the annex is gone");
                continue;
            }
            String name = world.getName() + ": ";
            Chunk chunk = world.getChunkAt(1, 1);
            say(name + "chunk " + read(chunk));
            if (world.getBlockAt(20, HEIGHT, 20).getState() instanceof TileState state) {
                say(name + "chest " + read(state));
                ItemStack item = ((Chest) state).getInventory().getItem(4);
                say(name + "item " + (item == null ? null : item.getAmount() + " " + read(item.getItemMeta())));
            } else {
                say(name + "chest is gone");
            }
            Collection<Entity> near = world.getNearbyEntities(new Location(world, 24.5, HEIGHT, 20.5), 1, 1, 1, e -> e.getScoreboardTags().contains("kept"));
            near.forEach(e -> say(name + "stand " + e.getUniqueId() + " " + read(e)));
        }
        for (OfflinePlayer player : List.of(Bukkit.getOfflinePlayer("Alice"), Bukkit.getOfflinePlayer("Dora"))) {
            say(player.getName() + ": since " + player.getFirstPlayed() / 60_000 + " jumps " + player.getStatistic(Statistic.JUMP) + " stones " + player.getStatistic(Statistic.MINE_BLOCK, Material.STONE)
                    + " bed " + place(player.getRespawnLocation()) + " op " + player.isOp());
        }
        Player alice = Bukkit.getPlayerExact("Alice");
        if (alice != null) {
            say("Alice: data " + read(alice));
            List<String> done = new ArrayList<>();
            Bukkit.advancementIterator().forEachRemaining(a -> {
                if (!a.getKey().getKey().startsWith("recipes/") && !alice.getAdvancementProgress(a).getAwardedCriteria().isEmpty()) {
                    done.add(a.getKey() + "=" + new TreeSet<>(alice.getAdvancementProgress(a).getAwardedCriteria()));
                }
            });
            say("Alice: advancements " + new TreeSet<>(done));
            say("Alice: recipes " + new TreeSet<>(alice.getDiscoveredRecipes().stream().map(NamespacedKey::toString).toList()));
            say("Alice: health " + alice.getAttribute(Attribute.MAX_HEALTH).getBaseValue() + " scale " + alice.getAttribute(Attribute.SCALE).getValue() + " mode " + alice.getGameMode() + " level " + alice.getLevel());
        }
        MapView map = Bukkit.getMap(0);
        say("map " + (map == null ? null : map.getScale() + " " + map.getCenterX() + " " + map.getCenterZ() + " " + map.isLocked() + " " + (map.getWorld() == null ? null : map.getWorld().getName())));
        List<String> homes = new ArrayList<>();
        for (Villager villager : Bukkit.getWorlds().getFirst().getEntitiesByClass(Villager.class)) {
            if (villager.getScoreboardTags().contains("settled")) {
                homes.add(villager.getUniqueId() + " " + villager.getProfession().toString().toLowerCase(Locale.ROOT) + " " + villager.getVillagerLevel() + " " + villager.getVillagerExperience() + " home "
                        + place(villager.getMemory(MemoryKey.HOME)) + " work " + place(villager.getMemory(MemoryKey.JOB_SITE)) + " bell " + place(villager.getMemory(MemoryKey.MEETING_POINT)) + " trades " + villager.getRecipeCount()
                        + " reputations " + villager.getReputations().size());
            }
        }
        homes.stream().sorted().forEach(line -> say("world: villager " + line));
    }

    private static String place(Location at) {
        return at == null ? null : at.getWorld().getName() + " " + at.getBlockX() + " " + at.getBlockY() + " " + at.getBlockZ();
    }

    @SuppressWarnings("deprecation")
    private static List<String> rules(World world) {
        List<String> all = new ArrayList<>();
        for (String name : new TreeSet<>(Arrays.asList(world.getGameRules()))) {
            all.add(name + "=" + world.getGameRuleValue(name));
        }
        return all;
    }
}
