package gopher.nms;

import gopher.value.text.Texts;
import java.lang.reflect.Array;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.gson.GsonComponentSerializer;

/** Behind CraftChatMessage, which turns old formatted text and JSON into the texts of the game. */
public final class ChatTexts {
    private ChatTexts() {}

    /** One text per line. */
    public static Object[] lines(String text) {
        String[] lines = text == null ? new String[] {""} : text.split("\n", -1);
        Object[] result = (Object[]) Array.newInstance(Official.type("network.chat.Component"), lines.length);
        for (int i = 0; i < lines.length; i++) {
            result[i] = one(lines[i]);
        }
        return result;
    }

    public static Object one(String text) {
        return Bridges.toOfficial(Texts.fromLegacy(text == null ? "" : text));
    }

    public static Object orNull(String text) {
        return text == null || text.isEmpty() ? null : one(text);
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

    public static String toJson(Object text) {
        Component component = Bridges.fromOfficialText(text);
        return GsonComponentSerializer.gson().serialize(component);
    }
}
