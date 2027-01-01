package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.player;
import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.same;

import com.destroystokyo.paper.entity.ai.Goal;
import com.destroystokyo.paper.entity.ai.GoalKey;
import com.destroystokyo.paper.entity.ai.GoalType;
import com.destroystokyo.paper.profile.PlayerProfile;
import gopher.gen.Events;
import gopher.gen.Pos;
import gopher.link.TestRegion;
import gopher.live.core.MemoryCore;
import gopher.live.inventory.HostInventory;
import gopher.live.world.HostWorld;
import gopher.scenario.Scenario;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import java.net.InetAddress;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Date;
import java.util.EnumSet;
import java.util.HashSet;
import java.util.List;
import java.util.Random;
import java.util.Set;
import java.util.UUID;
import java.util.function.Consumer;
import org.bukkit.BanList;
import org.bukkit.Bukkit;
import org.bukkit.Chunk;
import org.bukkit.HeightMap;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.OfflinePlayer;
import org.bukkit.attribute.Attribute;
import org.bukkit.block.Block;
import org.bukkit.block.TileState;
import org.bukkit.entity.ArmorStand;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Mob;
import org.bukkit.entity.Player;
import org.bukkit.entity.Villager;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.EntityDamageEvent;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.Merchant;
import org.bukkit.inventory.MerchantRecipe;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.plugin.RegisteredListener;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.scoreboard.Score;
import org.bukkit.scoreboard.Scoreboard;
import org.bukkit.scoreboard.Team;

/** How often the core is asked for what plugins do all the time. */
@SuppressWarnings("deprecation")
final class TripChecks {
    private TripChecks() {}

    /** Runs the action and answers the numbers of the ops that it took, which are reported as well. */
    private static List<Integer> ops(String name, Runnable action) {
        List<Integer> journal = core.record();
        action.run();
        List<Integer> ops = List.copyOf(journal);
        core.record();
        Scenario.result("trips." + name, ops.size());
        return ops;
    }

    private static void most(int trips, String name, Runnable action) {
        List<Integer> ops = ops(name, action);
        holds(ops.size() <= trips, name + " took " + ops);
    }

    public static void settingsAreFreshAfterChanges() {
        int max = Bukkit.getMaxPlayers();
        try {
            Bukkit.getServer().setMaxPlayers(53);
            same(List.of(108), ops("settings.snapshot", () -> {
                for (int i = 0; i < 20; i++) {
                    same(53, Bukkit.getMaxPlayers());
                    same(25565, Bukkit.getPort());
                    Bukkit.getViewDistance();
                    Bukkit.getOnlineMode();
                }
            }));
            Bukkit.getServer().setMaxPlayers(54);
            same(54, Bukkit.getMaxPlayers());
        } finally {
            Bukkit.getServer().setMaxPlayers(max);
        }
    }

    public static void oneChunkOfHeights() {
        HostWorld world = (HostWorld) world();
        int x = -4, z = 7;
        world.getBlockAt(x * 16 + 3, 82, z * 16 + 11).setType(Material.STONE);
        ticks(1);
        HeightMap map = HeightMap.MOTION_BLOCKING;
        same(List.of(115), ops("editor.heightMap", () -> {
            int[] heights = world.heights(x, z, map);
            same(256, heights.length);
            same(83 - world.getMinHeight(), heights[11 * 16 + 3]);
        }));
    }

    public static void scoresOfAnEntryComeTogether() {
        Scoreboard board = Bukkit.getScoreboardManager().getNewScoreboard();
        for (int i = 0; i < 20; i++) {
            var objective = board.registerNewObjective("counter" + i, "dummy", "shown");
            if (i % 2 == 0) {
                objective.getScore("Steve").setScore(i);
            }
        }
        List<Score> scores = new ArrayList<>();
        same(List.of(423), ops("board.scores", () -> {
            scores.addAll(board.getScores("Steve"));
            same(20, scores.size());
            for (int i = 0; i < scores.size(); i++) {
                Score score = scores.get(i);
                same("counter" + i, score.getObjective().getName());
                same(i % 2 == 0, score.isScoreSet());
                same(i % 2 == 0 ? i : 0, score.getScore());
            }
        }));
        Score other = board.getObjective("counter1").getScore("Steve");
        other.setScore(42);
        same(42, scores.get(1).getScore());
        other.resetScore();
        holds(!scores.get(1).isScoreSet(), "the old handle sees the reset");
    }

    public static void gearChangesInOrder() {
        Cow cow = world().spawn(world().getSpawnLocation(), Cow.class);
        var equipment = cow.getEquipment();
        try {
            ItemStack boots = new ItemStack(Material.LEATHER_BOOTS);
            same(List.of(284), ops("gear.armor", () -> equipment.setArmorContents(new ItemStack[] {boots})));
            same(List.of(323), ops("gear.read", () -> {
                same(boots, equipment.getBoots());
                holds(equipment.getHelmet().isEmpty(), "the missing slots are clear");
                same(boots, equipment.getArmorContents()[0]);
            }));
            equipment.setHelmet(new ItemStack(Material.IRON_HELMET));
            same(Material.IRON_HELMET, equipment.getHelmet().getType());
            same(List.of(284), ops("gear.clear", equipment::clear));
            holds(equipment.getBoots().isEmpty(), "boots removed");
        } finally {
            cow.remove();
        }
    }

    public static void playerArmorMovesTogether() {
        Player player = player("Dresser");
        try {
            var gear = player.getInventory();
            ItemStack boots = new ItemStack(Material.LEATHER_BOOTS);
            gear.setHelmet(new ItemStack(Material.IRON_HELMET));
            gear.setBoots(boots);
            var old = gear.getBoots();
            same(List.of(284), ops("gear.player", () -> gear.setArmorContents(new ItemStack[] {boots})));
            old.setAmount(0);
            same(boots, gear.getBoots());
            holds(gear.getHelmet().isEmpty(), "short input clears the other slots");
            gear.setArmorContents(null);
            holds(gear.getBoots().isEmpty(), "null clears all armor");
        } finally {
            core.quit(player.getEntityId());
        }
    }

    public static void liveBlockDataSurvivesAForcedUpdate() {
        needsPack();
        Block block = world().getBlockAt(4125, 72, 4125);
        block.setType(Material.BARREL);
        try {
            var key = new NamespacedKey("checks", "color");
            TileState kept = (TileState) block.getState(false);
            var data = kept.getPersistentDataContainer();
            same(List.of(111, 202), ops("block.data", () -> data.set(key, PersistentDataType.INTEGER, 17)));
            block.setType(Material.AIR);
            holds(kept.update(true), "restoring the block");
            TileState restored = (TileState) block.getState();
            same(17, restored.getPersistentDataContainer().get(key, PersistentDataType.INTEGER));
        } finally {
            block.setType(Material.AIR);
        }
    }

    public static void playerDataComesInBatches() {
        List<Player> players = new ArrayList<>();
        try {
            var key = new NamespacedKey("checks", "row");
            for (int i = 0; i < 13; i++) {
                Player reader = player("Reader" + i);
                players.add(reader);
                core.keep(reader.getEntityId(), key.toString(), i);
            }
            Player last = players.getLast();
            core.keep(last.getEntityId(), "checks:large", new byte[2048]);
            ticks(1);
            Runnable small = () -> {
                for (int i = 0; i < 12; i++) {
                    same(i, players.get(i).getPersistentDataContainer().get(key, PersistentDataType.INTEGER));
                }
            };
            same(List.of(245, 245, 135), ops("players.data", small));
            most(0, "players.dataAgain", small);
            same(List.of(245), ops("players.largeData", () -> {
                var data = last.getPersistentDataContainer();
                same(12, data.get(key, PersistentDataType.INTEGER));
                same(2048, data.get(new NamespacedKey("checks", "large"), PersistentDataType.BYTE_ARRAY).length);
            }));
        } finally {
            players.forEach(p -> core.quit(p.getEntityId()));
        }
    }

    public static void theEntitiesOfAChunkComeAtOnce() {
        Location corner = new Location(world(), 4000, 64, 4000);
        List<Entity> cows = new ArrayList<>();
        for (int i = 0; i < 10; i++) {
            cows.add(world().spawn(corner.clone().add(1 + i, 0, 3), Cow.class));
        }
        Entity beside = world().spawn(corner.clone().add(-0.1, 0, 3), Cow.class); // its box reaches into the chunk
        Entity edge = world().spawn(corner.clone().add(15.95, 0, 15.95), Cow.class);
        cows.add(edge);
        Chunk chunk = corner.getChunk();
        chunk.load();
        ticks(1);
        same(cows, Arrays.asList(chunk.getEntities()));
        ticks(1);
        most(1, "chunk.entities", chunk::getEntities);
        same(List.of(beside), Arrays.asList(corner.clone().add(-1, 0, 0).getChunk().getEntities()));
        cows.forEach(Entity::remove);
        beside.remove();
    }

    private static ItemStack[] some() {
        ItemStack[] items = new ItemStack[27];
        for (int i = 0; i < items.length; i += 2) {
            items[i] = new ItemStack(Material.STONE, i + 1);
        }
        return items;
    }

    private static void scan(String name, Inventory inventory, ItemStack[] wanted) {
        List<ItemStack> seen = new ArrayList<>();
        most(5, name + ".iterator", () -> inventory.forEach(seen::add));
        same(Arrays.asList(wanted), seen.subList(0, wanted.length));
        ticks(1);
        seen.clear();
        most(5, name + ".slots", () -> {
            for (int i = 0; i < inventory.getSize(); i++) {
                seen.add(inventory.getItem(i));
            }
        });
        same(Arrays.asList(wanted), seen.subList(0, wanted.length));
        ticks(1);
        most(1, name + ".one", () -> inventory.getItem(2));
        // An item that a plugin changes changes its slot, and the next look sees it.
        inventory.getItem(0);
        inventory.getItem(2);
        inventory.getItem(4).setAmount(9);
        same(9, inventory.getItem(4).getAmount());
        same(3, inventory.getItem(2).getAmount());
        inventory.setItem(6, new ItemStack(Material.DIRT));
        same(Material.DIRT, inventory.getItem(6).getType());
    }

    public static void inventoriesAreReadAtOnce() {
        Block block = world().getBlockAt(4100, 70, 4100);
        block.setType(Material.CHEST);
        Inventory chest = Live.inventories().of(block, true);
        chest.setContents(some());
        ticks(1);
        scan("chest", chest, some());
        block.setType(Material.AIR);
        Inventory menu = Bukkit.createInventory(null, 27);
        menu.setContents(some());
        ticks(1);
        scan("menu", menu, some());
        Player alice = player("Alice");
        alice.getInventory().clear();
        for (int i = 0; i < 27; i++) {
            alice.getInventory().setItem(i, some()[i]);
        }
        int id = alice.getEntityId();
        try {
            TestRegion.inventoryRevision(Live.region(), id, core.inventoryRevision(id));
            List<ItemStack> seen = new ArrayList<>();
            most(5, "player.iterator", () -> alice.getInventory().forEach(seen::add));
            same(Arrays.asList(some()), seen.subList(0, 27));
        } finally {
            TestRegion.inventoryRevision(Live.region(), id, -1);
            alice.getInventory().clear();
        }
    }

    /** Whatever happens between two looks at an inventory, each look sees the truth. */
    public static void looksAtInventoriesAreNeverOld() {
        Random random = new Random(7);
        Block block = world().getBlockAt(4102, 70, 4102);
        block.setType(Material.CHEST);
        Inventory[] all = {Bukkit.createInventory(null, 27), Live.inventories().of(block, true)};
        for (Inventory inventory : all) {
            ItemStack[] model = new ItemStack[27];
            int number = ((HostInventory) inventory).id();
            for (int step = 0; step < 3000; step++) {
                int slot = random.nextInt(27);
                switch (random.nextInt(12)) {
                    case 0 -> {
                        model[slot] = new ItemStack(Material.STONE, 1 + random.nextInt(60));
                        inventory.setItem(slot, model[slot].clone());
                    }
                    case 1 -> { // the core or somebody else, who does not go through this object
                        model[slot] = new ItemStack(Material.DIRT, 1 + random.nextInt(60));
                        Live.core().invSet(number, slot, Stacks.toWire(model[slot]));
                    }
                    case 2 -> {
                        ItemStack live = inventory.getItem(slot);
                        if (live != null) {
                            live.setAmount(1 + random.nextInt(60));
                            model[slot] = live.clone();
                        }
                    }
                    case 3 -> ticks(1);
                    default -> same(model[slot], inventory.getItem(slot));
                }
            }
            for (int i = 0; i < 27; i++) {
                same(model[i], inventory.getItem(i));
            }
        }
        block.setType(Material.AIR);
    }

    public static void teamsAreLookedUpByName() {
        Scoreboard board = Bukkit.getScoreboardManager().getNewScoreboard();
        Team team = board.registerNewTeam("many");
        List<String> names = new ArrayList<>();
        for (int i = 0; i < 100; i++) {
            names.add("player" + i);
        }
        team.addEntries(names);
        most(1, "board.entryTeam", () -> same(team, board.getEntryTeam("player99")));
        most(1, "board.hasEntry", () -> holds(team.hasEntry("player3"), "a member"));
        same(null, board.getEntryTeam("nobody"));
        same(new HashSet<>(names), team.getEntries());
        same(100, team.getSize());
        same(Set.of(team), board.getTeams());
    }

    /** Looking at a scoreboard changes nothing, so what is known of entities stays known. */
    public static void lookingAtBoardsForgetsNothing() {
        Cow cow = world().spawn(world().getSpawnLocation(), Cow.class);
        Scoreboard board = Bukkit.getScoreboardManager().getNewScoreboard();
        Team team = board.registerNewTeam("quiet");
        board.registerNewObjective("quiet", "dummy", "x").getScore("a").setScore(3);
        cow.getHealth();
        List<Integer> ops = ops("board.reads", () -> {
            for (int i = 0; i < 20; i++) {
                cow.getHealth();
                holds(!cow.isDead(), "it lives");
                board.getTeam("quiet").getPrefix();
                board.getEntryTeam("a");
                board.getObjective("quiet").getScore("a").getScore();
                board.getEntries();
                board.getTeams();
                board.getObjectives();
            }
        });
        holds(ops.stream().filter(op -> op == 120 || op == 236).count() <= 2, "asked again about the cow: " + ops);
        team.unregister();
        cow.remove();
    }

    public static void offersAreCountedWithoutReadingThem() {
        Villager villager = world().spawn(world().getSpawnLocation(), Villager.class);
        List<MerchantRecipe> offers = new ArrayList<>();
        for (int i = 0; i < 12; i++) {
            MerchantRecipe offer = new MerchantRecipe(new ItemStack(Material.STONE, i + 1), 8);
            offer.addIngredient(new ItemStack(Material.EMERALD));
            offers.add(offer);
        }
        villager.setRecipes(offers);
        most(24, "trader.offers", () -> {
            for (int i = 0; i < villager.getRecipeCount() - 1; i++) {
                same(i + 1, villager.getRecipe(i).getResult().getAmount());
            }
        });
        villager.getRecipe(2).setUses(5);
        same(5, villager.getRecipe(2).getUses());
        fails(IndexOutOfBoundsException.class, () -> villager.getRecipe(12));
        fails(IndexOutOfBoundsException.class, () -> villager.getRecipe(-1));
        villager.remove();
        same(0, villager.getRecipeCount());
        fails(IndexOutOfBoundsException.class, () -> villager.getRecipe(0));
    }

    public static void traderIsFoundInOneGo() {
        Player alice = player("Alice");
        Player bob = player("Bob");
        player("Carol");
        Merchant shop = Bukkit.createMerchant("Shop");
        MerchantRecipe offer = new MerchantRecipe(new ItemStack(Material.STONE), 8);
        offer.addIngredient(new ItemStack(Material.EMERALD));
        shop.setRecipes(List.of(offer));
        most(1, "shop.nobody", () -> same(null, shop.getTrader()));
        bob.openMerchant(shop, true);
        most(1, "shop.trader", () -> same(bob, shop.getTrader()));
        alice.openMerchant(shop, true);
        // Whoever came to the server first is named when several look into the same shop.
        same(Bukkit.getOnlinePlayers().stream().filter(p -> p == alice || p == bob).findFirst().orElseThrow(), shop.getTrader());
        alice.closeInventory();
        bob.closeInventory();
        holds(!shop.isTrading(), "nobody any more");
    }

    private static List<Integer> hit(LivingEntity cow, double[] parts, Consumer<EntityDamageEvent> change,
            Consumer<MemoryCore.Answer> answer) {
        RegisteredListener listener = new RegisteredListener(new Listener() {}, (ignored, event) ->
                change.accept((EntityDamageEvent) event), EventPriority.NORMAL, Anybody.PLUGIN, false);
        EntityDamageEvent.getHandlerList().register(listener);
        LiveChecks.runtime.plugins().subscriptions().refresh();
        try {
            return ops("damage", () -> answer.accept(core.fire(Events.EntityDamage.NUMBER, out -> {
                out.i32(cow.getEntityId());
                out.str("ENTITY_ATTACK");
                out.i32(0);
                out.i32(-1);
                out.i32(-1);
                out.pos(new Pos(0, Integer.MIN_VALUE, 0));
                out.bool(false);
                out.bool(false);
                out.f64(parts[0]);
                out.doubles(parts);
            })));
        } finally {
            EntityDamageEvent.getHandlerList().unregister(listener);
        }
    }

    /** What the parts of a hit come to only matters when a handler has changed one of them. */
    public static void hitsThatNobodyChangesAreCheap() {
        Cow cow = world().spawn(world().getSpawnLocation(), Cow.class);
        cow.getAttribute(Attribute.ARMOR).setBaseValue(10);
        double[] parts = {8, 0, 0, 0, 0, -2, 0, -1, 0};
        List<Integer> ops = hit(cow, parts, event -> { }, answer -> same(0, answer.mask()));
        holds(ops.isEmpty(), "an untouched hit took " + ops);
        // A bigger hit has the same shares, so that the core counts it again by itself.
        hit(cow, parts, event -> event.setDamage(9), answer -> {
            holds(answer.has(0) && !answer.has(1), "only the damage: " + answer.mask());
            same(9.0, answer.changed().f64());
        });
        hit(cow, parts, event -> event.setDamage(EntityDamageEvent.DamageModifier.MAGIC, -3), answer ->
                holds(answer.has(1), "the parts are the plugin's: " + answer.mask()));
        cow.remove();
    }

    public static void anOpenWindowIsNotMadeAgain() {
        Player alice = player("Alice");
        Inventory menu = Bukkit.createInventory(null, 27, "Menu");
        alice.openInventory(menu);
        var view = alice.getOpenInventory();
        most(1, "view.open", () -> holds(alice.getOpenInventory() == view, "the same window"));
        same(menu, view.getTopInventory());
        alice.closeInventory();
        holds(alice.getOpenInventory() != view, "another window");
        same(alice.getOpenInventory(), alice.getOpenInventory());
    }

    public static void chunksAreKeptOneByOne() {
        List<Chunk> before = List.copyOf(world().getForceLoadedChunks());
        most(1, "forced.set", () -> world().setChunkForceLoaded(300, -7, true));
        world().setChunkForceLoaded(-301, 8, true);
        most(1, "forced.is", () -> holds(world().isChunkForceLoaded(300, -7), "kept"));
        holds(world().isChunkForceLoaded(-301, 8) && !world().isChunkForceLoaded(-7, 300), "only those");
        same(before.size() + 2, world().getForceLoadedChunks().size());
        world().setChunkForceLoaded(300, -7, false);
        world().setChunkForceLoaded(300, -7, false);
        holds(!world().isChunkForceLoaded(300, -7), "let go");
        world().getChunkAt(-301, 8).setForceLoaded(false);
        same(before, List.copyOf(world().getForceLoadedChunks()));
    }

    public static void effectsAreAskedForOnce() {
        Cow cow = world().spawn(world().getSpawnLocation(), Cow.class);
        cow.addPotionEffect(new PotionEffect(PotionEffectType.SPEED, 200, 1));
        cow.addPotionEffect(new PotionEffect(PotionEffectType.POISON, 100, 0));
        most(1, "effects", () -> {
            for (int i = 0; i < 10; i++) {
                holds(cow.hasPotionEffect(PotionEffectType.SPEED) && !cow.hasPotionEffect(PotionEffectType.LUCK), "only what it has");
                same(100, cow.getPotionEffect(PotionEffectType.POISON).getDuration());
                same(2, cow.getActivePotionEffects().size());
            }
        });
        cow.removePotionEffect(PotionEffectType.SPEED);
        holds(!cow.hasPotionEffect(PotionEffectType.SPEED) && cow.hasPotionEffect(PotionEffectType.POISON), "one is gone");
        cow.clearActivePotionEffects();
        same(List.of(), List.copyOf(cow.getActivePotionEffects()));
        cow.remove();
        same(List.of(), List.copyOf(cow.getActivePotionEffects()));
    }

    public static void theFileOfSomebodyAwayIsReadOnce() {
        UUID id = UUID.nameUUIDFromBytes(new byte[] {1, 2, 3});
        core.wasHere(id, "Traveller");
        OfflinePlayer away = Bukkit.getOfflinePlayer(id);
        most(1, "away.lastSeen", away::getLastSeen);
        same(away.getLastPlayed(), away.getLastSeen());
        core.file(id, Compound.of("Paper", Compound.of("LastSeen", 77L).with("LastLogin", 5L))
                .with("bukkit", Compound.of("lastPlayed", 9L)));
        same(77L, away.getLastSeen());
        same(9L, away.getLastPlayed());
    }

    public static void listsAreAskedForOneEntry() {
        BanList<PlayerProfile> players = Bukkit.getBanList(BanList.Type.NAME);
        BanList<InetAddress> addresses = Bukkit.getBanList(BanList.Type.IP);
        UUID id = UUID.nameUUIDFromBytes(new byte[] {4, 5, 6});
        core.wasHere(id, "Rascal");
        players.addBan(id.toString(), "why", (Date) null, "me");
        addresses.addBan("192.0.2.77", "why", (Date) null, "me");
        holds(players.isBanned("rASCAL") && players.isBanned(id.toString()) && !players.isBanned("Rasca"), "by both names");
        holds(!players.isBanned(id.toString().toUpperCase()), "ids are written small");
        holds(addresses.isBanned("192.0.2.77") && !addresses.isBanned("192.0.2.7"), "addresses");
        same("why", players.getBanEntry("Rascal").getReason());
        same(null, players.getBanEntry("Somebody"));
        most(1, "banned", () -> players.isBanned("Rascal"));
        most(1, "whitelisted", () -> Bukkit.getOfflinePlayer(id).isWhitelisted());
        players.pardon("Rascal");
        players.pardon(id.toString());
        addresses.pardon("192.0.2.77");
        holds(!players.isBanned("Rascal"), "pardoned");
    }

    private static Goal<Mob> idle() {
        return new Goal<>() {
            @Override
            public boolean shouldActivate() {
                return false;
            }

            @Override
            public GoalKey<Mob> getKey() {
                return GoalKey.of(Mob.class, new NamespacedKey("checks", "idle"));
            }

            @Override
            public EnumSet<GoalType> getTypes() {
                return EnumSet.of(GoalType.UNKNOWN_BEHAVIOR);
            }
        };
    }

    public static void goalsOfPluginsDoNotAskForTheAge() {
        Cow cow = world().spawn(world().getSpawnLocation(), Cow.class);
        Bukkit.getMobGoals().addGoal((Mob) cow, 1, idle());
        ticks(1);
        List<Integer> ops = ops("goals.10ticks", () -> ticks(10));
        holds(!ops.contains(236), "asked for a number: " + ops);
        cow.remove();
        ticks(1);
    }

    public static void oneQuestionIsEnough() {
        ArmorStand stand = world().spawn(world().getSpawnLocation(), ArmorStand.class);
        stand.getEquipment().setHelmet(new ItemStack(Material.DIAMOND_HELMET));
        stand.getEquipment().setBoots(new ItemStack(Material.IRON_BOOTS));
        List<ItemStack> armor = new ArrayList<>();
        most(1, "armor", () -> armor.addAll(Arrays.asList(stand.getEquipment().getArmorContents())));
        same(List.of(Material.IRON_BOOTS, Material.AIR, Material.AIR, Material.DIAMOND_HELMET),
                armor.stream().map(ItemStack::getType).toList());
        armor.getFirst().setAmount(3); // what a plugin gets still belongs to the stand
        same(3, stand.getEquipment().getBoots().getAmount());
        stand.setDisabledSlots(EquipmentSlot.HAND, EquipmentSlot.HEAD);
        most(1, "stand.locks", () -> same(Set.of(EquipmentSlot.HAND, EquipmentSlot.HEAD), stand.getDisabledSlots()));
        stand.remove();
        Player alice = player("Alice");
        most(1, "attack.strength", () -> alice.getCooledAttackStrength(0.5F));
    }
}
