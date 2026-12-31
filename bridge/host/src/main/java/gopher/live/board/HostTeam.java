package gopher.live.board;

import gopher.boot.HostContext;
import gopher.gen.TeamOption;
import gopher.gen.TeamPart;
import gopher.live.Live;
import gopher.value.text.Texts;
import java.util.ArrayList;
import java.util.Collection;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Objects;
import java.util.Set;
import java.util.stream.Collectors;
import net.kyori.adventure.audience.Audience;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.text.format.TextColor;
import org.bukkit.Bukkit;
import org.bukkit.ChatColor;
import org.bukkit.OfflinePlayer;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.scoreboard.NameTagVisibility;
import org.bukkit.scoreboard.Scoreboard;
import org.bukkit.scoreboard.Team;

/** A team by its name. Whatever one asks of it fails when the board has none of this name any more. */
public abstract class HostTeam implements Team {
    static final String CLASS = "org.bukkit.craftbukkit.scoreboard.CraftTeam";
    private static final String GONE = "The team has been unregistered";
    private static final byte COLORLESS = -1;
    private static final byte[] NOTHING = Texts.toBytes(Component.empty());

    private HostScoreboard board;
    private String name;
    private boolean unregistered;

    static HostTeam of(HostScoreboard board, String name) {
        HostTeam team = HostContext.current().synthesizer().create(CLASS);
        team.board = board;
        team.name = name;
        return team;
    }

    private int board() {
        if (unregistered) {
            throw new IllegalStateException(GONE);
        }
        return board.id();
    }

    private gopher.gen.Team now() {
        gopher.gen.Team now = Live.core().boardTeam(board(), name);
        if (now == null) {
            throw new IllegalStateException(GONE);
        }
        return now;
    }

    private List<String> entries() {
        List<String> entries = Live.core().boardEntries(board(), name);
        if (entries.isEmpty()) {
            now(); // fails when there is no such team
        }
        return entries;
    }

    private void change(TeamPart part, gopher.gen.Team changed) {
        Live.core().boardSetTeam(board(), changed, 1 << part.ordinal());
    }

    private void text(TeamPart part, Component text) {
        byte[] wire = text == null ? NOTHING : Texts.toBytes(text);
        change(part, new gopher.gen.Team(name, part == TeamPart.TITLE ? wire : NOTHING, part == TeamPart.PREFIX ? wire : NOTHING,
                part == TeamPart.SUFFIX ? wire : NOTHING, COLORLESS, 0, 0, 0, 0));
    }

    private void look(TeamPart part, byte color, int options, int relation) {
        change(part, new gopher.gen.Team(name, NOTHING, NOTHING, NOTHING, color, options, relation, relation, relation));
    }

    @Override
    public String getName() {
        board();
        return name;
    }

    @Override
    public Scoreboard getScoreboard() {
        return unregistered ? null : board;
    }

    @Override
    public void unregister() {
        Live.core().boardRemoveTeam(board(), name);
        unregistered = true;
    }

    // ---- texts and colour ----

    @Override
    public Component displayName() {
        return Texts.fromBytes(now().title());
    }

    @Override
    public void displayName(Component displayName) {
        text(TeamPart.TITLE, displayName);
    }

    @Override
    public Component prefix() {
        return Texts.fromBytes(now().prefix());
    }

    @Override
    public void prefix(Component prefix) {
        text(TeamPart.PREFIX, prefix);
    }

    @Override
    public Component suffix() {
        return Texts.fromBytes(now().suffix());
    }

    @Override
    public void suffix(Component suffix) {
        text(TeamPart.SUFFIX, suffix);
    }

    @Override
    @SuppressWarnings("deprecation")
    public String getDisplayName() {
        return Texts.toLegacy(displayName());
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setDisplayName(String displayName) {
        displayName(Texts.fromLegacy(Objects.requireNonNull(displayName, "displayName")));
    }

    @Override
    @SuppressWarnings("deprecation")
    public String getPrefix() {
        return Texts.toLegacy(prefix());
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setPrefix(String prefix) {
        prefix(Texts.fromLegacy(Objects.requireNonNull(prefix, "prefix")));
    }

    @Override
    @SuppressWarnings("deprecation")
    public String getSuffix() {
        return Texts.toLegacy(suffix());
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setSuffix(String suffix) {
        suffix(Texts.fromLegacy(Objects.requireNonNull(suffix, "suffix")));
    }

    @Override
    public boolean hasColor() {
        return now().color() != COLORLESS;
    }

    @Override
    public TextColor color() {
        byte color = now().color();
        if (color == COLORLESS) {
            throw new IllegalStateException("The team has no colour");
        }
        return NamedTextColor.NAMES.value(ChatColor.values()[color].name().toLowerCase(Locale.ROOT));
    }

    @Override
    public void color(NamedTextColor color) {
        look(TeamPart.COLOR, color == null ? COLORLESS
                : (byte) ChatColor.valueOf(NamedTextColor.NAMES.key(color).toUpperCase(Locale.ROOT)).ordinal(), 0, 0);
    }

    @Override
    @SuppressWarnings("deprecation")
    public ChatColor getColor() {
        byte color = now().color();
        return color == COLORLESS ? ChatColor.RESET : ChatColor.values()[color];
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setColor(ChatColor color) {
        if (color != ChatColor.RESET && !color.isColor()) {
            throw new IllegalArgumentException(color.name() + " is no colour");
        }
        look(TeamPart.COLOR, color == ChatColor.RESET ? COLORLESS : (byte) color.ordinal(), 0, 0);
    }

    // ---- options ----

    private boolean option(TeamOption option) {
        return (now().options() & 1 << option.ordinal()) != 0;
    }

    private void option(TeamOption option, boolean on) {
        int bit = 1 << option.ordinal();
        look(TeamPart.OPTIONS, COLORLESS, on ? now().options() | bit : now().options() & ~bit, 0);
    }

    @Override
    public boolean allowFriendlyFire() {
        return option(TeamOption.FRIENDLYFIRE);
    }

    @Override
    public void setAllowFriendlyFire(boolean enabled) {
        option(TeamOption.FRIENDLYFIRE, enabled);
    }

    @Override
    public boolean canSeeFriendlyInvisibles() {
        return option(TeamOption.SEEINVISIBLE);
    }

    @Override
    public void setCanSeeFriendlyInvisibles(boolean enabled) {
        option(TeamOption.SEEINVISIBLE, enabled);
    }

    @Override
    @SuppressWarnings("deprecation")
    public NameTagVisibility getNameTagVisibility() {
        return NameTagVisibility.values()[now().tags()];
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setNameTagVisibility(NameTagVisibility visibility) {
        look(TeamPart.TAGS, COLORLESS, 0, visibility.ordinal());
    }

    @Override
    public OptionStatus getOption(Option option) {
        gopher.gen.Team now = now();
        return OptionStatus.values()[switch (option) {
            case NAME_TAG_VISIBILITY -> now.tags();
            case DEATH_MESSAGE_VISIBILITY -> now.deaths();
            case COLLISION_RULE -> now.collision();
        }];
    }

    @Override
    public void setOption(Option option, OptionStatus status) {
        switch (option) {
            case NAME_TAG_VISIBILITY -> look(TeamPart.TAGS, COLORLESS, 0, status.ordinal());
            case DEATH_MESSAGE_VISIBILITY -> look(TeamPart.DEATHS, COLORLESS, 0, status.ordinal());
            case COLLISION_RULE -> look(TeamPart.COLLISION, COLORLESS, 0, status.ordinal());
        }
    }

    // ---- members ----

    private int members(Collection<String> add, Collection<String> remove) {
        add.forEach(entry -> HostScoreboard.checked(entry, "An entry"));
        remove.forEach(entry -> HostScoreboard.checked(entry, "An entry"));
        return Live.core().boardMembers(board(), name, List.copyOf(add), List.copyOf(remove));
    }

    @Override
    public Set<String> getEntries() {
        return new LinkedHashSet<>(entries());
    }

    @Override
    public int getSize() {
        return entries().size();
    }

    @Override
    @SuppressWarnings("deprecation")
    public Set<OfflinePlayer> getPlayers() {
        return entries().stream().map(HostScoreboard::playerOf).collect(Collectors.toCollection(LinkedHashSet::new));
    }

    @Override
    public void addEntry(String entry) {
        members(List.of(entry), List.of());
    }

    @Override
    public void addEntries(Collection<String> entries) {
        members(entries, List.of());
    }

    @Override
    @SuppressWarnings("deprecation")
    public void addPlayer(OfflinePlayer player) {
        addEntry(player.getName());
    }

    @Override
    public void addEntity(Entity entity) {
        addEntry(Boards.entryOf(entity));
    }

    @Override
    public void addEntities(Collection<Entity> entities) {
        members(entities.stream().map(Boards::entryOf).toList(), List.of());
    }

    @Override
    public boolean removeEntry(String entry) {
        return members(List.of(), List.of(entry)) > 0;
    }

    @Override
    public boolean removeEntries(Collection<String> entries) {
        return members(List.of(), entries) > 0;
    }

    @Override
    @SuppressWarnings("deprecation")
    public boolean removePlayer(OfflinePlayer player) {
        return removeEntry(player.getName());
    }

    @Override
    public boolean removeEntity(Entity entity) {
        return removeEntry(Boards.entryOf(entity));
    }

    @Override
    public boolean removeEntities(Collection<Entity> entities) {
        return members(List.of(), entities.stream().map(Boards::entryOf).toList()) > 0;
    }

    @Override
    public boolean hasEntry(String entry) {
        return name.equals(Live.core().boardTeamOf(board(), HostScoreboard.checked(entry, "An entry")));
    }

    @Override
    @SuppressWarnings("deprecation")
    public boolean hasPlayer(OfflinePlayer player) {
        return hasEntry(player.getName());
    }

    @Override
    public boolean hasEntity(Entity entity) {
        return hasEntry(Boards.entryOf(entity));
    }

    /** Messages to a team reach those of its members who are here. */
    @Override
    public Iterable<? extends Audience> audiences() {
        List<Player> here = new ArrayList<>();
        for (String entry : entries()) {
            Player player = Bukkit.getPlayerExact(entry);
            if (player != null) {
                here.add(player);
            }
        }
        return here;
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostTeam team && team.board == board && team.name.equals(name);
    }

    @Override
    public int hashCode() {
        return 31 * board.id() + name.hashCode();
    }

    @Override
    public String toString() {
        return "CraftTeam{" + name + "}";
    }
}
