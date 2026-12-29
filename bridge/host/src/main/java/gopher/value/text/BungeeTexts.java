package gopher.value.text;

import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.gson.GsonComponentSerializer;
import net.kyori.adventure.text.serializer.json.JSONOptions;
import net.md_5.bungee.api.chat.BaseComponent;
import net.md_5.bungee.chat.ChatVersion;
import net.md_5.bungee.chat.ComponentSerializer;
import net.md_5.bungee.chat.VersionedComponentSerializer;

/**
 * Conversion to and from the components of the old BungeeCord chat API. It reads the JSON of 1.21.1 and writes that of
 * 1.21.5, like a real server: some plugins teach the writer of that version components of their own.
 */
public final class BungeeTexts {
    private static final GsonComponentSerializer INTO = json(3955);
    private static final GsonComponentSerializer FROM = json(4325);

    private BungeeTexts() {}

    private static GsonComponentSerializer json(int dataVersion) {
        return GsonComponentSerializer.builder().options(JSONOptions.byDataVersion().at(dataVersion)).build();
    }

    public static BaseComponent[] toBungee(Component text) {
        return ComponentSerializer.parse(INTO.serialize(text));
    }

    public static Component fromBungee(BaseComponent[] text) {
        return FROM.deserialize(VersionedComponentSerializer.forVersion(ChatVersion.V1_21_5).toString(text));
    }
}
