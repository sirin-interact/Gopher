package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.player;
import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.same;

import java.time.Duration;
import java.util.Date;
import java.util.List;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import net.kyori.adventure.bossbar.BossBar;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import org.bukkit.BanEntry;
import org.bukkit.BanList;
import org.bukkit.Bukkit;
import org.bukkit.GameMode;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.OfflinePlayer;
import org.bukkit.Statistic;
import org.bukkit.boss.BarColor;
import org.bukkit.boss.BarFlag;
import org.bukkit.boss.BarStyle;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Player;
import org.bukkit.inventory.ItemStack;
import org.bukkit.persistence.PersistentDataType;

/** Players, here or not, and the lists they are on. */
@SuppressWarnings("deprecation")
final class PlayerChecks {
    private PlayerChecks() {}

    private static boolean heard(int since, String text) {
        return core.sent().stream().skip(since).anyMatch(line -> line.contains(text));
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
        alice.sendActionBar(Component.text("bar"));
        alice.sendTitle("big", "small", 1, 2, 3);
        Bukkit.broadcast(Component.text("everybody"));
        holds(heard(since, "Alice <- \u00a7chello") && heard(since, "\u00a7aold colours")
                && heard(since, "Alice <= bar") && heard(since, "big / small 1 2 3")
                && heard(since, "Alice <- everybody"), "all of it");
    }

    public static void commandsOfTheCoreNeedTheirPermission() {
        Player alice = player("Alice");
        String command = "minecraft:gamemode creative";
        int since = core.sent().size();
        holds(alice.performCommand(command), "a command");
        holds(!heard(since, "core command of Alice") && heard(since, "do not have permission"), "refused");
        alice.setOp(true);
        holds(alice.performCommand(command), "a command");
        holds(heard(since, "core command of Alice: gamemode creative"), "allowed");
        alice.setOp(false);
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
        same(7, alice.getStatistic(Statistic.JUMP));
        fails(IllegalArgumentException.class, () -> alice.getStatistic(Statistic.MINE_BLOCK));
        same(7, alice.getStatistic(Statistic.MINE_BLOCK, Material.STONE));
    }

    public static void playersWaitBetweenUses() {
        Player alice = player("Alice");
        alice.setCooldown(Material.ENDER_PEARL, 40);
        same(40, alice.getCooldown(Material.ENDER_PEARL));
        same(40, alice.getCooldown(new ItemStack(Material.ENDER_PEARL)));
        holds(alice.hasCooldown(Material.ENDER_PEARL) && !alice.hasCooldown(Material.SHIELD), "only pearls");
        alice.setSleepingIgnored(true);
        holds(alice.isSleepingIgnored(), "need not sleep");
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
        old.removeAll();
        same(0, old.getPlayers().size());
        holds(heard(since, "bar old"), "bukkit");
    }
}
