package gopher.live.board;

import gopher.boot.HostContext;
import gopher.gen.ObjectiveScore;
import gopher.live.Live;
import gopher.value.profile.Profiles;
import gopher.value.text.Texts;
import java.util.Collections;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Objects;
import java.util.Set;
import java.util.stream.Collectors;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.OfflinePlayer;
import org.bukkit.entity.Entity;
import org.bukkit.scoreboard.Criteria;
import org.bukkit.scoreboard.DisplaySlot;
import org.bukkit.scoreboard.Objective;
import org.bukkit.scoreboard.RenderType;
import org.bukkit.scoreboard.Score;
import org.bukkit.scoreboard.Scoreboard;
import org.bukkit.scoreboard.Team;

/** A board of the core, which keeps everything that is on it. */
public abstract class HostScoreboard implements Scoreboard {
    static final String CLASS = "org.bukkit.craftbukkit.scoreboard.CraftScoreboard";
    private static final int LONGEST_NAME = Short.MAX_VALUE;

    private int id;

    static HostScoreboard of(int id) {
        HostScoreboard board = HostContext.current().synthesizer().create(CLASS);
        board.id = id;
        return board;
    }

    public final int id() {
        return id;
    }

    static String checked(String name, String what) {
        Objects.requireNonNull(name, what);
        if (name.length() > LONGEST_NAME) {
            throw new IllegalArgumentException(what + " cannot have " + name.length() + " characters");
        }
        return name;
    }

    static OfflinePlayer playerOf(String entry) {
        OfflinePlayer known = Bukkit.getOfflinePlayerIfCached(entry);
        return known == null ? Live.players().unknown(Profiles.offlineId(entry), entry) : known;
    }

    // ---- objectives ----

    private Objective register(String name, String criterion, Component title, RenderType look) {
        checked(name, "The name of an objective");
        Component shown = title == null ? Component.empty() : title;
        if (!Live.core().boardAddObjective(id, new gopher.gen.Objective(name, criterion, Texts.toBytes(shown),
                look == RenderType.HEARTS, false, null))) {
            throw new IllegalArgumentException("An objective of name '" + name + "' already exists");
        }
        return HostObjective.of(this, name);
    }

    @Override
    public Objective registerNewObjective(String name, String criteria, Component displayName, RenderType renderType) {
        return register(name, Objects.requireNonNull(criteria, "criteria"), displayName, renderType);
    }

    @Override
    public Objective registerNewObjective(String name, Criteria criteria, Component displayName, RenderType renderType) {
        return register(name, criteria.getName(), displayName, renderType);
    }

    @Override
    @SuppressWarnings("deprecation")
    public Objective registerNewObjective(String name, String criteria, String displayName, RenderType renderType) {
        return registerNewObjective(name, criteria, Texts.fromPlainLegacy(displayName), renderType);
    }

    @Override
    @SuppressWarnings("deprecation")
    public Objective registerNewObjective(String name, String criteria, String displayName) {
        return registerNewObjective(name, criteria, Texts.fromPlainLegacy(displayName));
    }

    @Override
    @SuppressWarnings("deprecation")
    public Objective registerNewObjective(String name, Criteria criteria, String displayName) {
        return registerNewObjective(name, criteria, Texts.fromPlainLegacy(displayName));
    }

    @Override
    @SuppressWarnings("deprecation")
    public Objective registerNewObjective(String name, Criteria criteria, String displayName, RenderType renderType) {
        return registerNewObjective(name, criteria, Texts.fromPlainLegacy(displayName), renderType);
    }

    @Override
    @SuppressWarnings("deprecation")
    public Objective registerNewObjective(String name, String criteria) {
        return registerNewObjective(name, criteria, Component.text(name));
    }

    @Override
    public Objective registerNewObjective(String name, String criteria, Component displayName) {
        return registerNewObjective(name, criteria, displayName, HostCriteria.of(criteria).getDefaultRenderType());
    }

    @Override
    public Objective registerNewObjective(String name, Criteria criteria, Component displayName) {
        return registerNewObjective(name, criteria, displayName, criteria.getDefaultRenderType());
    }

    @Override
    public Objective getObjective(String name) {
        Objects.requireNonNull(name, "name");
        long when = Live.onServerThread() ? Live.core().moment() : 0;
        gopher.gen.Objective row = Live.core().boardObjective(id, name);
        return row == null ? null : HostObjective.of(this, name).read(when, row);
    }

    @Override
    public Objective getObjective(DisplaySlot slot) {
        String name = Live.core().boardDisplayed(id).get(Slots.number(slot));
        return name.isEmpty() ? null : HostObjective.of(this, name);
    }

    @Override
    public Set<Objective> getObjectives() {
        return objectives(null);
    }

    private Set<Objective> objectives(String criterion) {
        long when = Live.onServerThread() ? Live.core().moment() : 0;
        return Live.core().boardObjectives(id).stream()
                .filter(objective -> criterion == null || objective.criterion().equals(criterion))
                .map(objective -> HostObjective.of(this, objective.name()).read(when, objective))
                .collect(Collectors.toCollection(LinkedHashSet::new));
    }

    @Override
    public Set<Objective> getObjectivesByCriteria(String criteria) {
        return objectives(Objects.requireNonNull(criteria, "criteria"));
    }

    @Override
    public Set<Objective> getObjectivesByCriteria(Criteria criteria) {
        return objectives(criteria.getName());
    }

    @Override
    public void clearSlot(DisplaySlot slot) {
        Live.core().boardDisplay(id, Slots.number(slot), "");
    }

    // ---- scores ----

    /** One for every objective, also where nothing is set. */
    @Override
    public Set<Score> getScores(String entry) {
        checked(entry, "An entry");
        long when = Live.onServerThread() ? Live.core().moment() : 0;
        if (when == 0) {
            return getObjectives().stream().map(objective -> objective.getScore(entry))
                    .collect(Collectors.toCollection(LinkedHashSet::new));
        }
        Set<Score> scores = new LinkedHashSet<>();
        for (ObjectiveScore row : Live.core().boardScores(id, entry)) {
            HostObjective objective = HostObjective.of(this, row.objective());
            scores.add(HostScore.of(objective, entry).read(when, row.score()));
        }
        return scores;
    }

    @Override
    @SuppressWarnings("deprecation")
    public Set<Score> getScores(OfflinePlayer player) {
        return getScores(player.getName());
    }

    @Override
    public Set<Score> getScoresFor(Entity entity) {
        return getScores(Boards.entryOf(entity));
    }

    @Override
    public void resetScores(String entry) {
        Live.core().boardResetScore(id, "", checked(entry, "An entry"));
    }

    @Override
    @SuppressWarnings("deprecation")
    public void resetScores(OfflinePlayer player) {
        resetScores(player.getName());
    }

    @Override
    public void resetScoresFor(Entity entity) {
        resetScores(Boards.entryOf(entity));
    }

    @Override
    public Set<String> getEntries() {
        return new LinkedHashSet<>(Live.core().boardOwners(id));
    }

    @Override
    @SuppressWarnings("deprecation")
    public Set<OfflinePlayer> getPlayers() {
        return getEntries().stream().map(HostScoreboard::playerOf).collect(Collectors.toCollection(LinkedHashSet::new));
    }

    // ---- teams ----

    @Override
    public Team registerNewTeam(String name) {
        if (!Live.core().boardAddTeam(id, checked(name, "The name of a team"))) {
            throw new IllegalArgumentException("Team name '" + name + "' is already in use");
        }
        return HostTeam.of(this, name);
    }

    @Override
    public Team getTeam(String name) {
        return Live.core().boardTeam(id, Objects.requireNonNull(name, "name")) == null ? null : HostTeam.of(this, name);
    }

    @Override
    public Set<Team> getTeams() {
        List<String> teams = Live.core().boardTeams(id);
        return teams.isEmpty() ? Collections.emptySet() : teams.stream().map(team -> HostTeam.of(this, team))
                .collect(Collectors.toCollection(LinkedHashSet::new));
    }

    @Override
    public Team getEntryTeam(String entry) {
        String team = Live.core().boardTeamOf(id, checked(entry, "An entry"));
        return team == null ? null : HostTeam.of(this, team);
    }

    @Override
    @SuppressWarnings("deprecation")
    public Team getPlayerTeam(OfflinePlayer player) {
        return getEntryTeam(player.getName());
    }

    @Override
    public Team getEntityTeam(Entity entity) {
        return getEntryTeam(Boards.entryOf(entity));
    }
}
