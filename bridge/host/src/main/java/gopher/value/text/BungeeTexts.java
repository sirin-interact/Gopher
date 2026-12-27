package gopher.value.text;

import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.gson.GsonComponentSerializer;
import net.kyori.adventure.text.serializer.json.JSONOptions;
import net.md_5.bungee.api.chat.BaseComponent;
import net.md_5.bungee.chat.ComponentSerializer;

/** Conversion to and from the components of the old BungeeCord chat API, which only knows the JSON of 1.21.1. */
public final class BungeeTexts {
    private static final int DATA_VERSION = 3955;
    private static final GsonComponentSerializer JSON = GsonComponentSerializer.builder()
            .options(JSONOptions.byDataVersion().at(DATA_VERSION)).build();

    private BungeeTexts() {}

    public static BaseComponent[] toBungee(Component text) {
        return ComponentSerializer.parse(JSON.serialize(text));
    }

    public static Component fromBungee(BaseComponent[] text) {
        return JSON.deserialize(ComponentSerializer.toString(text));
    }
}
