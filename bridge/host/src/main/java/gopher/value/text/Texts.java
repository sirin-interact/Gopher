package gopher.value.text;

import com.google.gson.JsonElement;
import com.google.gson.JsonNull;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtException;
import gopher.value.nbt.NbtJson;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import gopher.value.nbt.Snbt;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import net.kyori.adventure.audience.Audience;
import net.kyori.adventure.identity.Identity;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.nbt.api.BinaryTagHolder;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.TextComponent;
import net.kyori.adventure.text.TranslatableComponent;
import net.kyori.adventure.text.TranslationArgument;
import net.kyori.adventure.text.event.DataComponentValue;
import net.kyori.adventure.text.event.DataComponentValueConverterRegistry;
import net.kyori.adventure.text.event.DataComponentValueConverterRegistry.Conversion;
import net.kyori.adventure.text.event.HoverEvent;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.text.format.ShadowColor;
import net.kyori.adventure.text.format.Style;
import net.kyori.adventure.text.format.TextColor;
import net.kyori.adventure.text.format.TextDecoration;
import net.kyori.adventure.text.serializer.gson.GsonComponentSerializer;
import net.kyori.adventure.text.serializer.gson.GsonDataComponentValue;
import net.kyori.adventure.translation.GlobalTranslator;

/** Conversion between components and the form they have in NBT, on disk as well as on the bridge. */
public final class Texts {
    private static final Set<String> STYLE_KEYS = Set.of("color", "shadow_color", "bold", "italic", "underlined",
            "strikethrough", "obfuscated", "font", "insertion", "click_event", "hover_event", "extra");
    private static final String CLICK = "click_event";
    private static final String HOVER = "hover_event";
    private static final String SHOW_ITEM = "show_item";
    private static final GsonComponentSerializer JSON = GsonComponentSerializer.gson();

    private Texts() {}

    public static byte[] toBytes(Component component) {
        return NbtWriter.network(toNbt(component));
    }

    /** Plugins that bring translations along leave it to the server to put them in, in the language of whoever reads the text. */
    public static byte[] toBytes(Component text, Audience reader) {
        boolean translates = GlobalTranslator.translator().sources().iterator().hasNext();
        return toBytes(translates ? GlobalTranslator.render(text, reader.getOrDefault(Identity.LOCALE, Locale.US)) : text);
    }

    public static Component fromBytes(byte[] network) {
        return fromNbt(NbtReader.network(network));
    }

    /** Addresses in it become links. */
    public static Component fromLegacy(String text) {
        return LegacyText.parse(text);
    }

    /** Messages of several lines arrive as several messages. */
    public static List<Component> linesOfLegacy(String text) {
        return LegacyText.lines(text);
    }

    /** For names, titles and the like, which have a single line. */
    public static Component lineOfLegacy(String text) {
        return LegacyText.lines(text).getFirst();
    }

    /** For what nobody can click on. */
    public static Component fromPlainLegacy(String text) {
        return LegacyText.parse(text, false);
    }

    public static String toLegacy(Component component) {
        return LegacyText.print(component);
    }

    public static Object toNbt(Component component) {
        List<Component> children = component.children();
        Style style = component.style();
        if (component instanceof TextComponent text && children.isEmpty() && style.isEmpty()) {
            return text.content();
        }
        Compound.Builder result = Compound.builder();
        writeContent(component, result);
        writeStyle(style, result);
        if (!children.isEmpty()) {
            result.put("extra", children.stream().map(Texts::toNbt).toList());
        }
        return result.build();
    }

    private static void writeContent(Component component, Compound.Builder result) {
        switch (component) {
            case TextComponent text -> result.put("text", text.content());
            case TranslatableComponent translatable -> {
                result.put("translate", translatable.key()).put("fallback", translatable.fallback());
                if (!translatable.arguments().isEmpty()) {
                    result.put("with", translatable.arguments().stream().map(Texts::writeArgument).toList());
                }
            }
            default -> {
                Component bare = component.children(List.of()).style(Style.empty());
                result.putAll((Compound) NbtJson.fromJson(JSON.serializeToTree(bare)));
            }
        }
    }

    private static Object writeArgument(TranslationArgument argument) {
        return switch (argument.value()) {
            case Component component -> toNbt(component);
            case Boolean flag -> Nbt.flag(flag);
            case Byte number -> number.intValue();
            case Number number when isNbtNumber(number) -> number;
            case Object other -> other.toString();
        };
    }

    private static boolean isNbtNumber(Number number) {
        return number instanceof Integer || number instanceof Long || number instanceof Double
                || number instanceof Float || number instanceof Short;
    }

    private static void writeStyle(Style style, Compound.Builder result) {
        if (style.isEmpty()) {
            return;
        }
        if (style.color() != null) {
            result.put("color", colorName(style.color()));
        }
        if (style.shadowColor() != null) {
            result.put("shadow_color", style.shadowColor().value());
        }
        for (Map.Entry<TextDecoration, TextDecoration.State> entry : style.decorations().entrySet()) {
            if (entry.getValue() != TextDecoration.State.NOT_SET) {
                result.put(entry.getKey().toString(), entry.getValue() == TextDecoration.State.TRUE);
            }
        }
        if (style.font() != null) {
            result.put("font", style.font().asString());
        }
        result.put("insertion", style.insertion());
        if (style.clickEvent() != null) {
            result.put(CLICK, event(Style.style().clickEvent(style.clickEvent()).build(), CLICK));
        }
        if (style.hoverEvent() != null) {
            result.put(HOVER, style.hoverEvent().value() instanceof HoverEvent.ShowItem item
                    ? writeItem(item) : event(Style.style().hoverEvent(style.hoverEvent()).build(), HOVER));
        }
    }

    private static String colorName(TextColor color) {
        return color instanceof NamedTextColor ? color.toString() : '#' + LegacyText.hex(color);
    }

    private static Object event(Style style, String key) {
        JsonElement tree = JSON.serializeToTree(Component.text("", style));
        return NbtJson.fromJson(tree.getAsJsonObject().get(key));
    }

    /** The shown item in the form that other values contain. */
    public static Compound template(HoverEvent.ShowItem item) {
        return writeItem(item).without("action");
    }

    private static Compound writeItem(HoverEvent.ShowItem item) {
        Compound.Builder components = Compound.builder();
        item.dataComponents().forEach((key, value) -> {
            switch (value) {
                case DataComponentValue.Removed ignored -> components.put("!" + key.asString(), Compound.EMPTY);
                case StoredValue stored -> components.put(key.asString(), stored.value());
                case DataComponentValue.TagSerializable tag ->
                        components.put(key.asString(), Snbt.parse(tag.asBinaryTag().string()));
                case GsonDataComponentValue json -> components.put(key.asString(), NbtJson.fromJson(json.element()));
                default -> throw new IllegalArgumentException("component " + key + " has no form that can be shown");
            }
        });
        Compound all = components.build();
        return Compound.builder().put("action", SHOW_ITEM).put("id", item.item().asString())
                .put("count", item.count() == 1 ? null : item.count())
                .put("components", all.isEmpty() ? null : all).build();
    }

    public static Component fromNbt(Object value) {
        if (value instanceof String text) {
            return Component.text(text);
        }
        List<Object> parts = Nbt.elements(value);
        if (parts != null) {
            List<Component> components = parts.stream().map(Texts::fromNbt).toList();
            return components.isEmpty() ? Component.empty()
                    : components.getFirst().append(components.subList(1, components.size()));
        }
        if (!(value instanceof Compound compound)) {
            throw new NbtException("expected text, got " + value);
        }
        Component content = readContent(compound).style(readStyle(compound));
        List<Object> extra = compound.list("extra");
        return extra.isEmpty() ? content : content.children(extra.stream().map(Texts::fromNbt).toList());
    }

    private static Component readContent(Compound compound) {
        if (compound.string("text") instanceof String text) {
            return Component.text(text);
        }
        if (compound.string("translate") instanceof String key) {
            return Component.translatable().key(key).fallback(compound.string("fallback"))
                    .arguments(compound.list("with").stream().map(Texts::readArgument).toList()).asComponent();
        }
        Map<String, Object> content = new LinkedHashMap<>(compound.entries());
        content.keySet().removeAll(STYLE_KEYS);
        return JSON.deserializeFromTree(NbtJson.toJson(Compound.owning(content), true));
    }

    private static TranslationArgument readArgument(Object value) {
        return switch (value) {
            case Byte flag -> TranslationArgument.bool(flag != 0);
            case Number number -> TranslationArgument.numeric(number);
            default -> TranslationArgument.component(fromNbt(value));
        };
    }

    private static Style readStyle(Compound compound) {
        Style.Builder style = Style.style();
        if (compound.string("color") instanceof String color) {
            style.color(color.startsWith("#") ? TextColor.fromHexString(color) : NamedTextColor.NAMES.value(color));
        }
        if (compound.get("shadow_color") instanceof Number shadow) {
            style.shadowColor(ShadowColor.shadowColor(shadow.intValue()));
        }
        for (TextDecoration format : TextDecoration.values()) {
            if (compound.has(format.toString())) {
                style.decoration(format, compound.flag(format.toString(), false));
            }
        }
        if (compound.string("font") instanceof String font) {
            style.font(Key.key(font));
        }
        style.insertion(compound.string("insertion"));
        readEvent(compound, CLICK, style);
        Compound hover = compound.compound(HOVER);
        if (hover != null && SHOW_ITEM.equals(hover.string("action"))) {
            style.hoverEvent(readItem(hover));
        } else {
            readEvent(compound, HOVER, style);
        }
        return style.build();
    }

    private static void readEvent(Compound compound, String key, Style.Builder style) {
        Compound event = compound.compound(key);
        if (event != null) {
            Compound carrier = Compound.builder().put("text", "").put(key, event).build();
            Style read = JSON.deserializeFromTree(NbtJson.toJson(carrier, true)).style();
            style.merge(read, Style.Merge.EVENTS);
        }
    }

    private static HoverEvent<HoverEvent.ShowItem> readItem(Compound event) {
        Map<Key, DataComponentValue> components = new LinkedHashMap<>();
        if (event.compound("components") instanceof Compound stored) {
            stored.forEach((key, value) -> {
                boolean removed = key.startsWith("!");
                components.put(Key.key(removed ? key.substring(1) : key),
                        removed ? DataComponentValue.removed() : new StoredValue(value));
            });
        }
        return HoverEvent.showItem(Key.key(event.string("id")), event.integer("count", 1), components);
    }

    /** The components of a stack for a hover event. */
    public static Map<Key, DataComponentValue> shownComponents(Compound patch) {
        return readItem(Compound.builder().put("id", "minecraft:air").put("components", patch).build())
                .value().dataComponents();
    }

    /** Keeps the kinds of numbers that JSON would lose. */
    public record StoredValue(Object value) implements DataComponentValue.TagSerializable {
        @Override
        public BinaryTagHolder asBinaryTag() {
            return BinaryTagHolder.binaryTagHolder(Snbt.print(value));
        }
    }

    /** Lets the JSON serializer print shown items. It replaces the provider that comes with the serializer. */
    public abstract static class Conversions implements DataComponentValueConverterRegistry.Provider {
        public static final String SERVICE =
                "net.kyori.adventure.text.event.DataComponentValueConverterRegistry$Provider";

        @Override
        public Key id() {
            return Key.key("gopher", "values");
        }

        @Override
        public Iterable<Conversion<?, ?>> conversions() {
            return List.of(
                    Conversion.convert(DataComponentValue.Removed.class, GsonDataComponentValue.class,
                            (key, removed) -> GsonDataComponentValue.gsonDataComponentValue(JsonNull.INSTANCE)),
                    Conversion.convert(DataComponentValue.TagSerializable.class, GsonDataComponentValue.class,
                            (key, tag) -> GsonDataComponentValue.gsonDataComponentValue(
                                    NbtJson.toJson(Snbt.parse(tag.asBinaryTag().string())))));
        }
    }

    public static List<Component> all(List<?> texts) {
        List<Component> result = new ArrayList<>(texts.size());
        texts.forEach(text -> result.add(fromNbt(text)));
        return result;
    }
}
