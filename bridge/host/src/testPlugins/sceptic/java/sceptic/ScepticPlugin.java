package sceptic;

import com.destroystokyo.paper.entity.ai.Goal;
import com.destroystokyo.paper.entity.ai.GoalKey;
import com.destroystokyo.paper.entity.ai.GoalType;
import com.destroystokyo.paper.entity.ai.VanillaGoal;
import java.lang.ref.WeakReference;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.Collections;
import java.util.Deque;
import java.util.EnumSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Random;
import java.util.TreeMap;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.Consumer;
import java.util.function.Supplier;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.GameMode;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.World;
import org.bukkit.WorldCreator;
import org.bukkit.WorldType;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.block.Biome;
import org.bukkit.block.Block;
import org.bukkit.block.Container;
import org.bukkit.boss.BarColor;
import org.bukkit.boss.BarStyle;
import org.bukkit.boss.BossBar;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.damage.DamageSource;
import org.bukkit.damage.DamageType;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.event.Event;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.EntityDamageEvent;
import org.bukkit.event.entity.EntityRemoveEvent;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.event.world.ChunkUnloadEvent;
import org.bukkit.event.world.WorldUnloadEvent;
import org.bukkit.inventory.EquipmentSlotGroup;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.PlayerInventory;
import org.bukkit.inventory.meta.Damageable;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.metadata.FixedMetadataValue;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.scoreboard.Criteria;
import org.bukkit.scoreboard.Scoreboard;
import org.bukkit.util.Vector;

/** Does this and that, also in the middle of events and on other threads, and asks the core after each deed whether the server remembers what is true. */
public final class ScepticPlugin extends JavaPlugin implements Listener {
    private static final List<String> EVENTS = List.of(
            "org.bukkit.event.player.PlayerLoginEvent", "org.spigotmc.event.player.PlayerSpawnLocationEvent", "org.bukkit.event.player.PlayerJoinEvent", "org.bukkit.event.player.PlayerQuitEvent",
            "org.bukkit.event.player.PlayerTeleportEvent", "org.bukkit.event.player.PlayerChangedWorldEvent", "org.bukkit.event.player.PlayerRespawnEvent",
            "com.destroystokyo.paper.event.player.PlayerPostRespawnEvent", "org.bukkit.event.entity.PlayerDeathEvent", "org.bukkit.event.player.PlayerGameModeChangeEvent",
            "org.bukkit.event.player.PlayerItemHeldEvent", "org.bukkit.event.player.PlayerMoveEvent", "org.bukkit.event.player.PlayerVelocityEvent",
            "org.bukkit.event.player.PlayerDropItemEvent", "org.bukkit.event.player.PlayerCommandPreprocessEvent", "org.bukkit.event.player.PlayerLevelChangeEvent",
            "org.bukkit.event.player.PlayerKickEvent", "org.bukkit.event.player.PlayerItemDamageEvent", "org.bukkit.event.player.PlayerInteractEvent",
            "com.destroystokyo.paper.event.player.PlayerArmorChangeEvent", "io.papermc.paper.event.player.PlayerInventorySlotChangeEvent",
            "org.bukkit.event.inventory.InventoryOpenEvent", "org.bukkit.event.inventory.InventoryCloseEvent", "org.bukkit.event.inventory.InventoryClickEvent",
            "org.bukkit.event.entity.EntityDamageEvent", "org.bukkit.event.entity.EntityDeathEvent", "org.bukkit.event.entity.EntityTeleportEvent",
            "org.bukkit.event.entity.EntityMountEvent", "org.bukkit.event.entity.EntityDismountEvent", "org.bukkit.event.entity.EntityPotionEffectEvent",
            "org.bukkit.event.entity.EntityRegainHealthEvent", "org.bukkit.event.entity.EntityPickupItemEvent", "org.bukkit.event.entity.CreatureSpawnEvent",
            "org.bukkit.event.entity.ItemSpawnEvent", "org.bukkit.event.entity.EntityRemoveEvent", "org.bukkit.event.entity.EntityCombustEvent",
            "com.destroystokyo.paper.event.entity.EntityAddToWorldEvent", "com.destroystokyo.paper.event.entity.EntityRemoveFromWorldEvent",
            "io.papermc.paper.event.entity.EntityEquipmentChangedEvent", "org.bukkit.event.block.BlockPhysicsEvent", "org.bukkit.event.block.BlockBreakEvent",
            "org.bukkit.event.block.BlockFadeEvent", "org.bukkit.event.world.ChunkLoadEvent", "org.bukkit.event.world.ChunkUnloadEvent",
            "org.bukkit.event.world.WorldLoadEvent", "org.bukkit.event.world.WorldUnloadEvent", "org.bukkit.event.world.WorldInitEvent");
    private static final List<Material> THINGS = List.of(Material.STONE, Material.DIAMOND_SWORD, Material.APPLE, Material.IRON_CHESTPLATE, Material.ARROW,
            Material.BUNDLE, Material.SHULKER_BOX, Material.WRITTEN_BOOK, Material.SHIELD, Material.OAK_PLANKS);
    private static final List<Material> GROUND = List.of(Material.STONE, Material.AIR, Material.SAND, Material.OAK_STAIRS, Material.TORCH, Material.CHEST,
            Material.REDSTONE_WIRE, Material.WATER, Material.GLASS);
    private static final List<EntityType> BEINGS = List.of(EntityType.COW, EntityType.ZOMBIE, EntityType.ARMOR_STAND, EntityType.VILLAGER, EntityType.OAK_BOAT,
            EntityType.HORSE, EntityType.ITEM_DISPLAY);
    private static final int WIDTH = 41;
    /** The bit of the dead among the flags of the bridge. */
    private static final int DEAD = 1 << 13;
    private static final int LOW = -64;

    private final Random random = new Random(1);
    private final Map<String, Runnable> deeds = new LinkedHashMap<>();
    private final List<Entity> known = new ArrayList<>();
    private final Deque<String> lately = new ArrayDeque<>();
    private final Map<String, String> lies = new TreeMap<>();
    private final Map<String, String> faults = new TreeMap<>();
    private final AtomicInteger answers = new AtomicInteger();
    private final Object[] numbers = Truth.type("gen.Num").getEnumConstants();
    /** Everybody and everything that has gone, by kind. Nobody but plugins may hold them any longer. */
    private final Map<String, List<WeakReference<Object>>> former = new TreeMap<>();
    private String only = "";
    /** Nobody can do anything in there while its entities leave. */
    private World closing;
    /** Whether plugins do much with everybody who comes. */
    private boolean welcome;
    private int depth;
    private int odds;
    private int done;
    private int left;

    @Override
    public void onEnable() {
        for (String name : EVENTS) {
            try {
                Class<? extends Event> type = Class.forName(name).asSubclass(Event.class);
                Bukkit.getPluginManager().registerEvent(type, this, EventPriority.NORMAL, (listener, event) -> hear(event), this);
            } catch (ClassNotFoundException missing) {
                getLogger().info("There is no " + name);
            }
        }
        new WorldCreator("doubt").type(WorldType.FLAT).generateStructures(false).createWorld();
        fill();
        Bukkit.getScheduler().runTaskTimer(this, () -> {
            for (int i = 0; odds > 0 && left > 0 && i < 10; i++, left--) {
                round();
            }
            if (odds > 0 && left == 0) {
                odds = 0;
                report();
            }
        }, 1, 1);
    }

    /** sceptic ROUNDS ODDS [DEED]: with odds of one to so many, events get a deed of their own. The other words begin a case of its own. */
    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        Player player = arguments.length > 1 ? Bukkit.getPlayerExact(arguments[1]) : null;
        switch (arguments[0]) {
            case "arena" -> arena(player);
            case "command" -> byCommand(player);
            case "follow" -> follow(player);
            case "odd" -> odd(player);
            case "emigrate" -> emigrate(player);
            case "window" -> window(player);
            case "beside" -> beside(Integer.parseInt(arguments[1]));
            case "herd" -> herd(Integer.parseInt(arguments[1]));
            case "weigh" -> weigh();
            case "welcome" -> welcome = true;
            default -> {
                left = Integer.parseInt(arguments[0]);
                odds = Integer.parseInt(arguments[1]);
                only = arguments.length > 2 ? arguments[2] : "";
            }
        }
        return true;
    }

    private void expect(String what, Object now, Object wanted) {
        if (!wanted.equals(now)) {
            getLogger().severe(what + ": " + now + " instead of " + wanted);
        }
    }

    /** Somebody leaves a world, which is then closed. */
    private void arena(Player player) {
        World arena = new WorldCreator("arena").type(WorldType.FLAT).generateStructures(false).createWorld();
        Location home = player.getLocation();
        player.teleport(arena.getSpawnLocation());
        Entity cow = arena.spawnEntity(arena.getSpawnLocation(), EntityType.COW);
        Bukkit.getScheduler().runTaskLater(this, () -> {
            expect("The world in the arena", Insides.level(player), arena);
            Block block = arena.getBlockAt(0, LOW + 1, 0);
            player.teleport(home);
            expect("Whether the arena is closed", Bukkit.unloadWorld(arena, false), true);
            Bukkit.getScheduler().runTask(this, () -> {
                expect("The world after the arena", Insides.level(player), home.getWorld());
                expect("Whether chunks are loaded there", block.getChunk().isLoaded(), false);
                expect("The world of the cow", cow.getWorld(), arena);
                expect("The beings in the closed world", arena.getPlayers().size() + arena.getEntities().size() + arena.getPlayerCount() + arena.getEntityCount(), 0);
                expect("The players of the closed world", ((List<?>) Insides.invoke(Insides.handle(arena), "players")).size(), 0);
                getLogger().info("The arena is closed");
            });
        }, 2);
    }

    /** An official object that a plugin holds shows what the plugin does through the API, and the later one of two changes counts. */
    private void follow(Player player) {
        Location home = player.getLocation();
        Location far = Bukkit.getWorld("doubt").getSpawnLocation().add(3, 0, 0);
        LivingEntity cow = (LivingEntity) home.getWorld().spawnEntity(home, EntityType.COW);
        cow.setAI(false);
        Object official = Insides.handle(player);
        for (LivingEntity entity : List.of(player, cow)) {
            expect("The place before", Insides.place(entity).get(0), home.getX());
            Object handle = Insides.handle(entity);
            entity.teleport(home.clone().add(2, 0, 0));
            expect("The place", Insides.x(handle), home.getX() + 2);
            entity.teleport(far);
            expect("The place in another world", Insides.x(Insides.handle(entity)), far.getX());
            expect("The other world", Insides.level(entity), far.getWorld());
        }
        cow.teleport(home);
        cow.setGlowing(true);
        cow.setSilent(true);
        expect("The glow", Insides.invoke(Insides.handle(cow), "hasGlowingTag"), true);
        Insides.move(cow, home.getX() + 1, home.getY(), home.getZ());
        Insides.invoke(Insides.handle(cow), "setSilent", false);
        cow.setGlowing(false);
        expect("What was moved officially", cow.getLocation().getX(), home.getX() + 1);
        expect("What is silent", cow.isSilent(), false);
        Insides.move(cow, home.getX() + 1, home.getY(), home.getZ());
        cow.teleport(home.clone().add(5, 0, 0));
        player.teleport(home);
        expect("The official player", Insides.handle(player) == official, true);
        Bukkit.getScheduler().runTaskLater(this, () -> {
            expect("The later one of two places", cow.getLocation().getX(), home.getX() + 5);
            cow.remove();
            getLogger().info("The official ones follow");
        }, 2);
    }

    /** The first item has a value that the code of Minecraft refuses. Plugins see it without the value, which outlasts what they change. */
    private void odd(Player player) {
        expect("The odd item", Insides.carried(player, 0), new ItemStack(Material.STONE, 3));
        expect("The item beside it", Insides.carried(player, 1), new ItemStack(Material.DIRT, 7));
        Insides.resize(player, 0, 5);
        Insides.mark(player, 0, "odd");
        player.updateCommands();
        Bukkit.getScheduler().runTaskLater(this, () -> {
            ItemStack item = player.getInventory().getItem(0);
            expect("The size after a change", item.getAmount(), 5);
            Insides.invoke(Insides.inside(item), "setCount", 6);
            expect("The size after a change of the stack itself", player.getInventory().getItem(0).getAmount(), 6);
            getLogger().info("The odd item is seen");
        }, 2);
    }

    /** A goal of a plugin that does nothing. */
    private static final class Loiter implements Goal<Cow> {
        private static final GoalKey<Cow> KEY = GoalKey.of(Cow.class, new NamespacedKey("sceptic", "loiter"));

        @Override
        public boolean shouldActivate() {
            return true;
        }

        @Override
        public GoalKey<Cow> getKey() {
            return KEY;
        }

        @Override
        public EnumSet<GoalType> getTypes() {
            return EnumSet.of(GoalType.LOOK);
        }
    }

    /** Everybody leaves a world, which is then closed. Their official objects were made there and must not keep it in memory. */
    private void emigrate(Player player) {
        World former = new WorldCreator("former").type(WorldType.FLAT).generateStructures(false).createWorld();
        Location home = player.getLocation();
        Location there = former.getSpawnLocation();
        player.teleport(there);
        List<Entity> all = new ArrayList<>(List.of(player, former.dropItem(there, new ItemStack(Material.STONE))));
        BEINGS.forEach(kind -> all.add(former.spawnEntity(there, kind)));
        all.forEach(entity -> expect("The former world", Insides.level(entity), former));
        Entity made = former.createEntity(there, Cow.class);
        Cow busy = former.spawn(there, Cow.class);
        all.add(busy);
        int goals = Bukkit.getMobGoals().getAllGoals(busy).size();
        Insides.occupy(busy);
        Bukkit.getMobGoals().addGoal(busy, 1, new Loiter());
        Bukkit.getMobGoals().removeGoal(busy, VanillaGoal.PANIC);
        Object kept = Insides.handle(player);
        expect("Where the player works", Insides.workplace(kept), former);
        Bukkit.getScheduler().runTaskLater(this, () -> {
            expect("The goals before", Bukkit.getMobGoals().getAllGoals(busy).size(), goals + 2 - 1);
            expect("Whether it loiters before", Bukkit.getMobGoals().hasGoal(busy, Loiter.KEY), true);
            expect("Whether it panics before", Bukkit.getMobGoals().hasGoal(busy, VanillaGoal.PANIC), false);
            Object old = Insides.handle(busy);
            all.forEach(entity -> entity.teleport(home));
            Insides.invoke(old, "setSilent", true); // nobody is behind that one any more
            expect("Why the former one has gone", String.valueOf(Insides.invoke(old, "getRemovalReason")), "CHANGED_DIMENSION");
            expect("The goals in another world", Bukkit.getMobGoals().getAllGoals(busy).size(), goals);
            expect("Whether it loiters there", Bukkit.getMobGoals().hasGoal(busy, Loiter.KEY), false);
            expect("Whether it panics there", Bukkit.getMobGoals().hasGoal(busy, VanillaGoal.PANIC), true);
            Bukkit.getScheduler().runTaskLater(this, () -> expect("What was done to the former one", busy.isSilent(), false), 2);
            expect("Whether the former world is closed", Bukkit.unloadWorld(former, false), true);
            expect("Whether it is closed once more", Bukkit.unloadWorld(former, false), false);
            expect("The world of a cow that never came into it", made.getWorld(), former);
            expect("The world of a player whom a plugin has kept", Insides.world(kept), home.getWorld());
            expect("Where that one works", Insides.workplace(kept), home.getWorld());
            getLogger().info("Everybody has emigrated");
        }, 2);
    }

    /** Somebody who leaves with a window open that has been looked at officially must not stay in memory. */
    private void window(Player player) {
        player.openInventory(Bukkit.createInventory(null, 27));
        Bukkit.getScheduler().runTaskLater(this, () ->
                getLogger().info("The window is " + Insides.invoke(player.getOpenInventory(), "getHandle").getClass().getSimpleName()), 2);
    }

    /** What a command changes is there at once, also in the official form that has been read before. */
    private void byCommand(Player player) {
        player.getInventory().clear();
        expect("The item before", Insides.carried(player, 0), ItemStack.empty());
        Bukkit.dispatchCommand(Bukkit.getConsoleSender(), "minecraft:item replace entity " + player.getName() + " hotbar.0 with minecraft:stick 5");
        expect("The item", player.getInventory().getItem(0), new ItemStack(Material.STICK, 5));
        expect("The official item", Insides.carried(player, 0), new ItemStack(Material.STICK, 5));
        List<Player> others = List.copyOf(Bukkit.getOnlinePlayers());
        others.forEach(other -> Insides.carried(other, 40));
        Insides.resize(player, 0, 3);
        expect("The item after an official change", player.getInventory().getItem(0), new ItemStack(Material.STICK, 3));
        getLogger().info("The command is seen");
    }

    /** What many plugins do with a player at once. All of it has to end with him. */
    private void greet(Player player) {
        Insides.carried(player, 0);
        Insides.level(player);
        Insides.invoke(Insides.handle(player.getWorld()), "players");
        player.setMetadata("sceptic", new FixedMetadataValue(this, 1));
        player.addAttachment(this, "sceptic.guest", true);
        BossBar bar = Bukkit.createBossBar("Welcome", BarColor.RED, BarStyle.SOLID);
        bar.addPlayer(player);
        player.showBossBar(net.kyori.adventure.bossbar.BossBar.bossBar(Component.text("Hello"), 1,
                net.kyori.adventure.bossbar.BossBar.Color.BLUE, net.kyori.adventure.bossbar.BossBar.Overlay.PROGRESS));
        Scoreboard board = Bukkit.getScoreboardManager().getNewScoreboard();
        board.registerNewObjective("guest", Criteria.DUMMY, Component.text("Guest")).getScore(player.getName()).setScore(1);
        player.setScoreboard(board);
        Bukkit.getOnlinePlayers().forEach(other -> other.hidePlayer(this, player));
        player.getScheduler().runAtFixedRate(this, task -> { }, null, 1, 20);
        player.setLastDamageCause(new EntityDamageEvent(player, EntityDamageEvent.DamageCause.CUSTOM, DamageSource.builder(DamageType.GENERIC).build(), 1.0));
        player.openInventory(Bukkit.createInventory(player, 27));
        Insides.invoke(player.getOpenInventory(), "getHandle");
    }

    /** Lets beings come and go, a thousand in each tick. */
    private void herd(int all) {
        int[] left = {all};
        Bukkit.getScheduler().runTaskTimer(this, task -> {
            Location at = new Location(Bukkit.getWorlds().getFirst(), 0.5, LOW + 5, 0.5);
            for (int i = 0; i < 1000 && left[0] > 0; i++, left[0]--) {
                Entity entity = at.getWorld().spawnEntity(at, i % 2 == 0 ? EntityType.COW : EntityType.ARMOR_STAND);
                entity.getPersistentDataContainer().has(key("data"));
                if (left[0] % 100 == 0) {
                    remember(entity);
                }
                entity.remove();
            }
            if (left[0] == 0) {
                task.cancel();
                getLogger().info("The herd has gone");
            }
        }, 1, 1);
    }

    private void remember(Object gone) {
        String kind = gone instanceof Player ? "players" : gone instanceof World ? "worlds" : "entities";
        former.computeIfAbsent(kind, ignored -> new ArrayList<>()).add(new WeakReference<>(gone));
    }

    /** Says how many of those who have gone are still in memory, as soon as it is nobody, or in the end. */
    private void weigh() {
        known.clear();
        lately.clear();
        // What has hurt the living last names whoever did it.
        Bukkit.getWorlds().forEach(world -> world.getEntities().forEach(entity -> entity.setLastDamageCause(null)));
        int[] tries = {20};
        Bukkit.getScheduler().runTaskTimer(this, task -> {
            System.gc();
            Map<String, Long> kept = new TreeMap<>();
            former.forEach((kind, all) -> kept.put(kind, all.stream().map(WeakReference::get)
                    .filter(one -> one != null && !Bukkit.getWorlds().contains(one)).count()));
            if (--tries[0] > 0 && kept.values().stream().anyMatch(count -> count > 0)) {
                return;
            }
            task.cancel();
            kept.forEach((kind, count) -> getLogger().info("Of " + former.get(kind).size() + " " + kind + " that have gone, " + count + " are left"));
            Runtime memory = Runtime.getRuntime();
            getLogger().info("The plugin host needs " + (memory.totalMemory() - memory.freeMemory() >> 20) + " MB, "
                    + Truth.invoke(Truth.live("entities"), "count") + " entities are known");
        }, 5, 5);
    }

    private void report() {
        faults.forEach((what, how) -> getLogger().severe(what + " fails: " + how));
        lies.forEach((what, how) -> getLogger().severe(what + ": " + how));
        getLogger().info("The sceptic did " + done + " things, compared " + answers + " answers and found " + lies.size() + " lies and " + faults.size() + " faults");
        if (readsInPlace()) {
            getLogger().info("The sceptic reads blocks where they are");
        }
    }

    /** Without that all answers are right as well, only later. */
    private static boolean readsInPlace() {
        Object worlds = Truth.invoke(Truth.live("region"), "worlds");
        return worlds != null && Bukkit.getWorlds().stream().anyMatch(world -> Arrays.stream(world.getLoadedChunks()).anyMatch(
                chunk -> (int) Truth.invoke(Truth.invoke(worlds, "section", Truth.invoke(world, "id"), chunk.getX(),
                        world.getMinHeight() >> 4, chunk.getZ()), "state", 0) >= 0));
    }

    // ---- what is compared ----

    /** Nobody else changes anything between the two questions, because the core waits for the server thread. */
    private void compare(String what, Supplier<?> remembered, Supplier<?> asked) {
        Object ours = remembered.get();
        Object truth = asked.get();
        answers.incrementAndGet();
        if (Truth.isRefusal(truth)) {
            return;
        }
        String said = Truth.words(ours);
        String is = Truth.words(truth);
        if (!said.equals(is)) {
            lies.putIfAbsent(what, said + " instead of " + is + " after " + lately);
        }
    }

    private void compareAll(List<Runnable> all) {
        Collections.shuffle(all, random);
        all.forEach(Runnable::run);
    }

    private static int[] ids(Collection<? extends Entity> entities) {
        return entities.stream().mapToInt(Entity::getEntityId).toArray();
    }

    private static Object number(Entity of, Object what) {
        return Truth.invoke(of, "number", what);
    }

    private static Object trueNumber(Entity of, Object what) {
        Object answer = Truth.ask("entityGetNumber", of.getEntityId(), ((Enum<?>) what).ordinal());
        return Truth.isRefusal(answer) && Truth.words(answer).contains("ARGUMENT") ? 0.0 : answer;
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private static Object trueInteger(Entity of, String what) {
        return trueNumber(of, Enum.valueOf((Class) Truth.type("gen.Num"), what)) instanceof Number number ? number.intValue() : Truth.GONE;
    }

    private static Object trueItems(Player player) {
        return Truth.ask("playerInvAll", player.getEntityId()) instanceof List<?> items
                ? items.stream().map(item -> (ItemStack) Truth.invoke(Truth.type("value.item.Stacks"), "fromWire", item)).toList() : Truth.GONE;
    }

    private static Object trueItem(Player player, int slot) {
        return trueItems(player) instanceof List<?> items ? items.get(slot) : Truth.GONE;
    }

    private static ItemStack usual(ItemStack item) {
        return item == null ? ItemStack.empty() : item;
    }

    private static Object trueData(Entity of) {
        Object bytes = Truth.ask("entityPdc", of.getEntityId());
        return Truth.isRefusal(bytes) ? bytes : Truth.invoke(Truth.type("value.nbt.NbtReader"), "network", bytes);
    }

    private void compareEntity(Entity entity, List<Runnable> all) {
        String kind = entity instanceof Player ? "player" : "entity";
        for (Object what : numbers) {
            all.add(() -> compare(kind + " number " + what, () -> number(entity, what), () -> trueNumber(entity, what)));
        }
        all.add(() -> compare(kind + " info", () -> Truth.invoke(entity, "info"), () -> Truth.ask("entityInfo", entity.getEntityId())));
        all.add(() -> compare(kind + " place", () -> Truth.invoke(entity, "place"), () -> {
            Object info = Truth.ask("entityInfo", entity.getEntityId());
            return Truth.isRefusal(info) ? info : Truth.invoke(info, "at");
        }));
        all.add(() -> compare(kind + " data", () -> Truth.invoke(entity.getPersistentDataContainer(), "toNbt"), () -> trueData(entity)));
        all.add(() -> compare(kind + " world", () -> entity.getWorld() == null ? "none" : entity.getWorld().getName(), () -> {
            Object info = Truth.ask("entityInfo", entity.getEntityId());
            return Truth.isRefusal(info) ? info : ((World) Truth.invoke(Truth.live("worlds"), "byId",
                    Truth.invoke(Truth.invoke(info, "at"), "w"))).getName();
        }));
        all.add(() -> compare(kind + " object", () -> identity(entity), () -> {
            Object info = Truth.ask("entityInfo", entity.getEntityId());
            return Truth.isRefusal(info) ? info : identity(Truth.invoke(Truth.live("entities"), "known", entity.getEntityId()));
        }));
        all.add(() -> compare(kind + " end", entity::isDead, () -> {
            Object info = Truth.ask("entityInfo", entity.getEntityId());
            return Truth.isRefusal(info) || ((int) Truth.invoke(info, "flags") & DEAD) != 0;
        }));
        if (entity instanceof LivingEntity) {
            for (Attribute attribute : List.of(Attribute.MAX_HEALTH, Attribute.MOVEMENT_SPEED)) {
                Object number = Truth.invoke(attributes(), "of", attribute);
                all.add(() -> compare(kind + " attribute", () -> Truth.invoke(entity, "attribute", number),
                        () -> Truth.ask("entityAttribute", entity.getEntityId(), number)));
            }
        }
        if (entity instanceof Player player && player.isOnline()) {
            comparePlayer(player, all);
        }
    }

    private static String identity(Object entity) {
        return entity + "@" + System.identityHashCode(entity) + (entity == null || !(boolean) Truth.invoke(entity, "isGone") ? "" : " which is gone");
    }

    private static Object attributes() {
        return registry("ATTRIBUTES");
    }

    private static Object registry(String name) {
        try {
            return Truth.type("live.Registries").getField(name).get(null);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    private void comparePlayer(Player player, List<Runnable> all) {
        PlayerInventory inventory = player.getInventory();
        all.add(() -> compare("player items", () -> Arrays.stream(inventory.getContents()).map(ScepticPlugin::usual).toList(), () -> trueItems(player)));
        int slot = random.nextInt(WIDTH);
        all.add(() -> compare("player item", () -> usual(inventory.getItem(slot)), () -> trueItem(player, slot)));
        all.add(() -> compare("player hand", inventory::getItemInMainHand, () ->
                trueInteger(player, "HELDSLOT") instanceof Integer held ? trueItem(player, held) : Truth.GONE));
        all.add(() -> compare("player ping", player::getPing, () -> trueInteger(player, "PING")));
        // who quits is listed for a while longer than connected
        Supplier<?> isListed = () -> Bukkit.getOnlinePlayers().stream().anyMatch(other -> other == player);
        all.add(() -> compare("player by uuid", () -> Bukkit.getPlayer(player.getUniqueId()) == player, isListed));
        all.add(() -> compare("player by name", () -> Bukkit.getPlayerExact(player.getName()) == player, isListed));
        if (Bukkit.isPrimaryThread()) {
            all.add(() -> compare("official item", () -> Insides.carried(player, slot), () -> trueItem(player, slot)));
            all.add(() -> compare("official level", () -> Insides.level(player), player::getWorld));
            all.add(() -> compare("official mode", () -> Insides.mode(player), () -> player.getGameMode().name()));
        }
    }

    private void compareWorld(World world, List<Runnable> all) {
        int id = (int) Truth.invoke(world, "id");
        all.add(() -> compare("world players", () -> ids(world.getPlayers()), () -> Truth.ask("worldPlayers", id)));
        all.add(() -> compare("world number of players", world::getPlayerCount, () -> ((int[]) Truth.ask("worldPlayers", id)).length));
        all.add(() -> compare("world entities", () -> ids(world.getEntities()), () -> Truth.invoke(Truth.ask("worldEntities", id, null), "all")));
        for (int i = 0; i < 4; i++) {
            int x = random.nextInt(24) - 12;
            int z = random.nextInt(24) - 12;
            all.add(() -> compare("world chunk", () -> world.isChunkLoaded(x, z), () -> Truth.ask("worldLoaded", id, x, z)));
        }
    }

    private void compareBlock(Block block, List<Runnable> all) {
        int id = (int) Truth.invoke(block.getWorld(), "id");
        all.add(() -> compare("block", () -> Truth.invoke(block.getWorld(), "stateAt", block.getX(), block.getY(), block.getZ()),
                () -> Truth.ask("blockGet", id, block.getX(), block.getY(), block.getZ())));
        Supplier<Object> view = () -> Truth.ask("blockView", id, block.getX(), block.getY(), block.getZ());
        all.add(() -> compare("light", () -> block.getLightFromSky() << 4 | block.getLightFromBlocks(), () -> part(view.get(), "light")));
        all.add(() -> compare("biome", () -> Truth.invoke(registry("BIOMES"), "of", block.getBiome()), () -> part(view.get(), "biome")));
        compareSection("blocks", "states", "blockSection", id, block, all);
        compareSection("biomes", "biomes", "blockBiomes", id, block, all);
        compareSection("light", "light", "blockLight", id, block, all);
        if (Bukkit.isPrimaryThread()) {
            all.add(() -> compare("official block", () -> Insides.block(block), block::getBlockData));
        }
    }

    private static Object part(Object answer, String name) {
        return Truth.isRefusal(answer) ? answer : Truth.invoke(answer, name);
    }

    /** What the server says about a whole section, which it may see for itself, and the bytes of the core. */
    private void compareSection(String what, String way, String op, int world, Block block, List<Runnable> all) {
        Class<?> sections = Truth.type("live.world.Sections");
        int x = block.getX() >> 4;
        int y = block.getY() >> 4;
        int z = block.getZ() >> 4;
        all.add(() -> compare(what + " of a section", () -> hash(Truth.invoke(sections, way, world, x, y, z)), () -> {
            Object bytes = Truth.ask(op, world, x, y, z);
            return Truth.isRefusal(bytes) ? bytes : hash(way.equals("light") ? bytes : Truth.invoke(sections, "chars", bytes));
        }));
    }

    private static String hash(Object values) {
        return values instanceof char[] chars ? chars.length + ":" + Arrays.hashCode(chars) : ((byte[]) values).length + ":" + Arrays.hashCode((byte[]) values);
    }

    private void compareOnline(List<Runnable> all) {
        all.add(() -> compare("players online", () -> true, () -> {
            List<Object> online = ((List<?>) Truth.ask("serverOnline")).stream().map(info -> Truth.invoke(Truth.invoke(info, "base"), "id")).toList();
            return Bukkit.getOnlinePlayers().stream().allMatch(player -> online.contains(player.getEntityId()));
        }));
    }

    // ---- what is done ----

    private <T> T one(List<T> of) {
        return of.isEmpty() ? null : of.get(random.nextInt(of.size()));
    }

    private Player player() {
        return one(new ArrayList<>(Bukkit.getOnlinePlayers()));
    }

    private Entity being() {
        known.removeIf(entity -> !entity.isValid() && random.nextInt(4) == 0);
        return one(known);
    }

    private World world() {
        return one(Bukkit.getWorlds().stream().filter(world -> world.getEnvironment() == World.Environment.NORMAL && !world.equals(closing)).toList());
    }

    private Location somewhere() {
        return new Location(world(), random.nextInt(48) - 24 + 0.5, LOW + 4 + random.nextInt(3), random.nextInt(48) - 24 + 0.5, random.nextInt(360), 0);
    }

    private Block block() {
        return world().getBlockAt(random.nextInt(48) - 24, LOW + 3 + random.nextInt(8), random.nextInt(48) - 24);
    }

    private ItemStack thing() {
        ItemStack item = new ItemStack(one(THINGS));
        item.setAmount(1 + random.nextInt(item.getMaxStackSize()));
        if (random.nextInt(3) == 0) {
            item.editMeta(this::change);
        }
        return item;
    }

    private void change(ItemMeta meta) {
        switch (random.nextInt(4)) {
            case 0 -> meta.setCustomModelData(random.nextInt(100));
            case 1 -> meta.addEnchant(Enchantment.UNBREAKING, 1 + random.nextInt(3), true);
            case 2 -> meta.getPersistentDataContainer().set(key("item"), PersistentDataType.INTEGER, random.nextInt(100));
            default -> {
                if (meta instanceof Damageable damaged) {
                    damaged.setDamage(random.nextInt(50));
                }
            }
        }
    }

    private NamespacedKey key(String name) {
        return new NamespacedKey(this, name);
    }

    private void withPlayer(String name, Consumer<Player> deed) {
        deeds.put(name, () -> {
            Player player = player();
            if (player != null) {
                deed.accept(player);
            }
        });
    }

    private void withAny(String name, Consumer<Entity> deed) {
        deeds.put(name, () -> {
            Entity entity = random.nextInt(3) == 0 ? player() : being();
            if (entity != null) {
                deed.accept(entity);
            }
        });
    }

    private void withLiving(String name, Consumer<LivingEntity> deed) {
        withAny(name, entity -> {
            if (entity instanceof LivingEntity living && !living.isDead()) {
                deed.accept(living);
            }
        });
    }

    private int slot() {
        return random.nextInt(WIDTH);
    }

    private void fill() {
        withPlayer("set an item", player -> player.getInventory().setItem(slot(), thing()));
        withPlayer("set all items", player -> {
            ItemStack[] items = player.getInventory().getContents();
            items[slot()] = thing();
            player.getInventory().setContents(items);
        });
        withPlayer("add an item", player -> player.getInventory().addItem(thing()));
        withPlayer("clear items", player -> player.getInventory().clear());
        withPlayer("resize in place", player -> {
            ItemStack item = player.getInventory().getItem(slot());
            if (item != null) {
                item.setAmount(random.nextInt(item.getMaxStackSize() + 1));
            }
        });
        withPlayer("edit in place", player -> {
            ItemStack item = player.getInventory().getItem(slot());
            if (item != null) {
                item.editMeta(this::change);
            }
        });
        withPlayer("officially resize", player -> Insides.resize(player, slot(), 1 + random.nextInt(3)));
        withPlayer("officially set", player -> Insides.put(player, slot(), thing()));
        withPlayer("officially mark", player -> Insides.mark(player, slot(), "w" + random.nextInt(9)));
        withPlayer("hold", player -> player.getInventory().setHeldItemSlot(random.nextInt(9)));
        withPlayer("give by command", player -> Bukkit.dispatchCommand(Bukkit.getConsoleSender(), "minecraft:give " + player.getName() + " minecraft:cobblestone 3"));
        withPlayer("replace by command", player -> Bukkit.dispatchCommand(Bukkit.getConsoleSender(),
                "minecraft:item replace entity " + player.getName() + " hotbar." + random.nextInt(9) + " with minecraft:stick " + (1 + random.nextInt(9))));
        withPlayer("clear by command", player -> Bukkit.dispatchCommand(Bukkit.getConsoleSender(), "minecraft:clear " + player.getName()));
        withPlayer("damage items", player -> player.damageItemStack(org.bukkit.inventory.EquipmentSlot.HAND, 1));
        withPlayer("open a chest", player -> {
            Inventory chest = Bukkit.createInventory(null, 27);
            chest.setItem(0, thing());
            player.openInventory(chest);
        });
        withPlayer("open a chest of the land", player -> {
            Block block = block();
            block.setType(Material.CHEST);
            Inventory chest = ((Container) block.getState()).getInventory();
            chest.setItem(random.nextInt(9), thing());
            player.openInventory(chest);
        });
        withPlayer("take the cursor", player -> player.setItemOnCursor(thing()));
        withPlayer("close the window", Player::closeInventory);
        withPlayer("change the mode", player -> player.setGameMode(one(List.of(GameMode.SURVIVAL, GameMode.CREATIVE, GameMode.ADVENTURE))));
        withPlayer("set the level", player -> player.setLevel(random.nextInt(50)));
        withPlayer("give experience", player -> player.giveExp(random.nextInt(50)));
        withPlayer("set the food", player -> player.setFoodLevel(random.nextInt(20)));
        withPlayer("respawn", player -> {
            if (!player.isDead()) {
                player.setHealth(0);
            }
            if (player.isConnected()) {
                player.spigot().respawn();
            }
        });
        withPlayer("drop", player -> player.dropItem(true));
        withPlayer("fly", player -> {
            player.setAllowFlight(true);
            player.setFlying(random.nextBoolean());
        });
        withPlayer("kick", player -> {
            if (random.nextInt(8) == 0) {
                player.kickPlayer("away");
            }
        });

        withAny("teleport", entity -> entity.teleport(somewhere()));
        withAny("teleport with a horse", entity -> {
            if (entity.getVehicle() != null) {
                entity.getVehicle().teleport(somewhere(), io.papermc.paper.entity.TeleportFlag.EntityState.RETAIN_PASSENGERS);
            }
        });
        withAny("teleport later", entity -> entity.teleportAsync(somewhere()));
        withAny("teleport by command", entity -> Bukkit.dispatchCommand(Bukkit.getConsoleSender(), "minecraft:execute in "
                + world().getKey() + " run tp " + entity.getUniqueId() + " " + random.nextInt(20) + " " + (LOW + 5) + " " + random.nextInt(20)));
        withAny("push", entity -> entity.setVelocity(new Vector(random.nextDouble() - 0.5, 0.3, random.nextDouble() - 0.5)));
        withAny("name", entity -> entity.setCustomName(random.nextBoolean() ? null : "n" + random.nextInt(100)));
        withAny("glow", entity -> entity.setGlowing(random.nextBoolean()));
        withAny("burn", entity -> entity.setFireTicks(random.nextInt(100)));
        withAny("fall", entity -> entity.setFallDistance(random.nextInt(3)));
        withAny("turn", entity -> entity.setRotation(random.nextInt(360), random.nextInt(90)));
        withAny("ride", entity -> {
            Entity other = being();
            if (other != null && !other.equals(entity) && other.isValid() && entity.isValid() && other.getWorld().equals(entity.getWorld())) {
                other.addPassenger(entity);
            }
        });
        withAny("get off", Entity::leaveVehicle);
        withAny("throw off", Entity::eject);
        withAny("write data", entity -> entity.getPersistentDataContainer().set(key("data"), PersistentDataType.INTEGER, random.nextInt(100)));
        withAny("tag", entity -> entity.addScoreboardTag("t" + random.nextInt(9)));
        withAny("officially move", entity -> {
            Location to = entity.getLocation();
            if (!(entity instanceof Player)) {
                Insides.move(entity, to.getX() + 0.5, to.getY(), to.getZ());
            }
        });
        withLiving("hurt", living -> living.damage(random.nextInt(4)));
        withLiving("hurt by command", living -> Bukkit.dispatchCommand(Bukkit.getConsoleSender(), "minecraft:damage " + living.getUniqueId() + " 2"));
        withLiving("heal", living -> living.setHealth(Math.max(1, living.getAttribute(Attribute.MAX_HEALTH).getValue() / 2)));
        withLiving("kill", living -> {
            if (random.nextInt(3) == 0) {
                living.setHealth(0);
            }
        });
        withLiving("grow", living -> living.getAttribute(Attribute.MAX_HEALTH).setBaseValue(10 + random.nextInt(30)));
        withLiving("modify", living -> {
            var instance = living.getAttribute(Attribute.MOVEMENT_SPEED);
            if (instance != null) {
                instance.removeModifier(key("speed"));
                if (random.nextBoolean()) {
                    instance.addTransientModifier(new AttributeModifier(key("speed"), 0.1, AttributeModifier.Operation.ADD_NUMBER, EquipmentSlotGroup.ANY));
                }
            }
        });
        withLiving("give an effect", living -> living.addPotionEffect(new PotionEffect(one(List.of(PotionEffectType.SPEED, PotionEffectType.HEALTH_BOOST,
                PotionEffectType.INVISIBILITY, PotionEffectType.ABSORPTION)), 100, 1)));
        withLiving("take the effects", living -> living.getActivePotionEffects().forEach(effect -> living.removePotionEffect(effect.getType())));
        withLiving("dress", living -> {
            if (living.getEquipment() != null) {
                living.getEquipment().setChestplate(random.nextBoolean() ? new ItemStack(Material.IRON_CHESTPLATE) : null);
                living.getEquipment().getItemInMainHand().setAmount(1);
            }
        });
        deeds.put("spawn", () -> {
            Location at = somewhere();
            if (known.size() < 60) {
                known.add(at.getWorld().spawnEntity(at, one(BEINGS)));
            }
        });
        deeds.put("remove", () -> {
            Entity entity = being();
            if (entity != null && random.nextInt(3) == 0) {
                entity.remove();
            }
        });
        deeds.put("drop at a place", () -> known.add(world().dropItem(somewhere(), thing())));

        deeds.put("set a block", () -> block().setType(one(GROUND)));
        deeds.put("set blocks quietly", () -> {
            Block block = block();
            for (int i = 0; i < 6; i++) {
                block.getRelative(i % 3, i / 3, 0).setType(one(GROUND), false);
            }
        });
        deeds.put("break a block", () -> block().breakNaturally());
        deeds.put("light a place", () -> block().setType(one(List.of(Material.GLOWSTONE, Material.TORCH, Material.AIR)), random.nextBoolean()));
        deeds.put("change a biome", () -> block().setBiome(one(List.of(Biome.PLAINS, Biome.DESERT, Biome.SWAMP, Biome.JUNGLE, Biome.BEACH, Biome.RIVER))));
        deeds.put("officially set a block", () -> Insides.setBlock(block(), one(GROUND).createBlockData()));
        deeds.put("fill by command", () -> {
            Block block = block();
            Bukkit.dispatchCommand(Bukkit.getConsoleSender(), "minecraft:execute in " + block.getWorld().getKey() + " run fill " + block.getX() + " " + block.getY()
                    + " " + block.getZ() + " " + (block.getX() + 3) + " " + block.getY() + " " + (block.getZ() + 3) + " minecraft:" + one(List.of("glass", "air", "sand")));
        });
        deeds.put("explode", () -> {
            Location at = somewhere();
            at.getWorld().createExplosion(at, 1.5f, false, true);
        });
        deeds.put("load a chunk", () -> world().loadChunk(random.nextInt(24) - 12, random.nextInt(24) - 12, true));
        deeds.put("unload a chunk", () -> world().unloadChunk(random.nextInt(24) - 12, random.nextInt(24) - 12));
        deeds.put("change a far chunk", () -> {
            Block block = world().getBlockAt((random.nextInt(8) + 3) * 16, LOW + 4, (random.nextInt(8) + 3) * 16);
            block.setType(one(GROUND), false);
            block.getWorld().unloadChunk(block.getChunk());
        });
        deeds.put("open and close a world", () -> {
            World passing = Bukkit.getWorld("passing");
            if (closing != null) {
                return;
            }
            if (passing == null) {
                if (random.nextInt(20) == 0) {
                    new WorldCreator("passing").type(WorldType.FLAT).generateStructures(false).createWorld();
                }
                return;
            }
            if (random.nextInt(10) == 0) {
                passing.getPlayers().forEach(player -> player.teleport(Bukkit.getWorlds().getFirst().getSpawnLocation()));
                closing = passing;
                try {
                    Bukkit.unloadWorld(passing, random.nextBoolean());
                } finally {
                    closing = null;
                }
            }
        });
    }

    private void act() {
        List<String> names = only.isEmpty() ? List.copyOf(deeds.keySet()) : List.of(only.replace('_', ' '));
        String name = one(names);
        note(name);
        done++;
        attempt(name, deeds.get(name));
    }

    private void note(String what) {
        lately.add("#".repeat(depth) + what);
        if (lately.size() > 8) {
            lately.remove();
        }
    }

    private void attempt(String name, Runnable deed) {
        try {
            deed.run();
        } catch (RuntimeException | StackOverflowError e) {
            if (e instanceof IllegalArgumentException) {
                return; // it has refused
            }
            StackTraceElement[] trace = e.getStackTrace();
            String where = Arrays.stream(trace).limit(6).map(Object::toString).toList().toString();
            synchronized (faults) {
                faults.putIfAbsent(name, e + " at " + where);
            }
        }
    }

    private void round() {
        List<Entity> those = new ArrayList<>();
        those.add(player());
        those.add(being());
        those.removeIf(Objects::isNull);
        if (random.nextInt(3) == 0) { // who looks at everybody may get answers about others along with them
            those.addAll(Bukkit.getOnlinePlayers());
        }
        World world = world();
        List<Block> blocks = List.of(block(), block(), block());
        attempt("look before", () -> look(those, world, blocks));
        act();
        if (random.nextInt(3) == 0) {
            act();
        }
        attempt("look after", () -> look(those, world, blocks));
    }

    private void look(List<Entity> entities, World world, List<Block> blocks) {
        List<Runnable> all = new ArrayList<>();
        entities.forEach(entity -> compareEntity(entity, all));
        if (Bukkit.getWorlds().contains(world) && !world.equals(closing)) {
            compareWorld(world, all);
        }
        blocks.stream().filter(block -> Bukkit.getWorlds().contains(block.getWorld()) && !block.getWorld().equals(closing)).forEach(block -> compareBlock(block, all));
        if (depth == 0) { // in events somebody may be on the way
            compareOnline(all);
        }
        compareAll(all);
    }

    // ---- in the middle of events ----

    private void hear(Event event) {
        switch (event) {
            case PlayerJoinEvent join when welcome -> greet(join.getPlayer());
            case PlayerQuitEvent quit -> remember(quit.getPlayer());
            case WorldUnloadEvent unload -> remember(unload.getWorld());
            case EntityRemoveEvent removal when !(removal.getEntity() instanceof Player) && odds > 0 -> remember(removal.getEntity());
            default -> { }
        }
        if (event instanceof ChunkUnloadEvent unloading && odds > 0 && random.nextInt(3) == 0) {
            unloading.setSaveChunk(false);
        }
        if (odds <= 0 || depth >= 2 || random.nextInt(event.getEventName().contains("Physics") || event.getEventName().contains("Move") ? 20 : 2) != 0) {
            return;
        }
        depth++;
        try {
            List<Entity> those = new ArrayList<>();
            for (String getter : List.of("getPlayer", "getEntity", "getMount", "getWhoClicked")) {
                try {
                    if (event.getClass().getMethod(getter).invoke(event) instanceof Entity entity) {
                        those.add(entity);
                    }
                } catch (ReflectiveOperationException other) {
                    // this event is about something else
                }
            }
            World world = world();
            List<Block> blocks = List.of(block());
            note(event.getEventName());
            attempt("look into " + event.getEventName(), () -> look(those, world, blocks));
            if (random.nextInt(odds) == 0) {
                act();
                attempt("look into " + event.getEventName(), () -> look(those, world, blocks));
            }
        } finally {
            depth--;
        }
    }

    // ---- on another thread ----

    /** The server goes on beside other threads, so what they know may be a moment old. What a thread has just changed itself it has to see at once. */
    private void beside(int rounds) {
        List<Entity> all = new ArrayList<>(known);
        Bukkit.getScheduler().runTaskAsynchronously(this, () -> {
            Random own = new Random(2);
            for (int i = 0; i < rounds; i++) {
                List<Entity> those = new ArrayList<>(Bukkit.getOnlinePlayers());
                those.addAll(all);
                Entity entity = those.get(own.nextInt(those.size()));
                entity.getFireTicks();
                attempt("beside", () -> deedBeside(own, entity));
            }
            Bukkit.getScheduler().runTask(this, this::report);
        });
    }

    private void seen(String what, Object now, Object wanted, Entity entity) {
        answers.incrementAndGet();
        if (!wanted.equals(now) && entity.isValid()) {
            synchronized (lies) {
                lies.putIfAbsent("beside: " + what, now + " instead of " + wanted);
            }
        }
    }

    private void deedBeside(Random own, Entity entity) {
        int number = own.nextInt(100);
        boolean on = own.nextBoolean();
        switch (own.nextInt(10)) {
            case 8 -> { // nobody here can change that
                World world = Bukkit.getWorlds().getFirst();
                seen("bedrock", world.getType(own.nextInt(48) - 24, LOW, own.nextInt(48) - 24), Material.BEDROCK, entity);
            }
            case 9 -> {
                World world = Bukkit.getWorlds().getFirst();
                seen("copied bedrock", world.getChunkAt(own.nextInt(3) - 1, own.nextInt(3) - 1).getChunkSnapshot().getBlockType(own.nextInt(16), LOW, own.nextInt(16)),
                        Material.BEDROCK, entity);
            }
            case 0 -> {
                entity.setGlowing(on);
                seen("glow", entity.isGlowing(), on, entity);
            }
            case 1 -> {
                entity.setPortalCooldown(1000 + number);
                seen("cooldown", entity.getPortalCooldown() > 0 && entity.getPortalCooldown() <= 1000 + number, true, entity);
            }
            case 2 -> {
                entity.setCustomName("n" + number);
                seen("name", entity.getCustomName(), "n" + number, entity);
            }
            case 3 -> {
                entity.getPersistentDataContainer().set(key("beside"), PersistentDataType.INTEGER, number);
                seen("write data", entity.getPersistentDataContainer().get(key("beside"), PersistentDataType.INTEGER), number, entity);
            }
            case 4 -> {
                if (entity instanceof LivingEntity living) {
                    living.getAttribute(Attribute.MAX_HEALTH).setBaseValue(20 + number);
                    seen("grow", living.getAttribute(Attribute.MAX_HEALTH).getBaseValue(), 20.0 + number, entity);
                }
            }
            case 5 -> {
                entity.setGravity(on);
                seen("gravity", entity.hasGravity(), on, entity);
            }
            case 6 -> {
                if (entity instanceof Player player) {
                    player.setLevel(number);
                    seen("set the level", player.getLevel(), number, entity);
                    player.setAllowFlight(on);
                    seen("fly", player.getAllowFlight(), on, entity);
                    player.setWalkSpeed(number / 100f);
                    seen("walk", player.getWalkSpeed(), number / 100f, entity);
                }
            }
            default -> {
                if (entity instanceof Player player) {
                    ItemStack brick = new ItemStack(Material.BRICK, 1 + number % 60); // nobody drops one
                    player.getInventory().setItem(20, brick);
                    seen("set an item", player.getInventory().getItem(20), brick, entity);
                }
            }
        }
    }
}
