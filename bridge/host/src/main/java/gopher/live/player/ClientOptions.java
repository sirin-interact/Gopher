package gopher.live.player;

import com.destroystokyo.paper.ClientOption;
import com.destroystokyo.paper.ClientOption.ChatVisibility;
import com.destroystokyo.paper.ClientOption.ParticleVisibility;
import gopher.gen.ClientSettings;
import gopher.value.HostSkinParts;
import java.util.HashMap;
import java.util.Map;
import org.bukkit.inventory.MainHand;

/** The settings of a client in the form in which plugins ask for them. */
public final class ClientOptions {
    private static final ChatVisibility[] CHATS = {ChatVisibility.FULL, ChatVisibility.SYSTEM, ChatVisibility.HIDDEN};
    private static final ParticleVisibility[] PARTICLES =
            {ParticleVisibility.ALL, ParticleVisibility.DECREASED, ParticleVisibility.MINIMAL};
    private static final int EVERY_PART = 0x7F;

    private ClientOptions() {}

    /** From the field of the core, or what a new client begins with. */
    static ClientSettings of(String locale, MainHand hand, int view, Object field) {
        if (field instanceof int[] now && now.length >= 8) {
            return new ClientSettings(locale, now[0], now[1], now[2] != 0, now[3], now[4] != 0, now[5] != 0, now[6] != 0, now[7]);
        }
        return new ClientSettings(locale, view, 0, true, EVERY_PART, hand == MainHand.LEFT, false, true, 0);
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
