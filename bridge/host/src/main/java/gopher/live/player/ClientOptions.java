package gopher.live.player;

import com.destroystokyo.paper.ClientOption;
import gopher.value.HostSkinParts;
import gopher.value.nbt.Compound;
import org.bukkit.inventory.MainHand;

/** The settings of a client in the form in which plugins ask for one of them. */
final class ClientOptions {
    private static final ClientOption.ChatVisibility[] CHAT = {ClientOption.ChatVisibility.FULL,
        ClientOption.ChatVisibility.SYSTEM, ClientOption.ChatVisibility.HIDDEN};

    private ClientOptions() {}

    /** What the core does not tell has the value that a new client begins with. */
    static <T> T find(ClientOption<T> wanted, String locale, MainHand hand, int view, Compound client) {
        Object value;
        if (wanted == ClientOption.LOCALE) {
            value = locale;
        } else if (wanted == ClientOption.MAIN_HAND) {
            value = hand;
        } else if (wanted == ClientOption.VIEW_DISTANCE) {
            value = view;
        } else if (wanted == ClientOption.CHAT_VISIBILITY) {
            value = CHAT[client.integer("chat", 0) % CHAT.length];
        } else if (wanted == ClientOption.PARTICLE_VISIBILITY) {
            value = ClientOption.ParticleVisibility.values()[client.integer("particles", 0) % 3];
        } else if (wanted == ClientOption.SKIN_PARTS) {
            value = HostSkinParts.of(client.integer("skin", HostSkinParts.ALL));
        } else if (wanted == ClientOption.TEXT_FILTERING_ENABLED) {
            value = client.flag("filter", false);
        } else if (wanted == ClientOption.ALLOW_SERVER_LISTINGS) {
            value = client.flag("listed", true);
        } else if (wanted == ClientOption.CHAT_COLORS_ENABLED) {
            value = client.flag("colors", true);
        } else {
            throw new UnsupportedOperationException("the server does not know this setting of a client");
        }
        return wanted.getType().cast(value);
    }
}
