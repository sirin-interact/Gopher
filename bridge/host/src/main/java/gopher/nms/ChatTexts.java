package gopher.nms;

import gopher.value.text.Texts;
import java.lang.reflect.Array;
import java.util.List;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.gson.GsonComponentSerializer;
import org.bukkit.ChatColor;

/** Behind CraftChatMessage, which turns old formatted text and JSON into the texts of the game. */
public final class ChatTexts {
    private ChatTexts() {}

    /** One text per line. */
    public static Object[] lines(String text) {
        return lines(text, false);
    }

    public static Object[] lines(String text, boolean together) {
        String known = text == null ? "" : text;
        List<Component> lines = together ? List.of(Texts.fromLegacy(known)) : Texts.linesOfLegacy(known);
        return lines.stream().map(Bridges::toOfficial)
                .toArray(length -> (Object[]) Array.newInstance(Official.type("network.chat.Component"), length));
    }

    public static Object one(String text) {
        return Bridges.toOfficial(Texts.lineOfLegacy(text == null ? "" : text));
    }

    /** The first line, or all of them in one text. */
    public static Object one(String text, boolean together) {
        return lines(text, together)[0];
    }

    public static Object orNull(String text) {
        return text == null || text.isEmpty() ? null : one(text);
    }

    public static Object orNull(String text, boolean together) {
        return text == null || text.isEmpty() ? null : one(text, together);
    }

    public static String legacy(Object text) {
        return text == null ? "" : Texts.toLegacy(Bridges.fromOfficialText(text));
    }

    public static Object fromJson(String json) {
        return Bridges.toOfficial(GsonComponentSerializer.gson().deserialize(json));
    }

    public static Object fromJsonOrNull(String json) {
        try {
            return json == null ? null : fromJson(json);
        } catch (RuntimeException notJson) {
            return null;
        }
    }

    public static Object fromJsonOrText(String text) {
        return fromJsonOrText(text, false);
    }

    public static Object fromJsonOrText(String text, boolean together) {
        Object json = fromJsonOrNull(text);
        return json == null ? orNull(text, together) : json;
    }

    public static String toJsonOrNull(Object text) {
        return text == null ? null : toJson(text);
    }

    public static Object color(ChatColor color) {
        return Official.callStatic(Official.type("ChatFormatting"), "getByCode", color.getChar());
    }

    public static ChatColor color(Object format) {
        return ChatColor.getByChar(String.valueOf(format).charAt(1));
    }

    public static String toJson(Object text) {
        Component component = Bridges.fromOfficialText(text);
        return GsonComponentSerializer.gson().serialize(component);
    }
}
