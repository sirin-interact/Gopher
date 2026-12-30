package gopher.command;

import com.destroystokyo.paper.profile.PlayerProfile;
import com.google.common.collect.Range;
import com.google.gson.JsonElement;
import com.google.gson.JsonParser;
import com.mojang.brigadier.StringReader;
import com.mojang.brigadier.arguments.ArgumentType;
import com.mojang.brigadier.context.CommandContext;
import com.mojang.brigadier.exceptions.CommandSyntaxException;
import gopher.live.player.HostPlayer;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import io.papermc.paper.command.brigadier.argument.AxisSet;
import io.papermc.paper.command.brigadier.argument.SignedMessageResolver;
import io.papermc.paper.command.brigadier.argument.position.ColumnBlockPosition;
import io.papermc.paper.command.brigadier.argument.position.ColumnFinePosition;
import io.papermc.paper.command.brigadier.argument.predicate.BlockInWorldPredicate;
import io.papermc.paper.command.brigadier.argument.predicate.ItemStackPredicate;
import io.papermc.paper.command.brigadier.argument.range.DoubleRangeProvider;
import io.papermc.paper.command.brigadier.argument.range.IntegerRangeProvider;
import io.papermc.paper.command.brigadier.argument.resolvers.AngleResolver;
import io.papermc.paper.command.brigadier.argument.resolvers.BlockPositionResolver;
import io.papermc.paper.command.brigadier.argument.resolvers.ColumnBlockPositionResolver;
import io.papermc.paper.command.brigadier.argument.resolvers.ColumnFinePositionResolver;
import io.papermc.paper.command.brigadier.argument.resolvers.FinePositionResolver;
import io.papermc.paper.command.brigadier.argument.resolvers.PlayerProfileListResolver;
import io.papermc.paper.command.brigadier.argument.resolvers.RotationResolver;
import io.papermc.paper.command.brigadier.argument.resolvers.selector.EntitySelectorArgumentResolver;
import io.papermc.paper.command.brigadier.argument.resolvers.selector.PlayerSelectorArgumentResolver;
import io.papermc.paper.entity.LookAnchor;
import io.papermc.paper.math.Position;
import io.papermc.paper.math.Rotation;
import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.TypedKey;
import java.util.AbstractSet;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.EnumSet;
import java.util.Iterator;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.regex.Pattern;
import net.kyori.adventure.chat.SignedMessage;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.text.format.Style;
import net.kyori.adventure.text.format.TextColor;
import net.kyori.adventure.text.serializer.gson.GsonComponentSerializer;
import org.bukkit.Axis;
import org.bukkit.Bukkit;
import org.bukkit.GameMode;
import org.bukkit.HeightMap;
import org.bukkit.Keyed;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.Tag;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.block.data.BlockData;
import org.bukkit.block.structure.Mirror;
import org.bukkit.block.structure.StructureRotation;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.inventory.ItemStack;
import org.bukkit.scoreboard.Criteria;
import org.bukkit.scoreboard.DisplaySlot;
import org.bukkit.util.Vector;

/** The argument types behind ArgumentTypes. The service interface is package-private, the shape is enough. */
public class VanillaArguments {
    public static final String SERVICE = "io.papermc.paper.command.brigadier.argument.VanillaArgumentProvider";
    private static final String CENTRED = "1";
    private static final List<String> SELECTORS = List.of("@a", "@e", "@n", "@p", "@r", "@s");
    private static final Pattern HEX_COLOR = Pattern.compile("[0-9a-fA-F]{3}|[0-9a-fA-F]{6}");
    private static final Map<Character, Integer> TICKS = Map.of('d', 24000, 's', 20, 't', 1);
    private static final Map<String, StructureRotation> ROTATIONS = Map.of(
            "none", StructureRotation.NONE,
            "clockwise_90", StructureRotation.CLOCKWISE_90,
            "180", StructureRotation.CLOCKWISE_180,
            "counterclockwise_90", StructureRotation.COUNTERCLOCKWISE_90);

    public ArgumentType<EntitySelectorArgumentResolver> entity() {
        return entities(EntitySelector.SINGLE);
    }

    public ArgumentType<EntitySelectorArgumentResolver> entities() {
        return entities(0);
    }

    private static ArgumentType<EntitySelectorArgumentResolver> entities(int flags) {
        return HostArgument.<EntitySelectorArgumentResolver>of("entity", reader -> {
            EntitySelector selector = EntitySelector.read(reader, flags);
            return selector::entities;
        }).option(String.valueOf(flags)).suggestingTo(VanillaArguments::playerNames);
    }

    public ArgumentType<PlayerSelectorArgumentResolver> player() {
        return players(EntitySelector.PLAYERS | EntitySelector.SINGLE);
    }

    public ArgumentType<PlayerSelectorArgumentResolver> players() {
        return players(EntitySelector.PLAYERS);
    }

    private static ArgumentType<PlayerSelectorArgumentResolver> players(int flags) {
        return HostArgument.<PlayerSelectorArgumentResolver>of("entity", reader -> {
            EntitySelector selector = EntitySelector.read(reader, flags);
            return selector::players;
        }).option(String.valueOf(flags)).suggestingTo(VanillaArguments::playerNames);
    }

    private static Collection<String> playerNames(CommandSender sender) {
        List<String> names = new ArrayList<>(sender != null && EntitySelector.isAllowed(sender) ? SELECTORS : List.of());
        for (Player player : Bukkit.getOnlinePlayers()) {
            names.add(player.getName());
        }
        return names;
    }

    public ArgumentType<PlayerProfileListResolver> playerProfiles() {
        return HostArgument.<PlayerProfileListResolver>of("game_profile", reader -> {
            EntitySelector selector = EntitySelector.read(reader, EntitySelector.PLAYERS);
            return source -> profiles(selector, source);
        }).suggestingTo(VanillaArguments::playerNames);
    }

    private static Collection<PlayerProfile> profiles(EntitySelector selector, CommandSourceStack source)
            throws CommandSyntaxException {
        Player online = selector.isSelector() ? null : Bukkit.getPlayerExact(selector.name());
        if (!selector.isSelector() && online == null) {
            PlayerProfile profile = Bukkit.createProfile(selector.name());
            profile.completeFromCache();
            return List.of(profile);
        }
        List<PlayerProfile> profiles = new ArrayList<>();
        for (Player player : selector.players(source)) {
            profiles.add(player.getPlayerProfile());
        }
        if (profiles.isEmpty()) {
            throw EntitySelector.nobody();
        }
        return profiles;
    }

    public ArgumentType<BlockPositionResolver> blockPosition() {
        return HostArgument.of("block_pos", reader -> {
            Coordinates coordinates = Coordinates.read(reader, 3, true, false);
            return source -> {
                Vector at = coordinates.resolve(source.getLocation());
                return Position.block(at.getBlockX(), at.getBlockY(), at.getBlockZ());
            };
        });
    }

    public ArgumentType<FinePositionResolver> finePosition(boolean centreIntegers) {
        return HostArgument.<FinePositionResolver>of("vec3", reader -> {
            Coordinates coordinates = Coordinates.read(reader, 3, false, centreIntegers);
            return source -> {
                Vector at = coordinates.resolve(source.getLocation());
                return Position.fine(at.getX(), at.getY(), at.getZ());
            };
        }).option(centreIntegers ? CENTRED : "");
    }

    public ArgumentType<ColumnBlockPositionResolver> columnBlockPosition() {
        return HostArgument.of("column_pos", reader -> {
            Coordinates coordinates = Coordinates.read(reader, 2, true, false);
            return source -> {
                Location base = source.getLocation();
                return new BlockColumn(Location.locToBlock(coordinates.at(0, base.getX())),
                        Location.locToBlock(coordinates.at(1, base.getZ())));
            };
        });
    }

    public record BlockColumn(int blockX, int blockZ) implements ColumnBlockPosition {}

    public ArgumentType<ColumnFinePositionResolver> columnFinePosition(boolean centreIntegers) {
        return HostArgument.<ColumnFinePositionResolver>of("vec2", reader -> {
            Coordinates coordinates = Coordinates.read(reader, 2, false, centreIntegers);
            return source -> {
                Location base = source.getLocation();
                return new FineColumn(coordinates.at(0, base.getX()), coordinates.at(1, base.getZ()));
            };
        }).option(centreIntegers ? CENTRED : "");
    }

    public record FineColumn(double x, double z) implements ColumnFinePosition {}

    public ArgumentType<RotationResolver> rotation() {
        return HostArgument.of("rotation", reader -> {
            Coordinates coordinates = Coordinates.read(reader, 2, false, false);
            return source -> {
                Location base = source.getLocation();
                return Rotation.rotation(
                        (float) coordinates.at(0, base.getYaw()), (float) coordinates.at(1, base.getPitch()));
            };
        });
    }

    public ArgumentType<AngleResolver> angle() {
        return HostArgument.of("angle", reader -> {
            Coordinates coordinates = Coordinates.read(reader, 1, false, false);
            return source -> Location.normalizeYaw((float) coordinates.at(0, source.getLocation().getYaw()));
        });
    }

    public ArgumentType<AxisSet> axes() {
        return HostArgument.of("swizzle", reader -> {
            EnumSet<Axis> axes = EnumSet.noneOf(Axis.class);
            for (char axis : HostArgument.word(reader).toCharArray()) {
                if (!axes.add(Axis.valueOf(String.valueOf(axis).toUpperCase(Locale.ROOT)))) {
                    throw HostArgument.error(reader, "arguments.swizzle.invalid");
                }
            }
            return new Axes(axes);
        });
    }

    public static final class Axes extends AbstractSet<Axis> implements AxisSet {
        private final EnumSet<Axis> axes;

        Axes(EnumSet<Axis> axes) {
            this.axes = axes;
        }

        @Override
        public Iterator<Axis> iterator() {
            return axes.iterator();
        }

        @Override
        public int size() {
            return axes.size();
        }
    }

    public ArgumentType<BlockState> blockState() {
        return HostArgument.of("block_state",
                reader -> Bukkit.createBlockData(HostArgument.structure(reader)).createBlockState());
    }

    public ArgumentType<BlockInWorldPredicate> blockInWorldPredicate() {
        return HostArgument.of("block_predicate", reader -> {
            String text = HostArgument.structure(reader);
            if (text.startsWith("#")) {
                Tag<Material> tag = Bukkit.getTag(
                        Tag.REGISTRY_BLOCKS, key(reader, text.substring(1)), Material.class);
                if (tag == null) {
                    throw HostArgument.error(reader, "arguments.block.tag.unknown", Component.text(text));
                }
                return (Loaded) block -> tag.isTagged(block.getType());
            }
            BlockData wanted = Bukkit.createBlockData(text);
            return (Loaded) block -> block.getBlockData().matches(wanted);
        });
    }

    /** Answers for a chunk that is not loaded without loading it, unless the caller asks for that. */
    @FunctionalInterface
    private interface Loaded extends BlockInWorldPredicate {
        boolean matches(Block block);

        @Override
        default Result testBlock(Block block, boolean loadChunk) {
            if (!loadChunk && !block.getWorld().isChunkLoaded(block.getX() >> 4, block.getZ() >> 4)) {
                return Result.UNLOADED_CHUNK;
            }
            return matches(block) ? Result.TRUE : Result.FALSE;
        }
    }

    public ArgumentType<ItemStack> itemStack() {
        return HostArgument.of("item_stack",
                reader -> Bukkit.getItemFactory().createItemStack(HostArgument.structure(reader)));
    }

    public ArgumentType<ItemStackPredicate> itemStackPredicate() {
        return HostArgument.of("item_predicate", reader -> {
            String text = HostArgument.structure(reader);
            if (text.equals("*")) {
                return item -> !item.isEmpty();
            }
            if (text.startsWith("#")) {
                Tag<Material> tag = Bukkit.getTag(
                        Tag.REGISTRY_ITEMS, key(reader, text.substring(1)), Material.class);
                if (tag == null) {
                    throw HostArgument.error(reader, "arguments.item.tag.unknown", Component.text(text));
                }
                return item -> tag.isTagged(item.getType());
            }
            ItemStack wanted = Bukkit.getItemFactory().createItemStack(text);
            return text.indexOf('[') < 0 ? item -> item.getType() == wanted.getType() : wanted::isSimilar;
        });
    }

    public ArgumentType<NamedTextColor> namedColor() {
        return HostArgument.<NamedTextColor>of("team_color", reader -> {
            String name = HostArgument.word(reader);
            return known(NamedTextColor.NAMES.value(name), reader, "argument.color.invalid", name);
        }).suggesting(NamedTextColor.NAMES::keys);
    }

    public ArgumentType<TextColor> hexColor() {
        return HostArgument.of("hex_color", reader -> {
            String digits = HostArgument.word(reader);
            if (!HEX_COLOR.matcher(digits).matches()) {
                throw HostArgument.error(reader, "argument.hexcolor.invalid", Component.text(digits));
            }
            return TextColor.fromCSSHexString("#" + digits);
        });
    }

    public ArgumentType<Component> component() {
        return HostArgument.of("component", reader ->
                GsonComponentSerializer.gson().deserializeFromTree(json(reader)));
    }

    private static JsonElement json(StringReader reader) {
        return JsonParser.parseString(HostArgument.structure(reader));
    }

    public ArgumentType<Style> style() {
        return HostArgument.of("style", reader ->
                GsonComponentSerializer.gson().serializer().fromJson(json(reader), Style.class));
    }

    public ArgumentType<SignedMessageResolver> signedMessage() {
        return HostArgument.of("message", reader -> {
            String text = reader.getRemaining();
            reader.setCursor(reader.getTotalLength());
            return new TypedMessage(text);
        });
    }

    public record TypedMessage(String content) implements SignedMessageResolver {
        @Override
        public CompletableFuture<SignedMessage> resolveSignedMessage(
                String argument, CommandContext<CommandSourceStack> context) {
            SignedMessage signed = context.getSource().getSender() instanceof HostPlayer player ? player.signed(content) : null;
            return CompletableFuture.completedFuture(signed != null ? signed : SignedMessage.system(content, Component.text(content)));
        }
    }

    public ArgumentType<DisplaySlot> scoreboardDisplaySlot() {
        return HostArgument.<DisplaySlot>of("scoreboard_slot", reader -> {
            String id = HostArgument.word(reader);
            return known(DisplaySlot.NAMES.value(id), reader, "argument.scoreboardDisplaySlot.invalid", id);
        }).suggesting(DisplaySlot.NAMES::keys);
    }

    public ArgumentType<NamespacedKey> namespacedKey() {
        return HostArgument.of("resource_location", VanillaArguments::key);
    }

    public ArgumentType<Key> key() {
        return HostArgument.of("resource_location", VanillaArguments::key);
    }

    private static NamespacedKey key(StringReader reader) throws CommandSyntaxException {
        return key(reader, HostArgument.word(reader));
    }

    private static NamespacedKey key(StringReader reader, String text) throws CommandSyntaxException {
        return known(NamespacedKey.fromString(text), reader, "argument.id.invalid", text);
    }

    private static <T> T known(T value, StringReader reader, String error, String text) throws CommandSyntaxException {
        if (value == null) {
            throw HostArgument.error(reader, error, Component.text(text));
        }
        return value;
    }

    public record Integers(Range<Integer> range) implements IntegerRangeProvider {}

    public record Doubles(Range<Double> range) implements DoubleRangeProvider {}

    public ArgumentType<IntegerRangeProvider> integerRange() {
        return HostArgument.of("int_range", reader -> new Integers(Ranges.integers(HostArgument.word(reader))));
    }

    public ArgumentType<DoubleRangeProvider> doubleRange() {
        return HostArgument.of("float_range", reader -> new Doubles(Ranges.doubles(HostArgument.word(reader))));
    }

    public ArgumentType<World> world() {
        return HostArgument.<World>of("dimension", reader -> {
            NamespacedKey key = key(reader);
            return known(Bukkit.getWorld((Key) key), reader, "argument.dimension.invalid", key.asString());
        }).suggesting(() -> Bukkit.getWorlds().stream().map(world -> world.getKey().asString()).toList());
    }

    public ArgumentType<GameMode> gameMode() {
        return constants("gamemode", GameMode.values(), "argument.gamemode.invalid");
    }

    public ArgumentType<HeightMap> heightMap() {
        return constants("heightmap", HeightMap.values(), "argument.enum.invalid");
    }

    public ArgumentType<LookAnchor> entityAnchor() {
        return constants("entity_anchor", LookAnchor.values(), "argument.anchor.invalid");
    }

    public ArgumentType<Mirror> templateMirror() {
        return constants("template_mirror", Mirror.values(), "argument.enum.invalid");
    }

    private static <E extends Enum<E>> ArgumentType<E> constants(String parser, E[] values, String error) {
        return HostArgument.<E>of(parser, reader -> {
            String name = HostArgument.word(reader);
            E match = null;
            for (E value : values) {
                match = value.name().equalsIgnoreCase(name) ? value : match;
            }
            return known(match, reader, error, name);
        }).suggesting(() -> Arrays.stream(values).map(value -> value.name().toLowerCase(Locale.ROOT)).toList());
    }

    public ArgumentType<StructureRotation> templateRotation() {
        return HostArgument.<StructureRotation>of("template_rotation", reader -> {
            String name = HostArgument.word(reader);
            return known(ROTATIONS.get(name), reader, "argument.enum.invalid", name);
        }).suggesting(ROTATIONS::keySet);
    }

    public ArgumentType<UUID> uuid() {
        return HostArgument.of("uuid", reader -> UUID.fromString(HostArgument.word(reader)));
    }

    public ArgumentType<Criteria> objectiveCriteria() {
        return HostArgument.of("objective_criteria",
                reader -> Bukkit.getScoreboardCriteria(HostArgument.word(reader)));
    }

    /** A number with an optional unit, in ticks. */
    public ArgumentType<Integer> time(int minimum) {
        return HostArgument.<Integer>of("time", reader -> {
            float amount = reader.readFloat();
            String unit = HostArgument.word(reader);
            Integer factor = unit.isEmpty() ? Integer.valueOf(1) : unit.length() == 1 ? TICKS.get(unit.charAt(0)) : null;
            int ticks = Math.round(amount * known(factor, reader, "argument.time.invalid_unit", unit));
            if (ticks < minimum) {
                throw HostArgument.error(reader, "argument.time.tick_count_too_low",
                        Component.text(minimum), Component.text(ticks));
            }
            return ticks;
        }).atLeast(minimum);
    }

    public ArgumentType<String> pattern(Pattern pattern, Component error) {
        return HostArgument.<String>of("pattern", reader -> {
            String text = HostArgument.word(reader);
            if (!pattern.matcher(text).matches()) {
                throw HostArgument.error(reader, error == null ? Component.text("Invalid value " + text) : error);
            }
            return text;
        }).option(pattern.pattern());
    }

    public <T> ArgumentType<TypedKey<T>> resourceKey(RegistryKey<T> registry) {
        return HostArgument.of("resource_location", reader -> TypedKey.create(registry, key(reader)));
    }

    public <T extends Keyed> ArgumentType<T> resource(RegistryKey<T> registry) {
        return HostArgument.<T>of("resource", reader -> {
            NamespacedKey key = key(reader);
            Registry<T> values = RegistryAccess.registryAccess().getRegistry(registry);
            return known(values.get(key), reader, "argument.resource.not_found", key.asString());
        }).option(registry.key().asString()).suggesting(() ->
                RegistryAccess.registryAccess().getRegistry(registry).keyStream().map(NamespacedKey::asString).toList());
    }
}
