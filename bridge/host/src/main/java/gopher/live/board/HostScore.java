package gopher.live.board;

import gopher.boot.HostContext;
import gopher.gen.ScorePart;
import gopher.live.Live;
import gopher.value.text.Texts;
import io.papermc.paper.scoreboard.numbers.NumberFormat;
import net.kyori.adventure.text.Component;
import org.bukkit.OfflinePlayer;
import org.bukkit.scoreboard.Objective;
import org.bukkit.scoreboard.Score;
import org.bukkit.scoreboard.Scoreboard;

/** What an entry has in an objective, or could have. */
public abstract class HostScore implements Score {
    static final String CLASS = "org.bukkit.craftbukkit.scoreboard.CraftScore";

    private HostObjective objective;
    private String entry;
    private long moment;
    private gopher.gen.Score known;

    static HostScore of(HostObjective objective, String entry) {
        HostScore score = HostContext.current().synthesizer().create(CLASS);
        score.objective = objective;
        score.entry = entry;
        return score;
    }

    final HostScore read(long now, gopher.gen.Score score) {
        moment = now;
        known = score;
        return this;
    }

    /** Null as long as nothing is set. */
    private gopher.gen.Score now() {
        int board = objective.board().id();
        long when = Live.onServerThread() ? Live.core().moment() : 0;
        if (when != 0 && when == moment) {
            return known;
        }
        gopher.gen.Score answer = Live.core().boardScore(board, objective.key(), entry);
        if (when != 0 && when == Live.core().lastMoment()) {
            read(when, answer);
        }
        return answer;
    }

    private void change(ScorePart part, int value, boolean open, Component shown, NumberFormat format) {
        Live.core().boardSetScore(objective.board().id(), new gopher.gen.Score(entry, objective.key(), value, open,
                shown == null ? null : Texts.toBytes(shown), Formats.toWire(format)), 1 << part.ordinal());
    }

    @Override
    public String getEntry() {
        return entry;
    }

    @Override
    @SuppressWarnings("deprecation")
    public OfflinePlayer getPlayer() {
        return HostScoreboard.playerOf(entry);
    }

    @Override
    public Objective getObjective() {
        return objective;
    }

    @Override
    public Scoreboard getScoreboard() {
        return objective.getScoreboard();
    }

    @Override
    public int getScore() {
        gopher.gen.Score now = now();
        return now == null ? 0 : now.value();
    }

    @Override
    public void setScore(int score) {
        change(ScorePart.VALUE, score, false, null, null);
    }

    @Override
    public boolean isScoreSet() {
        return now() != null;
    }

    @Override
    public void resetScore() {
        Live.core().boardResetScore(objective.board().id(), objective.key(), entry);
    }

    private void requireTrigger() {
        if (!objective.getTrackedCriteria().getName().equals("trigger")) {
            throw new IllegalArgumentException("the criteria of the objective is not trigger");
        }
    }

    @Override
    public boolean isTriggerable() {
        requireTrigger();
        gopher.gen.Score now = now();
        return now != null && now.open();
    }

    @Override
    public void setTriggerable(boolean triggerable) {
        requireTrigger();
        change(ScorePart.OPEN, 0, triggerable, null, null);
    }

    @Override
    public Component customName() {
        gopher.gen.Score now = now();
        return now == null || now.shown() == null ? null : Texts.fromBytes(now.shown());
    }

    @Override
    public void customName(Component customName) {
        change(ScorePart.SHOWN, 0, false, customName, null);
    }

    @Override
    public NumberFormat numberFormat() {
        gopher.gen.Score now = now();
        return now == null ? null : Formats.toJava(now.format());
    }

    @Override
    public void numberFormat(NumberFormat format) {
        change(ScorePart.FORMAT, 0, false, null, format);
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostScore score && score.objective.equals(objective) && score.entry.equals(entry);
    }

    @Override
    public int hashCode() {
        return 31 * objective.hashCode() + entry.hashCode();
    }

    @Override
    public String toString() {
        return "CraftScore{" + entry + " in " + objective.key() + "}";
    }
}
