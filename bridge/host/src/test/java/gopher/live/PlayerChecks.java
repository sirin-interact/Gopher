package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.player;
import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.same;

import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import com.mojang.brigadier.StringReader;
import com.mojang.brigadier.arguments.ArgumentType;
import com.mojang.brigadier.builder.LiteralArgumentBuilder;
import com.mojang.brigadier.exceptions.CommandSyntaxException;
import com.mojang.brigadier.tree.CommandNode;
import com.mojang.brigadier.tree.RootCommandNode;
import gopher.gen.Events;
import gopher.gen.Layout;
import gopher.gen.Out;
import gopher.link.TestRegion;
import gopher.live.core.CoreExtras;
import gopher.live.player.Addresses;
import gopher.live.world.HostWorld;
import gopher.synth.Missing;
import gopher.value.Values;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtWriter;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import io.papermc.paper.command.brigadier.argument.ArgumentTypes;
import io.papermc.paper.command.brigadier.argument.resolvers.ArgumentResolver;
import io.papermc.paper.connection.PlayerGameConnection;
import io.papermc.paper.dialog.Dialog;
import io.papermc.paper.event.player.PlayerCustomClickEvent;
import io.papermc.paper.registry.data.dialog.ActionButton;
import io.papermc.paper.registry.data.dialog.DialogBase;
import io.papermc.paper.registry.data.dialog.action.DialogAction;
import io.papermc.paper.registry.data.dialog.type.DialogType;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Duration;
import java.util.ArrayList;
import java.util.Date;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.locks.LockSupport;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import net.kyori.adventure.bossbar.BossBar;
import net.kyori.adventure.chat.ChatType;
import net.kyori.adventure.chat.SignedMessage;
import net.kyori.adventure.identity.Identity;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.permission.PermissionChecker;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.event.ClickCallback;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.util.TriState;
import net.md_5.bungee.api.chat.TextComponent;
import org.bukkit.BanEntry;
import org.bukkit.BanList;
import org.bukkit.Bukkit;
import org.bukkit.GameMode;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.OfflinePlayer;
import org.bukkit.Server;
import org.bukkit.Statistic;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.boss.BarColor;
import org.bukkit.boss.BarFlag;
import org.bukkit.boss.BarStyle;
import org.bukkit.command.BlockCommandSender;
import org.bukkit.command.CommandSender;
import org.bukkit.command.RemoteConsoleCommandSender;
import org.bukkit.craftbukkit.command.VanillaCommandWrapper;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Player;
import org.bukkit.event.Event;
import org.bukkit.event.EventHandler;
import org.bukkit.event.HandlerList;
import org.bukkit.event.Listener;
import org.bukkit.event.player.PlayerLoginEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.event.player.PlayerRegisterChannelEvent;
import org.bukkit.event.server.RemoteServerCommandEvent;
import org.bukkit.event.server.ServerCommandEvent;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.ShapelessRecipe;
import org.bukkit.persistence.PersistentDataContainer;
import org.bukkit.persistence.PersistentDataType;

/** Players, here or not, and the lists they are on. */
@SuppressWarnings("deprecation")
final class PlayerChecks {
    private static final int ENTITY_SET_FLAGS = 234;
    private static final int ENTITY_SET_NUMBER = 235;
    private static final int SERVER_SET = 107;
    private static final int WORLD_UNLOAD = 310;
    private static final int PLAYER_STAT = 336;
    private static final int OPEN_BLOCK = 345;
    private static final int RECIPE_ADD = 346;

    private PlayerChecks() {}

    private static boolean heard(int since, String text) {
        return core.sent().stream().skip(since).anyMatch(line -> line.contains(text));
    }

    public static void namesFollowTheCurrentSpelling() throws InterruptedException {
        Player first = player("MiXeD");
        same(first, Bukkit.getPlayerExact("MiXeD"));
        same(first, Bukkit.getPlayerExact("mixed"));
        int next = core.join("MixEd");
        try {
            same(next, Bukkit.getPlayerExact("MiXeD").getEntityId());
            same(next, Bukkit.getPlayerExact("MixEd").getEntityId());
            core.quit(first.getEntityId());
            same(next, Bukkit.getPlayerExact("MiXeD").getEntityId());
            same(next, Bukkit.getPlayerExact("MIXED").getEntityId());
            same(next, Bukkit.getPlayer("MiX").getEntityId());
            same(null, Bukkit.getPlayerExact("MiX"));
        } finally {
            core.quit(next);
        }
        same(null, Bukkit.getPlayerExact("MiXeD"));
        same(null, Bukkit.getPlayerExact("MixEd"));
    }

    public static void playersAreFoundAndSpokenTo() {
        Player alice = player("Alice");
        same(alice, Bukkit.getPlayer("ali"));
        same(null, Bukkit.getPlayerExact("Ali"));
        same(alice, Bukkit.getPlayer(alice.getUniqueId()));
        holds(Bukkit.getOnlinePlayers().contains(alice) && world().getPlayers().contains(alice), "listed");
        int since = core.sent().size();
        alice.sendMessage(Component.text("hello", NamedTextColor.RED));
        alice.sendMessage("\u00a7aold colours");
        alice.sendMessage("\u00a7btwo\nlines");
        alice.sendActionBar(Component.text("bar"));
        alice.sendTitle("big", "small", 1, 2, 3);
        Bukkit.broadcast(Component.text("everybody"));
        holds(heard(since, "Alice <- \u00a7chello") && heard(since, "\u00a7aold colours")
                && heard(since, "Alice <- \u00a7btwo") && heard(since, "Alice <- \u00a7blines") && heard(since, "Alice <= bar") && heard(since, "big / small 1 2 3")
                && heard(since, "Alice <- everybody"), "all of it");
    }

    public static void permissionsGoWithThePlayer() throws InterruptedException {
        Player player = player("Leaver");
        player.addAttachment(Anybody.PLUGIN, "rules.own", true);
        holds(player.hasPermission("rules.own"), "what a plugin gives");
        core.quit(player.getEntityId());
        holds(!player.hasPermission("rules.own"), "nothing of it is left");
        same(false, player.isPermissionSet(Server.BROADCAST_CHANNEL_USERS));
        same(false, Bukkit.getPluginManager().getPermissionSubscriptions(Server.BROADCAST_CHANNEL_USERS).contains(player));
    }

    /** Plugins may still hold the object of the last visit, which equals the new one. */
    public static void whoComesBackHearsBroadcasts() throws InterruptedException {
        Player before = player("Returner");
        core.quit(before.getEntityId());
        Player now = player("Returner");
        Listener nobodyElse = new Listener() {
            @EventHandler
            void on(PlayerLoginEvent event) {
                event.disallow(PlayerLoginEvent.Result.KICK_OTHER, "here already");
            }
        };
        try {
            holds(before != now, "another object");
            int since = core.sent().size();
            Bukkit.broadcast(Component.text("welcome"));
            holds(heard(since, "Returner <- welcome"), "after coming back");
            Bukkit.getPluginManager().registerEvents(nobodyElse, Anybody.PLUGIN);
            LiveChecks.runtime.plugins().subscriptions().refresh();
            same(-1, core.join("Returner"));
            since = core.sent().size();
            Bukkit.broadcast(Component.text("still"));
            holds(heard(since, "Returner <- still"), "after a second login was refused");
            same(List.of(true), Bukkit.getPluginManager().getPermissionSubscriptions(Server.BROADCAST_CHANNEL_USERS).stream()
                    .filter(before::equals).map(each -> each == now).toList());
        } finally {
            HandlerList.unregisterAll(nobodyElse);
            core.quit(now.getEntityId());
        }
    }

    /** What an argument finds from the point of view of the console, or null when it complains. */
    private static Object found(ArgumentType<? extends ArgumentResolver<?>> type, String text) {
        try {
            return type.parse(new StringReader(text)).resolve(VanillaCommandWrapper.getListener(Bukkit.getConsoleSender()));
        } catch (CommandSyntaxException e) {
            return null;
        }
    }

    /** Plugins take the first one of a single player, but check lists themselves. */
    public static void onlySinglePlayersHaveToBeThere() {
        Player alice = player("Alice");
        same(List.of(alice), found(ArgumentTypes.player(), "Alice"));
        same(List.of(alice), found(ArgumentTypes.entity(), "@a[name=Alice,limit=1]"));
        for (String nobody : List.of("Nobody", "@a[name=Nobody,limit=1]")) {
            same(null, found(ArgumentTypes.player(), nobody));
            same(null, found(ArgumentTypes.entity(), nobody));
            same(List.of(), found(ArgumentTypes.players(), nobody));
            same(List.of(), found(ArgumentTypes.entities(), nobody));
        }
        same(null, found(ArgumentTypes.playerProfiles(), "@a[name=Nobody]"));
        same(List.of(), Bukkit.selectEntities(Bukkit.getConsoleSender(), "@a[name=Nobody]"));
    }

    /** Libraries for texts and translations know players only like that. */
    public static void audiencesTellWhoTheyAre() {
        Player alice = player("Alice");
        same(Optional.of("Alice"), alice.get(Identity.NAME));
        same(Optional.of(alice.getUniqueId()), alice.get(Identity.UUID));
        same(Optional.of(alice.locale()), alice.get(Identity.LOCALE));
        alice.displayName(Component.text("Queen"));
        same(Optional.of(Component.text("Queen")), alice.get(Identity.DISPLAY_NAME));
        alice.displayName(null);
        same(TriState.NOT_SET, alice.get(PermissionChecker.POINTER).orElseThrow().value("nobody.knows"));
        same(Optional.empty(), Bukkit.getConsoleSender().get(Identity.NAME));
        same(Optional.of(Component.text("CONSOLE")), Bukkit.getConsoleSender().get(Identity.DISPLAY_NAME));
        same(Optional.of(world().getName()), world().get(Identity.NAME));
    }

    public static void commandsOfTheCoreNeedTheirPermission() {
        Player alice = player("Alice");
        String command = "minecraft:gamemode creative";
        int since = core.sent().size();
        holds(!alice.performCommand(command), "no command");
        holds(!heard(since, "core command of Alice") && heard(since, "command.unknown.command"), "refused");
        alice.setOp(true);
        holds(alice.performCommand(command), "a command");
        holds(heard(since, "core command of Alice: gamemode creative"), "allowed");
        alice.setOp(false);
    }

    /** What sits on a shoulder is in no world, so a plugin gets a copy of it. The fake core lets nothing fly off by itself. */
    public static void playersCarryAnimals() {
        Player alice = player("Alice");
        same(null, alice.getShoulderEntityLeft());
        Cow cow = world().spawn(new Location(world(), 8, 64, 8), Cow.class);
        alice.setShoulderEntityLeft(cow);
        holds(cow.isDead(), "the cow has left the world");
        holds(alice.getShoulderEntityLeft() instanceof Cow copy && !copy.isValid(), "it sits there");
        same(null, alice.getShoulderEntityRight());
        Cow other = world().spawn(new Location(world(), 8, 64, 8), Cow.class);
        core.extras().answers.put("freeShoulder", other.getEntityId());
        same(other, alice.releaseLeftShoulderEntity());
        core.extras().answers.remove("freeShoulder");
        same(null, alice.releaseRightShoulderEntity());
        alice.setShoulderEntityLeft(null);
        same(null, alice.getShoulderEntityLeft());
    }

    public static void playersSleepAndMendForPlugins() {
        Player alice = player("Alice");
        Location bed = new Location(world(), 8, 64, 8);
        holds(!alice.sleep(bed, false), "the game has refused");
        same(10, alice.applyMending(10));
        core.extras().answers.put("lie", 1);
        core.extras().answers.put("mend", 3);
        holds(alice.sleep(bed, true), "she sleeps");
        holds(!alice.sleep(new Location(null, 8, 64, 8), true), "a bed elsewhere");
        fails(IllegalStateException.class, () -> alice.wakeup(false));
        core.extras().answers.put("wake", 1);
        alice.wakeup(false);
        same(3, alice.applyMending(10));
        int before = alice.getTotalExperience();
        alice.giveExp(10, true);
        same(before + 3, alice.getTotalExperience());
        alice.giveExp(10);
        same(before + 13, alice.getTotalExperience());
        core.extras().answers.clear();
    }

    public static void spinsNeedATimeAndAStrength() {
        Player alice = player("Alice");
        alice.startRiptideAttack(20, 3, null);
        Compound spin = (Compound) core.extras().orders.get("spin");
        same(List.of(20, 3.0), List.of(spin.integer("ticks", 0), spin.decimal("strength", 0)));
        fails(IllegalArgumentException.class, () -> alice.startRiptideAttack(0, 3, null));
        fails(IllegalArgumentException.class, () -> alice.startRiptideAttack(20, -1, null));
        alice.startRiptideAttack(1, 0, new ItemStack(Material.STICK));
    }

    /** With the official code on board, CraftPlayer asks the stand-in. */
    public static void playersWhoAreHereAreSavedForPlugins() {
        for (Runnable save : List.<Runnable>of(() -> gopher.nms.StandIns.saveData(player("Alice")), Bukkit::savePlayers)) {
            core.extras().orders.remove("save");
            save.run();
            holds(core.extras().orders.containsKey("save"), "saved");
        }
        String folder = gopher.nms.StandIns.folder(null).toPath().toString().replace('\\', '/');
        String want = Values.current().protocol() < 775 ? "/playerdata" : "/players/data";
        holds(folder.endsWith(want) && !folder.contains("dimensions"), folder);
        holds(Files.isDirectory(Path.of(folder)), folder + " is there");
    }

    /** The core knows whoever sends a command from outside by a number below that of the console. */
    public static void answersReachThoseOutside() {
        CommandSender sender = LiveModule.senderOf(-7);
        List<Event> events = new ArrayList<>();
        Listener listener = new Listener() {
            @EventHandler
            void onCommand(RemoteServerCommandEvent event) {
                events.add(event);
                same(sender, event.getSender());
                same(sender, LiveModule.senderOf(-7));
            }
        };
        Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
        int since = core.sent().size();
        try {
            holds(LiveChecks.runtime.commands().execute(sender, "minecraft:gamemode creative"), "a command");
            holds(LiveChecks.runtime.commands().execute(sender, "bukkit:reload"), "another one");
        } finally {
            HandlerList.unregisterAll(listener);
        }
        sender.sendMessage("\u00a7aold colours");
        sender.spigot().sendMessage(new TextComponent("chat"));
        CompletableFuture.runAsync(() -> sender.sendMessage(Component.text("later"))).join();
        holds(sender instanceof RemoteConsoleCommandSender && sender.isOp() && !sender.equals(LiveModule.senderOf(-8)), "a sender");
        same(2, events.size());
        holds(heard(since, "core command of guest -7: gamemode creative") && heard(since, "guest -7 <- \u00a7cReloading all plugins")
                && heard(since, "guest -7 <- \u00a7aold colours") && heard(since, "guest -7 <- \u00a7fchat")
                && heard(since, "guest -7 <- later"), core.sent().subList(since, core.sent().size()).toString());
    }

    public static void commandBlocksSendCommands() {
        CommandSender sender = LiveModule.senderOf(CoreExtras.COMMAND_BLOCK);
        holds(sender instanceof BlockCommandSender && !(sender instanceof RemoteConsoleCommandSender), "a block");
        same(LiveChecks.world().getBlockAt(3, 70, 5), ((BlockCommandSender) sender).getBlock());
        same("Machine", sender.getName());
        holds(sender.isOp() && sender.hasPermission("some.permission"), "an operator");
        List<String> heard = new ArrayList<>();
        Listener listener = new Listener() {
            @EventHandler
            void onCommand(ServerCommandEvent event) {
                heard.add(event.getClass().getSimpleName() + ' ' + event.getCommand());
            }
        };
        Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
        int since = core.sent().size();
        try {
            holds(LiveChecks.runtime.commands().execute(sender, "minecraft:gamemode creative"), "a command");
        } finally {
            HandlerList.unregisterAll(listener);
        }
        same(List.of("ServerCommandEvent minecraft:gamemode creative"), heard);
        holds(heard(since, "core command of guest -9: gamemode creative"), core.sent().subList(since, core.sent().size()).toString());
    }

    public static void playersAreChanged() {
        Player alice = player("Alice");
        alice.setGameMode(GameMode.CREATIVE);
        same(GameMode.CREATIVE, alice.getGameMode());
        holds(alice.getAllowFlight(), "may fly");
        alice.setGameMode(GameMode.SURVIVAL);
        alice.setAllowFlight(true);
        alice.setFlying(true);
        holds(alice.isFlying(), "flies");
        same(TriState.NOT_SET, alice.hasFlyingFallDamage());
        alice.setFlyingFallDamage(TriState.TRUE);
        same(TriState.TRUE, alice.hasFlyingFallDamage());
        alice.setFlySpeed(0.3f);
        same(0.3f, alice.getFlySpeed());
        fails(IllegalArgumentException.class, () -> alice.setFlySpeed(2));
        fails(IllegalArgumentException.class, () -> alice.setHealth(1000));
        alice.setLevel(5);
        alice.setExp(0.5f);
        same(5, alice.getLevel());
        same(0.5f, alice.getExp());
        alice.giveExp(100);
        holds(alice.getLevel() > 5, "more levels");
        alice.setFoodLevel(3);
        same(3, alice.getFoodLevel());
        alice.setDisplayName("Queen");
        same("Queen", alice.getDisplayName());
        alice.displayName(null);
        same("Alice", alice.getDisplayName());
        alice.playerListName(Component.text("top"));
        same("top", alice.getPlayerListName());
        alice.setPlayerListName("\u00a76Gold");
        alice.setDisplayName("\u00a7cRed");
        for (int i = 0; i < 2; i++) {
            same("\u00a76Gold", alice.getPlayerListName());
            same("\u00a7cRed\u00a7c", alice.getDisplayName());
        }
        alice.playerListName(null);
        same(Component.text("Alice"), alice.name());
        same(alice.name(), alice.playerListName());
        same("Alice", alice.getPlayerListName());
        same("\u00a7cRed\u00a7c", alice.getDisplayName());
        same(Component.text("Red", NamedTextColor.RED), alice.displayName());
        alice.displayName(Component.text("Red", NamedTextColor.RED));
        same("\u00a7cRed", alice.getDisplayName());
        alice.setDisplayName("\u00a7cRed\u00a7r");
        same("\u00a7cRed\u00a7r", alice.getDisplayName());
        alice.setPlayerListName("\u00a7cRed\u00a7r");
        same(2, alice.playerListName().children().size());
        same("\u00a7cRed", alice.getPlayerListName());
        alice.setPlayerListName("\u00a7cRed\u00a7lBold");
        same("\u00a7cRed\u00a7c\u00a7lBold", alice.getPlayerListName());
        alice.setPlayerListName("Hi https://example.org/page?a=1 end");
        var parts = alice.playerListName().children();
        same(3, parts.size());
        same(net.kyori.adventure.text.event.ClickEvent.openUrl("https://example.org/page?a=1"), parts.get(1).clickEvent());
        same("Hi https://example.org/page?a=1 end", alice.getPlayerListName());
        alice.setPlayerListName("Alice\nignored");
        same("Alice", alice.getPlayerListName());
        alice.setPlayerListName("");
        same("Alice", alice.getPlayerListName());
        alice.setPlayerListName("Alice");
        same(alice.name(), alice.playerListName());
        alice.displayName(Component.text("again"));
        alice.setPlayerListName("\nignored");
        same("", alice.getPlayerListName());
        alice.playerListName(null);
        same("again", alice.getDisplayName());
        same(7, alice.getStatistic(Statistic.JUMP));
        fails(IllegalArgumentException.class, () -> alice.getStatistic(Statistic.MINE_BLOCK));
        int since = core.sent().size();
        same(7, alice.getStatistic(Statistic.MINE_BLOCK, Material.STONE));
        same(7, alice.getStatistic(Statistic.PLAY_ONE_MINUTE));
        holds(heard(since, "count of Alice minecraft:mined minecraft:stone")
                && heard(since, "count of Alice minecraft:custom minecraft:play_time"), "names of the game");
    }

    public static void theVersionIsKnown() {
        int since = core.sent().size();
        Player alice = player("Alice");
        alice.setOp(true);
        holds(alice.performCommand("bukkit:version"), "a command");
        for (int i = 0; i < 100 && !heard(since, "github.com"); i++) {
            ticks(1);
            LockSupport.parkNanos(10_000_000);
        }
        holds(heard(since, "Gopher") && heard(since, "github.com"), "the version");
        alice.setOp(false);
    }

    public static void playersWaitBetweenUses() {
        Player alice = player("Alice");
        alice.setCooldown(Material.ENDER_PEARL, 40);
        same(40, alice.getCooldown(Material.ENDER_PEARL));
        same(40, alice.getCooldown(new ItemStack(Material.ENDER_PEARL)));
        holds(alice.hasCooldown(Material.ENDER_PEARL) && !alice.hasCooldown(Material.SHIELD), "only pearls");
        ticks(39);
        same(1, alice.getCooldown(Material.ENDER_PEARL));
        ticks(1);
        holds(!alice.hasCooldown(Material.ENDER_PEARL), "over");
        alice.setCooldown(Material.SHIELD, Integer.MAX_VALUE);
        holds(alice.hasCooldown(Material.SHIELD), "for ever");
        alice.setCooldown(Material.SHIELD, 0);
        holds(!alice.hasCooldown(Material.SHIELD), "taken back");
        alice.setHealthScale(40);
        holds(alice.isHealthScaled() && alice.getHealthScale() == 40, "scaled");
        alice.setHealthScaled(false);
        alice.setSleepingIgnored(true);
        holds(alice.isSleepingIgnored(), "need not sleep");
    }

    public static void attributesFollowThePlayerRevision() {
        Player player = player("Tinker");
        int id = player.getEntityId();
        try {
            Attribute type = Attribute.ATTACK_DAMAGE;
            TestRegion.attributeRevision(Live.region(), id, 1);
            ticks(1);
            List<Integer> calls = core.record();
            var held = player.getAttribute(type);
            same(1.0, held.getValue());
            same(List.of(243), calls);
            ticks(1);
            calls = core.record();
            var fresh = player.getAttribute(type);
            holds(fresh != held, "fresh attribute instances");
            same(1.0, fresh.getValue());
            same(1.0, held.getBaseValue());
            holds(calls.isEmpty(), "unchanged attributes need no core read");

            fresh.setBaseValue(6);
            TestRegion.attributeRevision(Live.region(), id, 2);
            same(6.0, held.getBaseValue());
            var modifier = new AttributeModifier(
                    new NamespacedKey("checks", "power"), 2, AttributeModifier.Operation.ADD_NUMBER);
            held.addTransientModifier(modifier);
            TestRegion.attributeRevision(Live.region(), id, 3);
            same(8.0, fresh.getValue());
            ticks(1);
            calls = core.record();
            same(8.0, held.getValue());
            same(1, fresh.getModifiers().size());
            same(List.of(), calls);

            TestRegion.attributeRevision(Live.region(), id + Layout.PLAYER_SLOTS, 3);
            ticks(1);
            calls = core.record();
            same(8.0, held.getValue());
            same(List.of(243), calls);
            held.removeModifier(modifier);
            TestRegion.attributeRevision(Live.region(), id, 4);
            same(6.0, fresh.getValue());
            var large = new AttributeModifier(
                    new NamespacedKey("checks", "x".repeat(100)), 1, AttributeModifier.Operation.ADD_NUMBER);
            fresh.addTransientModifier(large);
            TestRegion.attributeRevision(Live.region(), id, 5);
            same(7.0, held.getValue());
            ticks(1);
            calls = core.record();
            same(7.0, held.getValue());
            same(List.of(243), calls);
            fresh.removeModifier(large);
            TestRegion.attributeRevision(Live.region(), id, -1);
            ticks(1);
            calls = core.record();
            same(6.0, held.getValue());
            same(List.of(243), calls);
        } finally {
            TestRegion.attributeRevision(Live.region(), id, -1);
            core.quit(id);
        }
    }

    public static void readingSeveralPlayerAttributes() {
        Player first = player("Alice");
        Player second = player("Scout");
        Player third = player("Ranger");
        Player fourth = player("Warden");
        try {
            Attribute type = Attribute.ATTACK_DAMAGE;
            fourth.getAttribute(type).setBaseValue(6);
            List<Integer> calls = core.record();
            first.getAttribute(type);
            second.getAttribute(type);
            first.getAttribute(type);
            same(List.of(243, 243), calls);
            third.getAttribute(type);
            same(6.0, fourth.getAttribute(type).getValue());
            same(List.of(243, 243, 130), calls);

            fourth.getAttribute(type).addTransientModifier(new AttributeModifier(
                    new NamespacedKey("checks", "damage"), 2, AttributeModifier.Operation.ADD_NUMBER));
            first.getAttribute(type);
            third.getAttribute(type);
            second.getAttribute(type);
            same(8.0, fourth.getAttribute(type).getValue());
            same(1, fourth.getAttribute(type).getModifiers().size());
            same(1.0, fourth.getAttribute(Attribute.ARMOR).getValue());
            core.quit(fourth.getEntityId());
            fourth = player("Warden");
            same(1.0, fourth.getAttribute(type).getValue());
        } finally {
            core.quit(second.getEntityId());
            core.quit(third.getEntityId());
            core.quit(fourth.getEntityId());
        }
    }

    public static void repeatingAPlayerScan() {
        player("Alice");
        Player scout = player("Scout");
        Player ranger = player("Ranger");
        Player warden = player("Warden");
        try {
            var order = List.copyOf(Bukkit.getOnlinePlayers());
            Player first = order.getFirst();
            int food = first.getFoodLevel();
            ticks(1);
            List<Integer> calls = core.record();
            order.forEach(Player::getHealth);
            same(List.of(236, 236, 128), calls);
            ticks(1);
            calls = core.record();
            order.forEach(Player::getHealth);
            same(List.of(128), calls);
            ticks(1);
            calls = core.record();
            first.getHealth();
            same(List.of(128), calls);
            ticks(1);
            calls = core.record();
            first.getHealth();
            order.get(1).getHealth();
            same(List.of(236, 236), calls);
            order.forEach(Player::getHealth);
            first.setFoodLevel(7);
            calls = core.record();
            same(7, first.getFoodLevel());
            same(List.of(236), calls);
            first.setFoodLevel(food);
            order.forEach(Player::getHealth);
            ticks(2);
            calls = core.record();
            first.getHealth();
            same(List.of(236), calls);
            order.forEach(Player::getHealth);
            core.quit(warden.getEntityId());
            warden = player("Warden");
            ticks(1);
            calls = core.record();
            first.getHealth();
            same(List.of(236), calls);
        } finally {
            core.quit(scout.getEntityId());
            core.quit(ranger.getEntityId());
            core.quit(warden.getEntityId());
        }
    }

    public static void readingSeveralLocations() {
        Player first = player("Alice");
        Player second = player("Scout");
        Player third = player("Ranger");
        Player fourth = player("Warden");
        try {
            Location before = new Location(world(), 4, 64, -6, 10, 15);
            Location after = new Location(Bukkit.getWorld("world_nether"), 9, 81, 11, 25, 42);
            holds(fourth.teleport(before), "first move");
            List<Integer> calls = core.record();
            first.getLocation();
            second.getX();
            first.getY();
            same(List.of(120, 120), calls);
            third.getLocation();
            Location copy = fourth.getLocation();
            same(before, copy);
            copy.setZ(0);
            same(before.getZ(), fourth.getZ());
            same(before, fourth.getLocation(copy));
            same(List.of(120, 120, 129), calls);

            holds(fourth.teleport(after), "changed worlds");
            same(after, fourth.getLocation());
            third.getLocation();
            first.getLocation();
            core.quit(fourth.getEntityId());
            fourth = player("Warden");
            same(world(), fourth.getLocation().getWorld());
        } finally {
            core.quit(second.getEntityId());
            core.quit(third.getEntityId());
            core.quit(fourth.getEntityId());
        }
    }

    public static void readingSeveralPlayersAtOnce() {
        Player first = player("Alice");
        Player second = player("Scout");
        Player third = player("Ranger");
        Player fourth = player("Warden");
        try {
            fourth.setFoodLevel(12);
            core.keys(fourth.getEntityId(), 16);
            List<Integer> calls = core.record();
            first.getHealth();
            second.getHealth();
            first.getHealth();
            same(List.of(236, 236), calls);
            same(20, third.getFoodLevel());
            same(12, fourth.getFoodLevel());
            same(20.0, fourth.getHealth());
            holds(fourth.getCurrentInput().isJump(), "the right keys");
            same(List.of(236, 236, 128), calls);
            fourth.setFoodLevel(4);
            same(4, fourth.getFoodLevel());
            third.getHealth();
            first.getHealth();
            core.keys(fourth.getEntityId(), 0);
            holds(!fourth.getCurrentInput().isJump(), "the keys changed");

            first.getHealth();
            second.getHealth();
            core.quit(fourth.getEntityId());
            fourth = player("Warden");
            same(20, fourth.getFoodLevel());
        } finally {
            core.quit(second.getEntityId());
            core.quit(third.getEntityId());
            core.quit(fourth.getEntityId());
        }
    }

    public static void keysAndSelectionOnOtherThreads() throws InterruptedException {
        Player alice = player("Alice");
        int id = alice.getEntityId();
        var inventory = alice.getInventory();
        int previous = inventory.getHeldItemSlot();
        try {
            inventory.setHeldItemSlot(2);
            core.keys(id, 4);
            List<Integer> calls = core.record();
            LiveChecks.elsewhere(() -> {
                TestRegion.playerInput(Live.region(), id, 1, 8);
                var held = alice.getCurrentInput();
                holds(held.isForward(), "forward");
                same(8, inventory.getHeldItemSlot());
                TestRegion.playerInput(Live.region(), id, 16, 0);
                same(0, inventory.getHeldItemSlot());
                holds(alice.getCurrentInput().isJump() && !held.isJump(), "the old value is unchanged");
            });
            holds(!calls.contains(236), "neither value needed the core");
            LiveChecks.elsewhere(() -> {
                TestRegion.playerInput(Live.region(), id, 128, 9);
                holds(alice.getCurrentInput().isLeft(), "invalid keys");
                same(2, inventory.getHeldItemSlot());
                TestRegion.playerInput(Live.region(), id + Layout.PLAYER_SLOTS, 1, 3);
                holds(alice.getCurrentInput().isLeft(), "another player");
                same(2, inventory.getHeldItemSlot());
            });
        } finally {
            TestRegion.playerInput(Live.region(), id, -1);
            core.keys(id, 0);
            inventory.setHeldItemSlot(previous);
        }
    }

    public static void selectionBelongsToTheSession() {
        Player p = player("Alice");
        int id = p.getEntityId();
        var inv = p.getInventory();
        int saved = inv.getHeldItemSlot();
        try {
            inv.setHeldItemSlot(2);
            TestRegion.playerInput(Live.region(), id, 1, 8);
            List<Integer> calls = core.record();
            same(8, inv.getHeldItemSlot());
            holds(p.getCurrentInput().isForward(), "unchanged keys");
            TestRegion.playerInput(Live.region(), id, 1, 0);
            same(0, inv.getHeldItemSlot());
            same(List.of(), calls);
            TestRegion.playerInput(Live.region(), id, 32);
            same(2, inv.getHeldItemSlot());
            TestRegion.playerInput(Live.region(), id, 32, 9);
            same(2, inv.getHeldItemSlot());
            TestRegion.playerInput(Live.region(), id + Layout.PLAYER_SLOTS, 1, 3);
            same(2, inv.getHeldItemSlot());
        } finally {
            TestRegion.playerInput(Live.region(), id, -1);
            inv.setHeldItemSlot(saved);
        }
    }

    public static void inputReadsUseOnlyTheCurrentSession() {
        Player alice = player("Alice");
        int id = alice.getEntityId();
        core.keys(id, 2);
        try {
            TestRegion.playerInput(Live.region(), id, 1);
            List<Integer> calls = core.record();
            var before = alice.getCurrentInput();
            holds(before.isForward() && !before.isBackward(), "local input");
            TestRegion.playerInput(Live.region(), id, 0);
            holds(!alice.getCurrentInput().isForward() && before.isForward(), "released key");
            same(List.of(), calls);
            TestRegion.playerInput(Live.region(), id + Layout.PLAYER_SLOTS, 4);
            holds(alice.getCurrentInput().isBackward(), "the slot belongs to another player");
        } finally {
            TestRegion.playerInput(Live.region(), id, -1);
            core.keys(id, 0);
        }
    }

    public static void playersWalkWhereTheirKeysSay() {
        Player alice = player("Alice");
        int id = alice.getEntityId();
        for (var held : Map.of(0, List.of(0F, 0F), 1, List.of(1F, 0F), 2, List.of(-1F, 0F), 4, List.of(0F, 1F), 8, List.of(0F, -1F), 1 | 2 | 8, List.of(0F, -1F), 1 | 4, List.of(1F, 1F)).entrySet()) {
            core.keys(id, held.getKey());
            same(held.getValue(), List.of(alice.getForwardsMovement(), alice.getSidewaysMovement()));
        }
        core.keys(id, 16);
        same(0F, alice.getUpwardsMovement());
        core.keys(id, 0);
    }

    public static void playerInputIsAValue() {
        Player alice = player("Alice");
        int id = alice.getEntityId();
        core.keys(id, 1 | 4 | 16 | 64);
        var first = alice.getCurrentInput();
        holds(first.isForward() && first.isLeft() && first.isJump() && first.isSprint(), "keys pressed");
        holds(!first.isBackward() && !first.isRight() && !first.isSneak(), "keys released");
        core.keys(id, 2 | 8 | 32);
        var other = alice.getCurrentInput();
        holds(other.isBackward() && other.isRight() && other.isSneak(), "new input");
        holds(!other.isJump() && first.isJump() && !first.isSneak(), "held input did not change");
        core.keys(id, 0);
    }

    public static void playersTravel() {
        Player alice = player("Alice");
        Location nether = new Location(Bukkit.getWorld("world_nether"), 1, 70, 1);
        holds(alice.teleport(nether), "gone");
        same(nether.getWorld(), alice.getWorld());
        CompletableFuture<Boolean> back = alice.teleportAsync(world().getSpawnLocation());
        holds(!back.isDone(), "takes a tick");
        ticks(1);
        holds(back.join() && alice.getWorld() == world(), "back");
    }

    public static void playersHideFromEachOther() {
        Player alice = player("Alice");
        Player bob = player("Bob");
        holds(alice.canSee(bob), "at first");
        alice.hidePlayer(Anybody.PLUGIN, bob);
        holds(!alice.canSee(bob) && bob.canSee(alice), "hidden");
        alice.showPlayer(Anybody.PLUGIN, bob);
        holds(alice.canSee(bob), "shown");
        core.quit(bob.getEntityId());
    }

    /** Permission plugins put their own object into the player at the login. A thread that is too early must not undo that. */
    public static void thePlayerOfTheLoginStays() {
        Player[] seen = new Player[2];
        Listener listener = new Listener() {
            @EventHandler
            void on(PlayerLoginEvent event) {
                seen[0] = event.getPlayer();
            }
        };
        Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
        LiveChecks.runtime.plugins().subscriptions().refresh();
        core.beforeArrivals(() -> {
            int id = core.players("Frank");
            holds(Live.players().of(new int[] {id}).isEmpty() && world().getPlayers().stream().noneMatch(each -> each.getEntityId() == id),
                    "in a list before joining");
            seen[1] = (Player) Live.entities().byId(id);
        });
        Player frank = player("Frank");
        core.beforeArrivals(() -> { });
        HandlerList.unregisterAll(listener);
        same("Frank", seen[1].getName());
        holds(frank == seen[0] && frank.isOnline() && Live.entities().byId(frank.getEntityId()) == frank, "the first one");
        core.quit(frank.getEntityId());
    }

    /** Most of those who log in and hang up are forgotten after a while. */
    public static void guestsAreForgotten() {
        Listener listener = new Listener() {
            @EventHandler
            void on(PlayerLoginEvent event) {
                event.allow();
            }
        };
        Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
        LiveChecks.runtime.plugins().subscriptions().refresh();
        for (int i = 0; i < 1000; i++) {
            core.visit("Guest" + i);
        }
        same(1000, Live.players().guests());
        ticks(6001);
        core.visit("Latecomer");
        same(1, Live.players().guests());
        HandlerList.unregisterAll(listener);
    }

    /** A client may name channels without end. */
    public static void channelsAreLimited() {
        Player alice = player("Alice");
        List<String> heard = new ArrayList<>();
        Listener listener = new Listener() {
            @EventHandler
            void on(PlayerRegisterChannelEvent event) {
                heard.add(event.getChannel());
            }
        };
        Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
        for (int i = 0; i < 100; i++) {
            StringBuilder names = new StringBuilder();
            for (int k = 0; k < 100; k++) {
                names.append("many:").append(i * 100 + k).append('\0');
            }
            payload(alice, "minecraft:register", names.append("x:").append("y".repeat(70)).toString());
        }
        same(128, alice.getListeningPluginChannels().size());
        same(128, heard.size());
        payload(alice, "minecraft:unregister", "many:0\0many:1");
        same(126, alice.getListeningPluginChannels().size());
        payload(alice, "x:" + "y".repeat(100), "nobody can listen to this");
        payload(alice, "minecraft:unregister", String.join("\0", alice.getListeningPluginChannels()));
        same(0, alice.getListeningPluginChannels().size());
        HandlerList.unregisterAll(listener);
    }

    public static void playersGetAnotherSkin() {
        Player alice = player("Alice");
        PlayerProfile profile = alice.getPlayerProfile();
        profile.setProperty(new ProfileProperty("textures", "red", "signed"));
        int since = core.sent().size();
        alice.setPlayerProfile(profile);
        holds(heard(since, "Alice looks like Alice"), "sent");
        same(profile.getProperties(), alice.getPlayerProfile().getProperties());
        profile.clearProperties();
        same(1, alice.getPlayerProfile().getProperties().size());
        PlayerProfile other = Bukkit.createProfile(UUID.randomUUID(), "Carol");
        alice.setPlayerProfile(other);
        holds(heard(since, "Alice looks like Carol"), "another name");
        same(alice.getUniqueId(), alice.getPlayerProfile().getId());
        same("Alice", alice.getName());
    }

    public static void messagesHaveTheFormOfTheirType() {
        Player alice = player("Alice");
        SignedMessage message = SignedMessage.system("hidden", Component.text("shown"));
        int since = core.sent().size();
        alice.sendMessage(message, ChatType.chatType(Key.key("paper:raw")).bind(Component.text("Bob")));
        alice.sendMessage(Component.text("plain"), ChatType.CHAT.bind(Component.text("Bob")));
        List<String> lines = core.sent().stream().skip(since).toList();
        same("Alice <- shown", lines.get(0).replace("\u00a7f", ""));
        holds(lines.get(1).contains("chat.type.text"), lines.get(1));
    }

    /** Plugins look these up by their names, because the API does not have them. */
    public static void membersBeyondTheApiAreFound() throws ReflectiveOperationException {
        Player alice = player("Alice");
        Class<?> type = alice.getClass();
        type.getDeclaredMethod("addChannel", String.class).invoke(alice, "voice:secret");
        holds(alice.getListeningPluginChannels().contains("voice:secret"), "added");
        type.getDeclaredMethod("removeChannel", String.class).invoke(alice, "voice:secret");
        holds(!alice.getListeningPluginChannels().contains("voice:secret"), "removed");
        int since = core.sent().size();
        type.getDeclaredMethod("refreshPlayer").invoke(alice);
        holds(heard(since, "Alice looks like"), "sent again");

        Class<?> server = Bukkit.getServer().getClass();
        same(Bukkit.getMinecraftVersion(), server.getDeclaredMethod("getMinecraftVersion").invoke(Bukkit.getServer()));
        Object behind = server.getMethod("getServer").invoke(Bukkit.getServer());
        same(Bukkit.getTPS()[0], ((double[]) behind.getClass().getField("recentTps").get(behind))[0]);

        ItemStack stack = new ItemStack(Material.STONE, 3);
        Class<?> stacks = Class.forName("org.bukkit.craftbukkit.inventory.CraftItemStack");
        Object copy = stacks.getMethod("asNMSCopy", ItemStack.class).invoke(null, stack);
        holds(stacks.isInstance(copy) && copy.equals(stack), "a copy");
        same(alice, ((CommandSourceStack) Class.forName("org.bukkit.craftbukkit.command.VanillaCommandWrapper")
                .getMethod("getListener", CommandSender.class).invoke(null, alice)).getSender());

        RootCommandNode<Object> root = new RootCommandNode<>();
        root.addChild(LiteralArgumentBuilder.literal("late").build());
        CommandNode.class.getMethod("removeCommand", String.class).invoke(root, "late");
        holds(root.getChild("late") == null && root.getChildren().isEmpty(), "no command any more");
    }

    private static void payload(Player player, String channel, String data) {
        core.fire(Events.PluginMessage.NUMBER, out -> {
            out.i32(player.getEntityId());
            out.str(channel);
            out.bytes(data.getBytes(StandardCharsets.UTF_8));
        });
    }

    public static void experienceHasALimit() {
        Player alice = player("Alice");
        alice.setLevel(0);
        alice.setExp(0);
        alice.setTotalExperience(0);
        alice.giveExp(17);
        same("2 0.0909 17", String.format(Locale.ROOT, "%d %.4f %d", alice.getLevel(), alice.getExp(), alice.getTotalExperience()));
        alice.giveExp(Integer.MAX_VALUE);
        holds(alice.getLevel() > 21_800 && alice.getExp() >= 0 && alice.getExp() < 1, "level " + alice.getLevel());
        same(Integer.MAX_VALUE, alice.getTotalExperience());
        alice.giveExp(Integer.MAX_VALUE);
        holds(alice.getLevel() > 21_800 && alice.calculateTotalExperiencePoints() > 0, "level " + alice.getLevel());
        alice.giveExp(-Integer.MAX_VALUE);
        holds(alice.getLevel() < 10, "level " + alice.getLevel());
        alice.setLevel(Integer.MAX_VALUE);
        alice.giveExp(1);
        holds(alice.getLevel() > 0, "level " + alice.getLevel());
        alice.setLevel(0);
        alice.setExp(0);
        alice.setTotalExperience(0);
    }

    /** Somebody who is here for the first time has not played before, but plays since a moment. */
    public static void newcomersHaveADate() {
        Player alice = player("Alice");
        long now = System.currentTimeMillis();
        holds(!alice.hasPlayedBefore(), "new");
        holds(now - alice.getFirstPlayed() < 600_000 && now - alice.getLastLogin() < 600_000, "since " + alice.getFirstPlayed());
    }

    public static void addressesAreRead() {
        same("/127.0.0.1:25565", Addresses.parse("127.0.0.1:25565").toString());
        same(25565, Addresses.parse("[::1]:25565").getPort());
        same("fe80:0:0:0:0:0:0:1", Addresses.parse("[fe80::1%Ethernet 2]:4000").getAddress().getHostAddress());
        same(4000, Addresses.parse("[fe80::1%eth0]:4000").getPort());
        same(0, Addresses.parse("fe80::1%eth0").getPort());
    }

    /** A button of a dialog runs plugin code, and whatever else clients click is for the listeners. */
    public static void dialogsAnswer() {
        Player alice = player("Alice");
        List<String> answers = new ArrayList<>();
        Dialog dialog = Dialog.create(factory -> factory.empty().base(DialogBase.builder(Component.text("Title")).build())
                .type(DialogType.notice(ActionButton.builder(Component.text("OK")).action(DialogAction.customClick(
                        (view, audience) -> answers.add(view.getText("name") + ' ' + ((Player) audience).getName()),
                        ClickCallback.Options.builder().uses(1).build())).build())));
        alice.showDialog(dialog);
        String shown = core.sent().getLast();
        holds(shown.startsWith("Alice dialog {") && shown.contains("Title"), shown);
        Matcher button = Pattern.compile("gopher_callback:\"?([0-9a-f-]+)").matcher(shown);
        holds(button.find(), shown);
        Compound payload = Compound.builder().put("gopher_callback", button.group(1)).put("name", "Bob").build();
        click(alice, "gopher:dialog_callback", payload);
        click(alice, "gopher:dialog_callback", payload);
        same(List.of("Bob Alice"), answers);
        alice.closeDialog();
        same("Alice dialog {}", core.sent().getLast());

        Listener listener = new Listener() {
            @EventHandler
            public void on(PlayerCustomClickEvent event) {
                answers.add(event.getIdentifier() + " " + event.getDialogResponseView().getText("name") + ' '
                        + ((PlayerGameConnection) event.getCommonConnection()).getPlayer().getName());
            }
        };
        Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
        click(alice, "a:b", payload);
        HandlerList.unregisterAll(listener);
        same(List.of("Bob Alice", "a:b Bob Alice"), answers);
    }

    private static void click(Player player, String id, Compound payload) {
        core.fire(Events.PlayerCustomClick.NUMBER, out -> {
            out.i32(player.getEntityId());
            out.str(id);
            out.opt(NbtWriter.network(payload), Out::bytes);
        });
    }

    /** What the core cannot do yet does not disturb a plugin, which only wants to be on the safe side. */
    public static void refusedSettingsAreIgnored() {
        Player alice = player("Alice");
        core.refuse(ENTITY_SET_NUMBER, true);
        core.refuse(ENTITY_SET_FLAGS, true);
        alice.setMaximumAir(100);
        alice.setCollidable(false);
        alice.setCollidable(false);
        List<Integer> others = List.of(SERVER_SET, WORLD_UNLOAD, PLAYER_STAT, OPEN_BLOCK, RECIPE_ADD);
        others.forEach(op -> core.refuse(op, true));
        Bukkit.setMaxPlayers(5);
        holds(!Bukkit.unloadWorld("world_nether", true), "still there");
        same(0, alice.getStatistic(Statistic.JUMP));
        same(null, alice.openWorkbench(null, true));
        ShapelessRecipe recipe = new ShapelessRecipe(new NamespacedKey("rules", "refused"), new ItemStack(Material.STONE));
        holds(!Bukkit.addRecipe(recipe.addIngredient(Material.DIRT)) && Bukkit.getRecipe(recipe.getKey()) == null, "no recipe");
        others.forEach(op -> core.refuse(op, false));
        core.refuse(ENTITY_SET_NUMBER, false);
        core.refuse(ENTITY_SET_FLAGS, false);
        same(300, alice.getMaximumAir());
        same(8L, Missing.hits().get("not in this core [host] -> ignored").sum());
    }

    /** An entity that nobody sees by default is seen by those to whom a plugin shows it. */
    public static void someEntitiesAreOnlyForSome() {
        Player alice = player("Alice");
        Cow cow = world().spawn(world().getSpawnLocation(), Cow.class);
        holds(cow.isVisibleByDefault() && alice.canSee(cow), "at first");
        int since = core.sent().size();
        cow.setVisibleByDefault(false);
        holds(!alice.canSee(cow), "for nobody");
        alice.showEntity(Anybody.PLUGIN, cow);
        holds(alice.canSee(cow), "for her");
        Player bob = player("Bob");
        holds(!bob.canSee(cow), "not for him");
        String id = " " + cow.getEntityId() + " ";
        same(List.of("Alice sees" + id + "false", "Alice sees" + id + "true", "Bob sees" + id + "false"),
                core.sent().stream().skip(since).filter(line -> line.contains(id)).toList());
        core.quit(bob.getEntityId());
        cow.remove();
    }

    /** What plugins store with a player is on his own object as well as in his file. */
    public static void playersKeepDataOfPlugins() {
        NamespacedKey key = new NamespacedKey("rules", "home");
        player("Alice").getPersistentDataContainer().set(key, PersistentDataType.STRING, "sea");
        same("sea", player("Alice").getPersistentDataContainer().get(key, PersistentDataType.STRING));
    }

    /** Whoever asks at the login, when nothing of it is known yet, must not make the player lose it. */
    public static void dataOutlivesALookAtTheLogin() {
        NamespacedKey home = new NamespacedKey("rules", "home");
        NamespacedKey visits = new NamespacedKey("rules", "visits");
        PersistentDataContainer[] early = new PersistentDataContainer[1];
        Listener listener = new Listener() {
            @EventHandler
            void on(PlayerLoginEvent event) {
                early[0] = event.getPlayer().getPersistentDataContainer();
                early[0].set(visits, PersistentDataType.INTEGER, 2);
            }
        };
        Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
        LiveChecks.runtime.plugins().subscriptions().refresh();
        core.beforeArrivals(() -> core.keep(core.players("Grace"), home.toString(), "sea"));
        Player grace = player("Grace");
        core.beforeArrivals(() -> { });
        HandlerList.unregisterAll(listener);
        PersistentDataContainer data = grace.getPersistentDataContainer();
        holds(data == early[0], "one container for all");
        same("sea", data.get(home, PersistentDataType.STRING));
        same(2, data.get(visits, PersistentDataType.INTEGER));
        data.set(visits, PersistentDataType.INTEGER, 3);
        same("sea", core.kept(grace.getEntityId()).get(home.toString()));
        same(3, core.kept(grace.getEntityId()).get(visits.toString()));
        core.quit(grace.getEntityId());
    }

    public static void anOldQuitCannotRemoveANewLogin() throws InterruptedException {
        var online = Bukkit.getOnlinePlayers();
        int before = online.size();
        Player one = player("Rejoining");
        one.getInventory().setHeldItemSlot(2);
        var first = online.iterator();
        same(before + 1, online.size());
        core.join("Rejoining");
        Player two = Bukkit.getPlayerExact("Rejoining");
        int id = one.getEntityId();
        TestRegion.playerInput(Live.region(), id, 0, 8);
        TestRegion.playerWorld(Live.region(), id, ((HostWorld) Bukkit.getWorld("world_nether")).id());
        TestRegion.inventoryRevision(Live.region(), id, core.inventoryRevision(id));
        try {
            same(2, one.getInventory().getHeldItemSlot());
            same(world(), one.getWorld());
            var home = world();
            LiveChecks.elsewhere(() -> same(home, one.getWorld()));
            List<Integer> calls = core.record();
            one.getInventory().getItem(0);
            one.getInventory().getItem(0);
            same(2, calls.size());
        } finally {
            TestRegion.playerInput(Live.region(), id, -1);
            TestRegion.playerWorld(Live.region(), id, -1);
            TestRegion.inventoryRevision(Live.region(), id, -1);
        }
        holds(one != two && one.isOnline() && two.isOnline(), "the UUID is online");
        same(before + 1, online.size());
        core.quit(one.getEntityId());
        holds(one.isOnline() && !one.isConnected() && one.getPlayer() == one, "old handle after reconnect");
        holds(two.isConnected() && two.getPlayer() == two, "new handle");
        holds(two == Bukkit.getPlayer(one.getUniqueId()) && two == Bukkit.getPlayerExact("rejoining"), "still present");
        holds(online.stream().anyMatch(p -> p == two) && online.stream().noneMatch(p -> p == one), "fresh traversal");
        List<Player> earlier = new java.util.ArrayList<>();
        first.forEachRemaining(earlier::add);
        holds(earlier.getLast() == one, "join order during a traversal");
        fails(UnsupportedOperationException.class, online::clear);
        core.quit(two.getEntityId());
        same(before, online.size());
        holds(!one.isOnline() && !two.isOnline() && Bukkit.getPlayer(two.getUniqueId()) == null, "both away");
        holds(one.getPlayer() == one && two.getPlayer() == two, "each handle returns itself");
    }

    public static void theEnderChestOfThoseWhoHaveLeftAnswers() {
        Player olga = player("Olga");
        Inventory before = olga.getEnderChest();
        before.setItem(3, new ItemStack(Material.STONE, 5));
        core.quit(olga.getEntityId());
        Inventory chest = olga.getEnderChest();
        same(27, chest.getSize());
        same(5, chest.getItem(3).getAmount());
        same(null, chest.getItem(4));
        same(Material.STONE, chest.getContents()[3].getType());
        holds(chest.contains(Material.STONE) && before.contains(Material.STONE), "the stones are still there");
        chest.clear();
        chest.addItem(new ItemStack(Material.STONE));
    }

    public static void barsEndWithTheirPlayer() {
        Player erin = player("Erin");
        BossBar bar = BossBar.bossBar(Component.text("Arena"), 1, BossBar.Color.RED, BossBar.Overlay.PROGRESS);
        erin.showBossBar(bar);
        holds(erin.activeBossBars().iterator().hasNext(), "shown");
        core.quit(erin.getEntityId());
        erin.showBossBar(bar);
        holds(!erin.activeBossBars().iterator().hasNext() && !bar.viewers().iterator().hasNext(), "nobody is there to see it");
    }

    /** Plugins still find them online, but not connected. */
    public static void thoseWhoQuitAreNotConnected() {
        core.quit(player("Nora").getEntityId());
        OfflinePlayer known = Bukkit.getOfflinePlayer("Nora");
        Player nora = player("Nora");
        List<String> seen = new ArrayList<>();
        Listener listener = new Listener() {
            @EventHandler
            void on(PlayerQuitEvent event) {
                Player player = event.getPlayer();
                seen.add("online " + player.isOnline() + " connected " + player.isConnected() + ' ' + known.isConnected());
            }
        };
        Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
        try {
            holds(nora.isConnected() && known.isConnected(), "connected");
            core.quit(nora.getEntityId());
        } finally {
            HandlerList.unregisterAll(listener);
        }
        same(List.of("online true connected false false"), seen);
        holds(!nora.isOnline() && !nora.isConnected(), "away");
    }

    public static void strangersAndTheAbsent() {
        Player carol = player("Carol");
        UUID id = carol.getUniqueId();
        core.quit(carol.getEntityId());
        holds(!carol.isOnline() && !carol.isConnected(), "left");
        carol.sendMessage("nobody hears this");
        carol.kick(Component.text("nor this"));
        OfflinePlayer absent = Bukkit.getOfflinePlayer(id);
        holds(absent.hasPlayedBefore() && !absent.isOnline() && absent.getPlayer() == null, "known");
        same("Carol", absent.getName());
        same(carol, absent);
        same(world(), absent.getLocation().getWorld());
        same(0, absent.getStatistic(Statistic.JUMP));
        same(id, Bukkit.getOfflinePlayerIfCached("Carol").getUniqueId());
        OfflinePlayer stranger = Bukkit.getOfflinePlayer(new UUID(1, 2));
        holds(!stranger.hasPlayedBefore() && stranger.getName() == null && stranger.getLocation() == null, "unknown");
        holds(List.of(Bukkit.getOfflinePlayers()).contains(absent), "listed");
    }

    /** A plugin gets the place where the player would stand, or the block of the bed. There is no such place without a bed, unless it is forced. */
    public static void whereSomebodyComesBack() {
        Player alice = player("Alice");
        Location bed = new Location(world(), 10, 180, 58, 45, 0);
        alice.setRespawnLocation(bed, true);
        Location stands = new Location(world(), 10.5, 180.1, 58.5, 45, 0);
        same(stands, alice.getRespawnLocation());
        same(stands, alice.getBedSpawnLocation());
        same(bed, alice.getRespawnLocation(false));
        alice.setRespawnLocation(bed, false);
        same(null, alice.getRespawnLocation());
        same(bed, alice.getRespawnLocation(false));
        alice.setRespawnLocation(null, true);
        same(null, alice.getRespawnLocation());
    }

    public static void operatorsAndTheWhitelist() {
        OfflinePlayer dave = Bukkit.getOfflinePlayer("Dave");
        holds(!dave.isOp() && !dave.isWhitelisted(), "nobody yet");
        dave.setOp(true);
        dave.setWhitelisted(true);
        holds(dave.isOp() && dave.isWhitelisted(), "both");
        holds(player("Dave").isOp() && player("Dave").hasPermission("anything.at.all"), "an operator");
        dave.setOp(false);
        holds(!player("Dave").isOp() && !player("Dave").hasPermission("anything.at.all"), "no longer");
        core.quit(player("Dave").getEntityId());
    }

    public static void playersAreBanned() {
        BanList<com.destroystokyo.paper.profile.PlayerProfile> bans = Bukkit.getBanList(BanList.Type.PROFILE);
        OfflinePlayer eve = Bukkit.getOfflinePlayer("Eve");
        BanEntry<?> entry = eve.ban("griefing", (Date) null, "test");
        same("griefing", entry.getReason());
        holds(eve.isBanned() && bans.isBanned(eve.getPlayerProfile()), "banned");
        same("griefing", bans.getBanEntry(eve.getPlayerProfile()).getReason());
        bans.pardon(eve.getPlayerProfile());
        holds(!eve.isBanned(), "forgiven");
        Bukkit.banIP("10.0.0.1");
        same(java.util.Set.of("10.0.0.1"), Bukkit.getIPBans());
        Bukkit.unbanIP("10.0.0.1");
        same(java.util.Set.of(), Bukkit.getIPBans());
        eve.ban("short", Duration.ofHours(1), null);
        holds(((BanEntry<?>) bans.getBanEntry(eve.getPlayerProfile())).getExpiration().after(new Date()), "ends");
        bans.pardon(eve.getPlayerProfile());
    }

    /** Whoever comes back sees nothing of an old bar until a plugin shows it again. */
    public static void barsAreShownAgain() {
        org.bukkit.boss.BossBar bar = Bukkit.createBossBar("for all", BarColor.BLUE, BarStyle.SOLID);
        BossBar other = BossBar.bossBar(Component.text("x"), 1, BossBar.Color.RED, BossBar.Overlay.PROGRESS);
        for (int i = 0; i < 2; i++) {
            Player grace = player("Grace");
            int since = core.sent().size();
            bar.addPlayer(grace);
            grace.showBossBar(other);
            same(2L, core.sent().stream().skip(since)
                    .filter(line -> line.startsWith("bar shown to [" + grace.getEntityId() + "]")).count());
            core.quit(grace.getEntityId());
            same(List.of(), bar.getPlayers());
        }
    }

    /** Bars of both kinds become the same ops. */
    public static void barsAreShown() {
        Player alice = player("Alice");
        int since = core.sent().size();
        BossBar bar = BossBar.bossBar(Component.text("raid"), 0.5f, BossBar.Color.RED, BossBar.Overlay.NOTCHED_10);
        alice.showBossBar(bar);
        bar.name(Component.text("won"));
        alice.hideBossBar(bar);
        holds(heard(since, "bar raid") && heard(since, "to won"), "adventure " + core.sent().subList(since, core.sent().size()));
        org.bukkit.boss.BossBar old = Bukkit.createBossBar("old", BarColor.BLUE, BarStyle.SOLID, BarFlag.DARKEN_SKY);
        old.addPlayer(alice);
        same(List.of(alice), old.getPlayers());
        fails(IllegalArgumentException.class, () -> old.setProgress(2));
        old.setProgress(0.25);
        int told = core.sent().size();
        old.setProgress(0.25);
        old.setTitle("old");
        old.setColor(BarColor.BLUE);
        old.setStyle(BarStyle.SOLID);
        same(told, core.sent().size());
        old.removeAll();
        same(0, old.getPlayers().size());
        holds(heard(since, "bar old"), "bukkit");
    }
}
