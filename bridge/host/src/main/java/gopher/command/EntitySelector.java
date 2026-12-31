package gopher.command;

import com.google.common.collect.Range;
import com.mojang.brigadier.StringReader;
import com.mojang.brigadier.exceptions.CommandSyntaxException;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Collections;
import java.util.Comparator;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;
import java.util.function.Predicate;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.GameMode;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.World;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;

/** A player name, a UUID or a selector such as @e[type=cow,distance=..10,limit=3]. */
final class EntitySelector {
    static final int SINGLE = 1;
    static final int PLAYERS = 2;
    private static final String PERMISSION = "minecraft.command.selector";

    private enum Order {
        ARBITRARY, NEAREST, FURTHEST, RANDOM;

        void apply(List<Entity> entities, Location origin) {
            switch (this) {
                case NEAREST -> entities.sort(byDistance(entities, origin));
                case FURTHEST -> entities.sort(byDistance(entities, origin).reversed());
                case RANDOM -> Collections.shuffle(entities);
                case ARBITRARY -> { }
            }
        }

        /** Sorting compares each of them many times, so they are only asked once where they are. */
        private static Comparator<Entity> byDistance(List<Entity> entities, Location origin) {
            Map<Entity, Double> distances = new IdentityHashMap<>();
            entities.forEach(entity -> distances.put(entity, distanceSquared(entity, origin)));
            return Comparator.comparingDouble(distances::get);
        }
    }

    private final List<Predicate<Entity>> filters = new ArrayList<>();
    private String name;
    private boolean self;
    private boolean playersOnly;
    /** Whether there has to be somebody. A list may be empty. */
    private boolean single;
    private Range<Double> distance;
    private Order order = Order.ARBITRARY;
    private int limit = Integer.MAX_VALUE;

    private EntitySelector() {}

    static EntitySelector read(StringReader reader, int flags) throws CommandSyntaxException {
        EntitySelector selector = new EntitySelector();
        int start = reader.getCursor();
        if (reader.canRead() && reader.peek() == '@') {
            reader.skip();
            selector.readKind(reader);
            if (reader.canRead() && reader.peek() == '[') {
                reader.skip();
                selector.readOptions(reader);
            }
        } else {
            selector.name = HostArgument.word(reader);
            selector.limit = 1;
            if (selector.name.isEmpty()) {
                throw HostArgument.error(reader, "argument.entity.invalid");
            }
        }
        if ((flags & SINGLE) != 0 && selector.limit > 1) {
            reader.setCursor(start);
            throw HostArgument.error(reader, selector.playersOnly ? "argument.player.toomany" : "argument.entity.toomany");
        }
        if ((flags & PLAYERS) != 0 && selector.name == null && !selector.playersOnly && !selector.self) {
            reader.setCursor(start);
            throw HostArgument.error(reader, "argument.player.entities");
        }
        selector.playersOnly |= (flags & PLAYERS) != 0;
        selector.single = (flags & SINGLE) != 0;
        return selector;
    }

    private void readKind(StringReader reader) throws CommandSyntaxException {
        char kind = reader.canRead() ? reader.read() : ' ';
        switch (kind) {
            case 'a' -> playersOnly = true;
            case 'e' -> { }
            case 's' -> {
                self = true;
                limit = 1;
            }
            case 'p', 'r', 'n' -> {
                playersOnly = kind != 'n';
                order = kind == 'r' ? Order.RANDOM : Order.NEAREST;
                limit = 1;
            }
            default -> throw HostArgument.error(reader, "argument.entity.selector.unknown", Component.text("@" + kind));
        }
    }

    private void readOptions(StringReader reader) throws CommandSyntaxException {
        reader.skipWhitespace();
        while (reader.canRead() && reader.peek() != ']') {
            String option = reader.readUnquotedString();
            reader.skipWhitespace();
            reader.expect('=');
            reader.skipWhitespace();
            boolean negated = reader.canRead() && reader.peek() == '!';
            if (negated) {
                reader.skip();
            }
            apply(option, value(reader), negated, reader);
            reader.skipWhitespace();
            if (reader.canRead() && reader.peek() == ',') {
                reader.skip();
                reader.skipWhitespace();
            }
        }
        if (!reader.canRead()) {
            throw HostArgument.error(reader, "argument.entity.options.unterminated");
        }
        reader.skip();
    }

    private static String value(StringReader reader) throws CommandSyntaxException {
        if (reader.canRead() && StringReader.isQuotedStringStart(reader.peek())) {
            return reader.readQuotedString();
        }
        int start = reader.getCursor();
        while (reader.canRead() && ",] ".indexOf(reader.peek()) < 0) {
            reader.skip();
        }
        return reader.getString().substring(start, reader.getCursor());
    }

    private void apply(String option, String value, boolean negated, StringReader reader)
            throws CommandSyntaxException {
        switch (option) {
            case "limit" -> limit = Math.max(1, Integer.parseInt(value));
            case "sort" -> order = Order.valueOf(value.toUpperCase(Locale.ROOT));
            case "distance" -> distance = Ranges.doubles(value);
            case "name" -> filter(entity -> entity.getName().equals(value), negated);
            case "tag" -> filter(entity -> value.isEmpty()
                    ? entity.getScoreboardTags().isEmpty()
                    : entity.getScoreboardTags().contains(value), negated);
            case "type" -> {
                NamespacedKey key = NamespacedKey.fromString(value);
                filter(entity -> entity.getType().getKey().equals(key), negated);
            }
            case "gamemode" -> {
                GameMode mode = GameMode.valueOf(value.toUpperCase(Locale.ROOT));
                playersOnly = true;
                filter(entity -> entity instanceof Player player && player.getGameMode() == mode, negated);
            }
            case "level" -> {
                Range<Integer> levels = Ranges.integers(value);
                playersOnly = true;
                filter(entity -> entity instanceof Player player && levels.contains(player.getLevel()), negated);
            }
            default -> throw HostArgument.error(reader, "argument.entity.options.unknown", Component.text(option));
        }
    }

    private void filter(Predicate<Entity> filter, boolean negated) {
        filters.add(negated ? filter.negate() : filter);
    }

    boolean isSelector() {
        return name == null;
    }

    String name() {
        return name;
    }

    List<Player> players(CommandSourceStack source) throws CommandSyntaxException {
        List<Player> players = new ArrayList<>();
        for (Entity entity : entities(source)) {
            if (entity instanceof Player player) {
                players.add(player);
            }
        }
        if (players.isEmpty() && single) {
            throw nobody();
        }
        return players;
    }

    static CommandSyntaxException nobody() {
        return HostArgument.error("argument.entity.notfound.player");
    }

    static boolean isAllowed(CommandSender sender) {
        return !(sender instanceof Player) || sender.hasPermission(PERMISSION);
    }

    List<Entity> entities(CommandSourceStack source) throws CommandSyntaxException {
        List<Entity> found = find(source);
        if (found.isEmpty() && single) {
            throw playersOnly ? nobody() : HostArgument.error("argument.entity.notfound.entity");
        }
        return found;
    }

    private List<Entity> find(CommandSourceStack source) throws CommandSyntaxException {
        if (name != null) {
            Entity named = named();
            return named == null ? List.of() : List.of(named);
        }
        if (!isAllowed(source.getSender())) {
            throw HostArgument.error("argument.entity.selector.not_allowed");
        }
        Location origin = source.getLocation();
        List<Entity> found = new ArrayList<>();
        for (Entity candidate : candidates(source)) {
            if (matches(candidate, origin)) {
                found.add(candidate);
            }
        }
        order.apply(found, origin);
        return found.size() > limit ? List.copyOf(found.subList(0, limit)) : found;
    }

    private Entity named() {
        Player player = Bukkit.getPlayerExact(name);
        if (player != null || name.length() != 36) {
            return player;
        }
        try {
            return Bukkit.getEntity(UUID.fromString(name));
        } catch (IllegalArgumentException e) {
            return null;
        }
    }

    private Collection<? extends Entity> candidates(CommandSourceStack source) {
        if (self) {
            return source.getExecutor() == null ? List.of() : List.of(source.getExecutor());
        }
        if (playersOnly) {
            return Bukkit.getOnlinePlayers();
        }
        List<Entity> all = new ArrayList<>();
        for (World world : Bukkit.getWorlds()) {
            all.addAll(world.getEntities());
        }
        return all;
    }

    private boolean matches(Entity entity, Location origin) {
        if (distance != null && !distance.contains(Math.sqrt(distanceSquared(entity, origin)))) {
            return false;
        }
        for (Predicate<Entity> filter : filters) {
            if (!filter.test(entity)) {
                return false;
            }
        }
        return true;
    }

    private static double distanceSquared(Entity entity, Location origin) {
        Location at = entity.getLocation();
        return at.getWorld() == origin.getWorld() ? at.distanceSquared(origin) : Double.POSITIVE_INFINITY;
    }
}
