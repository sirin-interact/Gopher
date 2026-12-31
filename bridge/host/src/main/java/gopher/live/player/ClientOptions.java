package gopher.live.player;

import com.destroystokyo.paper.ClientOption;
import com.destroystokyo.paper.ClientOption.ChatVisibility;
import com.destroystokyo.paper.ClientOption.ParticleVisibility;
import gopher.gen.ClientSettings;
import gopher.value.HostSkinParts;
import gopher.value.nbt.Compound;
import java.util.HashMap;
import java.util.Map;
import java.util.function.Function;
import org.bukkit.inventory.MainHand;

/** The settings of a client in the form in which plugins ask for them. */
public final class ClientOptions {
    private static final ChatVisibility[] CHATS = {ChatVisibility.FULL, ChatVisibility.SYSTEM, ChatVisibility.HIDDEN};
    private static final ParticleVisibility[] PARTICLES =
            {ParticleVisibility.ALL, ParticleVisibility.DECREASED, ParticleVisibility.MINIMAL};

    private static final Map<ClientOption<?>, Function<ClientSettings, Object>> KNOWN = Map.of(
            ClientOption.LOCALE, ClientSettings::locale,
            ClientOption.VIEW_DISTANCE, ClientSettings::distance,
            ClientOption.CHAT_VISIBILITY, now -> named(CHATS, now.chat(), ChatVisibility.UNKNOWN),
            ClientOption.CHAT_COLORS_ENABLED, ClientSettings::colors,
            ClientOption.SKIN_PARTS, now -> HostSkinParts.of(now.skin()),
            ClientOption.MAIN_HAND, now -> now.left() ? MainHand.LEFT : MainHand.RIGHT,
            ClientOption.TEXT_FILTERING_ENABLED, ClientSettings::filter,
            ClientOption.ALLOW_SERVER_LISTINGS, ClientSettings::listed,
            ClientOption.PARTICLE_VISIBILITY, now -> named(PARTICLES, now.particles(), ParticleVisibility.ALL));

    private ClientOptions() {}

    /** What the core does not tell has the value that a new client begins with. */
    static ClientSettings of(String locale, MainHand hand, int view, Compound client) {
        return new ClientSettings(locale, view, client.integer("chat", 0), client.flag("colors", true),
                client.integer("skin", HostSkinParts.ALL), hand == MainHand.LEFT, client.flag("filter", false), client.flag("listed", true),
                client.integer("particles", 0));
    }

    private static <T extends Enum<T>> T named(T[] names, int number, T unknown) {
        return number >= 0 && number < names.length ? names[number] : unknown;
    }

    public static Map<ClientOption<?>, Object> all(ClientSettings now) {
        Map<ClientOption<?>, Object> all = new HashMap<>();
        KNOWN.forEach((option, value) -> all.put(option, value.apply(now)));
        return all;
    }

    static <T> T find(ClientOption<T> wanted, ClientSettings now) {
        Function<ClientSettings, Object> known = wanted == null ? null : KNOWN.get(wanted);
        Object value = known == null ? null : known.apply(now);
        if (value == null) {
            throw new UnsupportedOperationException("the server does not know this setting of a client");
        }
        return wanted.getType().cast(value);
    }
}
