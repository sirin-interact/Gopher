package gopher.live.player;

import com.destroystokyo.paper.ClientOption;
import org.bukkit.inventory.MainHand;

/** The settings of a client in the form in which plugins ask for one of them. */
final class ClientOptions {
    private ClientOptions() {}

    /** What the core does not tell has the value that a new client begins with. */
    static <T> T find(ClientOption<T> wanted, String locale, MainHand hand, int view) {
        Object value;
        if (wanted == ClientOption.LOCALE) {
            value = locale;
        } else if (wanted == ClientOption.MAIN_HAND) {
            value = hand;
        } else if (wanted == ClientOption.VIEW_DISTANCE) {
            value = view;
        } else if (wanted == ClientOption.CHAT_VISIBILITY) {
            value = ClientOption.ChatVisibility.FULL;
        } else if (wanted == ClientOption.PARTICLE_VISIBILITY) {
            value = ClientOption.ParticleVisibility.ALL;
        } else if (wanted.getType() == Boolean.class) {
            value = wanted != ClientOption.TEXT_FILTERING_ENABLED;
        } else {
            throw new UnsupportedOperationException("the server does not know this setting of a client");
        }
        return wanted.getType().cast(value);
    }
}
