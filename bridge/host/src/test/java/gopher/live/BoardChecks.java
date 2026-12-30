package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.player;
import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.same;

import io.papermc.paper.scoreboard.numbers.FixedFormat;
import io.papermc.paper.scoreboard.numbers.NumberFormat;
import java.lang.reflect.Field;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.atomic.AtomicReference;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import org.bukkit.Bukkit;
import org.bukkit.ChatColor;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.Statistic;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Player;
import org.bukkit.scoreboard.Criteria;
import org.bukkit.scoreboard.DisplaySlot;
import org.bukkit.scoreboard.NameTagVisibility;
import org.bukkit.scoreboard.Objective;
import org.bukkit.scoreboard.RenderType;
import org.bukkit.scoreboard.Score;
import org.bukkit.scoreboard.Scoreboard;
import org.bukkit.scoreboard.Team;

/** Scoreboards of the server and of plugins. */
@SuppressWarnings("deprecation")
final class BoardChecks {
    private BoardChecks() {}

    private static Scoreboard fresh() {
        return Bukkit.getScoreboardManager().getNewScoreboard();
    }

    public static void sidebarsOfPluginsWork() {
        Player alice = player("Alice");
        Scoreboard board = fresh();
        Objective side = board.registerNewObjective("side", "dummy", "§aMoney");
        side.setDisplaySlot(DisplaySlot.SIDEBAR);
        side.getScore("§1").setScore(5);
        Score line = side.getScore("§1");
        same(5, line.getScore());
        holds(line.isScoreSet() && !side.getScore("§2").isScoreSet(), "only one is set");
        same(0, side.getScore("§2").getScore());
        same("§aMoney", side.getDisplayName());
        same(side, board.getObjective(DisplaySlot.SIDEBAR));
        same(side, board.getObjective("side"));
        same(DisplaySlot.SIDEBAR, side.getDisplaySlot());
        same(null, board.getObjective(DisplaySlot.PLAYER_LIST));
        same(Set.of("§1"), board.getEntries());
        alice.setScoreboard(board);
        same(board, alice.getScoreboard());
        same(1, core.boardOf(alice.getEntityId()) > 0 ? 1 : 0);
        board.resetScores("§1");
        same(Set.of(), board.getEntries());
        side.setDisplaySlot(null);
        same(null, side.getDisplaySlot());
        side.unregister();
        fails(IllegalStateException.class, side::getDisplayName);
        fails(IllegalStateException.class, () -> line.setScore(1));
        same(null, board.getObjective("side"));
        alice.setScoreboard(Bukkit.getScoreboardManager().getMainScoreboard());
        same(0, core.boardOf(alice.getEntityId()));
        holds(Bukkit.getScoreboardManager().getMainScoreboard() == alice.getScoreboard(), "always the same board");
    }

    public static void objectivesKeepTheirLook() {
        Scoreboard board = fresh();
        Objective hearts = board.registerNewObjective("hp", Criteria.HEALTH, Component.text("Life", NamedTextColor.RED));
        same(RenderType.HEARTS, hearts.getRenderType());
        same("health", hearts.getCriteria());
        same(Criteria.HEALTH, hearts.getTrackedCriteria());
        holds(!hearts.isModifiable(), "only the game counts health");
        hearts.setRenderType(RenderType.INTEGER);
        same(RenderType.INTEGER, hearts.getRenderType());
        same(Component.text("Life", NamedTextColor.RED), hearts.displayName());
        fails(IllegalArgumentException.class, () -> board.registerNewObjective("hp", "dummy", "again"));
        same(Set.of(hearts), board.getObjectivesByCriteria("health"));
        same(null, hearts.numberFormat());
        hearts.numberFormat(NumberFormat.styled(NamedTextColor.GOLD));
        same(NumberFormat.styled(NamedTextColor.GOLD), hearts.numberFormat());
        hearts.setAutoUpdateDisplay(true);
        holds(hearts.willAutoUpdateDisplay(), "names follow");
        Score score = board.registerNewObjective("x", "my own", Component.text("X")).getScore("a");
        score.numberFormat(NumberFormat.fixed(Component.text("many")));
        same(Component.text("many"), ((FixedFormat) score.numberFormat()).component());
        score.numberFormat(NumberFormat.blank());
        same(NumberFormat.blank(), score.numberFormat());
        score.customName(Component.text("Somebody"));
        same(Component.text("Somebody"), score.customName());
        fails(IllegalArgumentException.class, () -> score.setTriggerable(true));
        Score vote = board.registerNewObjective("vote", Criteria.TRIGGER, "Vote").getScore("a");
        vote.setTriggerable(true);
        holds(vote.isTriggerable(), "may be triggered");
        same("minecraft.mined:minecraft.stone", Criteria.statistic(Statistic.MINE_BLOCK, Material.STONE).getName());
    }

    /** Plugins read the list of the criteria from the class behind them. */
    public static void criteriaAreListed() throws ReflectiveOperationException {
        Field all = Criteria.DUMMY.getClass().getDeclaredField("DEFAULTS");
        all.setAccessible(true);
        Map<?, ?> known = (Map<?, ?>) all.get(null);
        same(Criteria.HEALTH, known.get("health"));
        holds(known.containsKey("teamkill.red") && known.containsKey("dummy"), known.keySet().toString());
    }

    public static void teamsHaveMembers() {
        Player alice = player("Alice");
        Scoreboard board = fresh();
        Team red = board.registerNewTeam("red");
        fails(IllegalArgumentException.class, () -> board.registerNewTeam("red"));
        red.setPrefix("§c[R] ");
        red.suffix(Component.text("!"));
        same("§c[R] ", red.getPrefix());
        same(Component.text("!"), red.suffix());
        same("red", red.getDisplayName());
        holds(!red.hasColor(), "no colour");
        same(ChatColor.RESET, red.getColor());
        fails(IllegalStateException.class, red::color);
        red.setColor(ChatColor.DARK_RED);
        same(NamedTextColor.DARK_RED, red.color());
        red.color(NamedTextColor.WHITE);
        same(ChatColor.WHITE, red.getColor());
        fails(IllegalArgumentException.class, () -> red.setColor(ChatColor.BOLD));
        holds(red.allowFriendlyFire() && red.canSeeFriendlyInvisibles(), "both are usual");
        red.setAllowFriendlyFire(false);
        holds(!red.allowFriendlyFire() && red.canSeeFriendlyInvisibles(), "only one has changed");
        red.setNameTagVisibility(NameTagVisibility.HIDE_FOR_OTHER_TEAMS);
        same(NameTagVisibility.HIDE_FOR_OTHER_TEAMS, red.getNameTagVisibility());
        red.setOption(Team.Option.COLLISION_RULE, Team.OptionStatus.FOR_OWN_TEAM);
        same(Team.OptionStatus.FOR_OWN_TEAM, red.getOption(Team.Option.COLLISION_RULE));
        same(Team.OptionStatus.ALWAYS, red.getOption(Team.Option.DEATH_MESSAGE_VISIBILITY));
        Cow cow = world().spawn(new Location(world(), 500, 64, 500), Cow.class);
        red.addEntry("Alice");
        red.addEntity(cow);
        red.addEntries("a", "b");
        same(4, red.getSize());
        holds(red.hasPlayer(alice) && red.hasEntity(cow) && !red.hasEntry("c"), "members");
        same(red, board.getEntryTeam("Alice"));
        same(red, board.getEntityTeam(cow));
        Team blue = board.registerNewTeam("blue");
        blue.addPlayer(alice);
        same(blue, board.getPlayerTeam(alice));
        holds(!red.hasEntry("Alice"), "she has changed the team");
        holds(red.removeEntries(List.of("a", "x")) && !red.removeEntry("a"), "one was there");
        same(Set.of(red, blue), board.getTeams());
        int before = core.sent().size();
        blue.sendMessage(Component.text("for the team"));
        holds(core.sent().stream().skip(before).anyMatch(line -> line.contains("for the team")), "Alice hears it");
        red.unregister();
        fails(IllegalStateException.class, red::getEntries);
        same(null, board.getTeam("red"));
        same(null, red.getScoreboard());
    }

    /** Plugins make a board for everybody who joins and never say when they are done with it. */
    public static void boardsNobodyHoldsAreGivenBack() throws InterruptedException {
        int before = core.boardCount();
        for (int i = 0; i < 50; i++) {
            fresh().registerNewTeam("t");
        }
        Player alice = player("Alice");
        Scoreboard kept = fresh();
        alice.setScoreboard(kept);
        kept = null;
        for (int i = 0; i < 200 && core.boardCount() > before + 1; i++) {
            System.gc();
            Thread.sleep(5);
            ticks(1);
        }
        holds(core.boardCount() <= before + 1, "the core keeps " + core.boardCount() + " boards");
        alice.getScoreboard().registerNewTeam("still there");
    }

    public static void otherThreadsMayUpdateBoards() throws InterruptedException {
        Player alice = player("Alice");
        AtomicReference<Collection<Team>> seen = new AtomicReference<>();
        LiveChecks.elsewhere(() -> {
            Scoreboard board = fresh();
            board.registerNewTeam("x").addEntry("y");
            alice.setScoreboard(board);
            seen.set(board.getTeams());
        });
        same(1, seen.get().size());
    }

    public static void statisticsCanBeSet() {
        Player alice = player("Alice");
        alice.setStatistic(Statistic.JUMP, 4);
        alice.incrementStatistic(Statistic.JUMP);
        alice.incrementStatistic(Statistic.JUMP, 5);
        alice.decrementStatistic(Statistic.JUMP, 3);
        same(7, alice.getStatistic(Statistic.JUMP));
        alice.setStatistic(Statistic.MINE_BLOCK, Material.STONE, 0);
        alice.incrementStatistic(Statistic.MINE_BLOCK, Material.STONE, 2);
        same(2, alice.getStatistic(Statistic.MINE_BLOCK, Material.STONE));
        fails(IllegalArgumentException.class, () -> alice.setStatistic(Statistic.JUMP, -1));
        fails(IllegalArgumentException.class, () -> alice.incrementStatistic(Statistic.JUMP, 0));
    }
}
