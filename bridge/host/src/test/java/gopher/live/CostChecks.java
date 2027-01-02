package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.player;
import static gopher.live.LiveChecks.runtime;
import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.holds;
import static gopher.value.Check.same;

import com.sun.management.ThreadMXBean;
import gopher.gen.Events;
import gopher.gen.In;
import gopher.gen.Loc;
import gopher.gen.Out;
import gopher.link.LiveObjects;
import gopher.link.TestRegion;
import gopher.live.core.MemoryCore;
import gopher.live.world.Edits;
import gopher.scenario.Scenario;
import java.lang.management.ManagementFactory;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.text.format.TextDecoration;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.attribute.Attribute;
import org.bukkit.block.Block;
import org.bukkit.boss.BarColor;
import org.bukkit.boss.BarStyle;
import org.bukkit.boss.BossBar;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Player;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.player.PlayerMoveEvent;
import org.bukkit.plugin.RegisteredListener;
import org.bukkit.scoreboard.Scoreboard;
import org.bukkit.scoreboard.Team;

/** What the ways that plugins take most often cost. The numbers are only reported, because machines differ. */
final class CostChecks {
    private static final int ROUNDS = 10;
    private static final int READS = 1_000_000;
    private static final int EVENTS = 50_000;
    private static final int FETCHES = 20_000;

    private CostChecks() {}

    /** Runs the action several times and reports the best round. Answers the bytes allocated by one step of the last. */
    private static double measure(String name, int steps, Runnable action) {
        ThreadMXBean threads = (ThreadMXBean) ManagementFactory.getThreadMXBean();
        long best = Long.MAX_VALUE;
        long bytes = 0;
        for (int i = 0; i < ROUNDS; i++) {
            long before = threads.getCurrentThreadAllocatedBytes();
            long start = System.nanoTime();
            action.run();
            best = Math.min(best, System.nanoTime() - start);
            bytes = threads.getCurrentThreadAllocatedBytes() - before;
        }
        Scenario.result("cost." + name + ".nanos", String.format("%.1f", (double) best / steps));
        Scenario.result("cost." + name + ".bytes", bytes / steps);
        return (double) bytes / steps;
    }

    public static void readingACopiedBlockAllocatesNothing() {
        World world = world();
        Block block = world.getBlockAt(900, 20, 900);
        int[] found = {0};
        double bytes = measure("block", READS, () -> {
            for (int i = 0; i < READS; i++) {
                found[0] += block.getType() == Material.DIRT ? 1 : 0;
            }
        });
        same(ROUNDS * READS, found[0]);
        holds(bytes < 0.01, bytes + " bytes for a block");
        measure("block.at", READS, () -> {
            for (int i = 0; i < READS; i++) {
                found[0] += world.getBlockAt(900 + (i & 15), 16 + (i >> 4 & 15), 900).getType() == Material.DIRT ? 1 : 0;
            }
        });
    }

    /** The core in memory takes most of the time, which is why its part is reported as well. */
    public static void fetchingASection() {
        World world = world();
        ticks(1);
        world.getType(900, 20, 900);
        int[] read = {0};
        measure("section.core", FETCHES, () -> {
            for (int i = 0; i < FETCHES; i++) {
                read[0] += Live.core().blockSection(0, 900 >> 4, 20 >> 4, 900 >> 4).length;
            }
        });
        measure("section", FETCHES, () -> {
            for (int i = 0; i < FETCHES; i++) {
                TestRegion.touch(Live.region(), 0, 900 >> 4, 20 >> 4, 900 >> 4);
                world.getType(900, 20, 900);
            }
        });
    }

    /** From the bytes of the core to the bytes of the answer, with one handler that does nothing. */
    public static void movingWithOneHandler() {
        LiveObjects live = (LiveObjects) runtime.modules().stream().filter(LiveObjects.class::isInstance)
                .findFirst().orElseThrow();
        int alice = player("Alice").getEntityId();
        Out move = new Out();
        move.i32(alice);
        MemoryCore.writeLoc(move, new Loc(0, 1, 64, 1, 0, 0));
        MemoryCore.writeLoc(move, new Loc(0, 1.1, 64, 1, 0, 0));
        move.bool(true);
        RegisteredListener nothing = new RegisteredListener(new Listener() {}, (listener, event) -> { },
                EventPriority.NORMAL, Anybody.PLUGIN, false);
        PlayerMoveEvent.getHandlerList().register(nothing);
        Edits.flush(); // what earlier checks have changed goes with the next event
        int before = core.uses().values().stream().mapToInt(Integer::intValue).sum();
        measure("move", EVENTS, () -> {
            Out answer = new Out();
            for (int i = 0; i < EVENTS; i++) {
                In in = TestRegion.carry(move);
                Events.PlayerMove event = (Events.PlayerMove) Events.read(Events.PlayerMove.NUMBER, in);
                live.event(event);
                answer.reset();
                event.answer(answer);
            }
        });
        PlayerMoveEvent.getHandlerList().unregister(nothing);
        same(before, core.uses().values().stream().mapToInt(Integer::intValue).sum());
    }

    private static void one(String name, int steps, Runnable step) {
        measure(name, steps, () -> {
            for (int i = 0; i < steps; i++) {
                step.run();
            }
        });
    }

    /** What handlers and scoreboards do for every player, again and again. */
    public static void lookingAtBeingsAndBoards() {
        Cow cow = world().spawn(world().getSpawnLocation(), Cow.class);
        cow.getAttribute(Attribute.ARMOR).setBaseValue(10);
        int[] found = {0};
        one("flag", READS, () -> found[0] += cow.isDead() ? 1 : 0);
        Scoreboard board = Bukkit.getScoreboardManager().getNewScoreboard();
        Team team = board.registerNewTeam("many");
        for (int i = 0; i < 100; i++) {
            team.addEntry("player" + i);
        }
        one("team.of", FETCHES, () -> found[0] += board.getEntryTeam("player7") == null ? 1 : 0);
        one("team.prefix.get", FETCHES, () -> found[0] += team.getPrefix().length());
        Component text = Component.text("Somebody with a rank ", NamedTextColor.GOLD, TextDecoration.BOLD);
        one("team.prefix.set", FETCHES, () -> team.prefix(text));
        cow.remove();
    }

    public static void lookingAtBlocksAndWindows() {
        Block dirt = world().getBlockAt(900, 20, 900);
        one("state", READS, dirt::getState);
        Player alice = player("Alice");
        alice.openInventory(Bukkit.createInventory(null, 27, Component.text("Menu", NamedTextColor.RED)));
        one("window", FETCHES, alice::getOpenInventory);
        alice.closeInventory();
        one("setting", FETCHES, Bukkit::getMaxPlayers);
        BossBar bar = Bukkit.createBossBar("§aSome §lboss §cwith a §ename", BarColor.RED, BarStyle.SOLID);
        bar.addPlayer(alice);
        double[] progress = {0};
        one("bar.progress", 2000, () -> bar.setProgress(progress[0] = progress[0] == 0 ? 0.5 : 0));
        bar.removeAll();
    }
}
