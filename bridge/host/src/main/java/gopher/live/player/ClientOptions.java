package gopher.live.player;

import com.destroystokyo.paper.ClientOption;
import com.destroystokyo.paper.ClientOption.ChatVisibility;
import com.destroystokyo.paper.ClientOption.ParticleVisibility;
import gopher.gen.ClientSettings;
import gopher.value.HostSkinParts;
import gopher.value.nbt.Compound;
import java.util.HashMap;
import java.util.Map;
import org.bukkit.inventory.MainHand;

/** The settings of a client in the form in which plugins ask for them. */
public final class ClientOptions {
    private static final ChatVisibility[] CHATS = {ChatVisibility.FULL, ChatVisibility.SYSTEM, ChatVisibility.HIDDEN};
    private static final ParticleVisibility[] PARTICLES =
            {ParticleVisibility.ALL, ParticleVisibility.DECREASED, ParticleVisibility.MINIMAL};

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
        all.put(ClientOption.LOCALE, now.locale());
        all.put(ClientOption.VIEW_DISTANCE, now.distance());
        all.put(ClientOption.CHAT_VISIBILITY, named(CHATS, now.chat(), ChatVisibility.UNKNOWN));
        all.put(ClientOption.CHAT_COLORS_ENABLED, now.colors());
        all.put(ClientOption.SKIN_PARTS, HostSkinParts.of(now.skin()));
        all.put(ClientOption.MAIN_HAND, now.left() ? MainHand.LEFT : MainHand.RIGHT);
        all.put(ClientOption.TEXT_FILTERING_ENABLED, now.filter());
        all.put(ClientOption.ALLOW_SERVER_LISTINGS, now.listed());
        all.put(ClientOption.PARTICLE_VISIBILITY, named(PARTICLES, now.particles(), ParticleVisibility.ALL));
        return all;
    }

    static <T> T find(ClientOption<T> wanted, ClientSettings now) {
        Object value = all(now).get(wanted);
        if (value == null) {
            throw new UnsupportedOperationException("the server does not know this setting of a client");
        }
        return wanted.getType().cast(value);
    }
}
