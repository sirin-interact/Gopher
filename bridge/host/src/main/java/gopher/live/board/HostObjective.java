package gopher.live.board;

import gopher.boot.HostContext;
import gopher.gen.ObjectivePart;
import gopher.live.Live;
import gopher.value.text.Texts;
import io.papermc.paper.scoreboard.numbers.NumberFormat;
import java.util.List;
import java.util.Objects;
import net.kyori.adventure.text.Component;
import org.bukkit.OfflinePlayer;
import org.bukkit.entity.Entity;
import org.bukkit.scoreboard.Criteria;
import org.bukkit.scoreboard.DisplaySlot;
import org.bukkit.scoreboard.Objective;
import org.bukkit.scoreboard.RenderType;
import org.bukkit.scoreboard.Score;
import org.bukkit.scoreboard.Scoreboard;

/** An objective by its name. Whatever one asks of it fails when the board has none of this name any more. */
public abstract class HostObjective implements Objective {
    static final String CLASS = "org.bukkit.craftbukkit.scoreboard.CraftObjective";
    private static final String GONE = "The objective has been unregistered";

    private HostScoreboard board;
    private String name;
    private boolean unregistered;
    private long moment;
    private gopher.gen.Objective known;

    static HostObjective of(HostScoreboard board, String name) {
        HostObjective objective = HostContext.current().synthesizer().create(CLASS);
        objective.board = board;
        objective.name = name;
        return objective;
    }

    final HostObjective read(long now, gopher.gen.Objective value) {
        moment = now;
        known = value;
        return this;
    }

    final HostScoreboard board() {
        if (unregistered) {
            throw new IllegalStateException(GONE);
        }
        return board;
    }

    private gopher.gen.Objective now() {
        int id = board().id();
        long when = Live.onServerThread() ? Live.core().moment() : 0;
        if (when != 0 && when == moment) {
            return known;
        }
        gopher.gen.Objective answer = Live.core().boardObjective(id, name);
        if (answer == null) {
            throw new IllegalStateException(GONE);
        }
        if (when != 0 && when == Live.core().lastMoment()) {
            read(when, answer);
        }
        return answer;
    }

    /** Sends one part. What the others say does not matter. */
    private void change(ObjectivePart part, Component title, boolean flag, NumberFormat format) {
        Live.core().boardSetObjective(board().id(), new gopher.gen.Objective(name, "", Texts.toBytes(title), flag, flag,
                Formats.toWire(format)), 1 << part.ordinal());
    }

    @Override
    public String getName() {
        board();
        return name;
    }

    @Override
    public Component displayName() {
        return Texts.fromBytes(now().title());
    }

    @Override
    public void displayName(Component displayName) {
        change(ObjectivePart.TITLE, displayName == null ? Component.empty() : displayName, false, null);
    }

    @Override
    @SuppressWarnings("deprecation")
    public String getDisplayName() {
        return Texts.toLegacy(displayName());
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setDisplayName(String displayName) {
        displayName(Texts.fromPlainLegacy(Objects.requireNonNull(displayName, "displayName")));
    }

    @Override
    @SuppressWarnings("deprecation")
    public String getCriteria() {
        return now().criterion();
    }

    @Override
    public Criteria getTrackedCriteria() {
        return HostCriteria.of(now().criterion());
    }

    @Override
    public boolean isModifiable() {
        return !getTrackedCriteria().isReadOnly();
    }

    @Override
    public Scoreboard getScoreboard() {
        return unregistered ? null : board;
    }

    @Override
    public void unregister() {
        Live.core().boardRemoveObjective(board().id(), name);
        unregistered = true;
    }

    /** Null takes the objective out of all places. */
    @Override
    public void setDisplaySlot(DisplaySlot slot) {
        int id = board().id();
        List<String> displayed = Live.core().boardDisplayed(id);
        for (int number = 0; number < displayed.size(); number++) {
            if (displayed.get(number).equals(name)) {
                Live.core().boardDisplay(id, number, "");
            }
        }
        if (slot != null) {
            Live.core().boardDisplay(id, Slots.number(slot), name);
        }
    }

    @Override
    public DisplaySlot getDisplaySlot() {
        int number = Live.core().boardDisplayed(board().id()).indexOf(name);
        return number < 0 ? null : Slots.slot(number);
    }

    @Override
    public RenderType getRenderType() {
        return now().hearts() ? RenderType.HEARTS : RenderType.INTEGER;
    }

    @Override
    public void setRenderType(RenderType renderType) {
        change(ObjectivePart.HEARTS, Component.empty(), Objects.requireNonNull(renderType, "renderType") == RenderType.HEARTS, null);
    }

    @Override
    public boolean willAutoUpdateDisplay() {
        return now().updates();
    }

    @Override
    public void setAutoUpdateDisplay(boolean update) {
        change(ObjectivePart.UPDATES, Component.empty(), update, null);
    }

    @Override
    public NumberFormat numberFormat() {
        return Formats.toJava(now().format());
    }

    @Override
    public void numberFormat(NumberFormat format) {
        change(ObjectivePart.FORMAT, Component.empty(), false, format);
    }

    @Override
    public Score getScore(String entry) {
        board();
        return HostScore.of(this, HostScoreboard.checked(entry, "An entry"));
    }

    @Override
    @SuppressWarnings("deprecation")
    public Score getScore(OfflinePlayer player) {
        return getScore(player.getName());
    }

    @Override
    public Score getScoreFor(Entity entity) {
        return getScore(Boards.entryOf(entity));
    }

    final String key() {
        return name;
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostObjective objective && objective.board == board && objective.name.equals(name);
    }

    @Override
    public int hashCode() {
        return 31 * board.id() + name.hashCode();
    }

    @Override
    public String toString() {
        return "CraftObjective{" + name + "}";
    }
}
