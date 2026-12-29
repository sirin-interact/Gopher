package gopher.live.player;

import com.destroystokyo.paper.ClientOption;
import com.destroystokyo.paper.SkinParts;
import gopher.value.nbt.Compound;
import org.bukkit.inventory.MainHand;

/** The settings of a client in the form in which plugins ask for one of them. */
final class ClientOptions {
    private static final int EVERY_PART = 0x7F;

    private ClientOptions() {}

    /** What the core does not tell has the value that a new client begins with. */
    static <T> T find(ClientOption<T> wanted, String locale, MainHand hand, int view, Compound told) {
        Object value;
        if (wanted == ClientOption.LOCALE) {
            value = locale;
        } else if (wanted == ClientOption.MAIN_HAND) {
            value = hand;
        } else if (wanted == ClientOption.VIEW_DISTANCE) {
            value = view;
        } else if (wanted == ClientOption.CHAT_VISIBILITY) {
            value = ClientOption.ChatVisibility.values()[told.integer("chat", 0)];
        } else if (wanted == ClientOption.PARTICLE_VISIBILITY) {
            value = ClientOption.ParticleVisibility.values()[told.integer("particles", 0)];
        } else if (wanted == ClientOption.CHAT_COLORS_ENABLED) {
            value = told.flag("colors", true);
        } else if (wanted == ClientOption.ALLOW_SERVER_LISTINGS) {
            value = told.flag("listed", true);
        } else if (wanted == ClientOption.TEXT_FILTERING_ENABLED) {
            value = told.flag("filtered", false);
        } else if (wanted == ClientOption.SKIN_PARTS) {
            value = new Parts(told.integer("parts", EVERY_PART));
        } else {
            throw new UnsupportedOperationException("the server does not know this setting of a client");
        }
        return wanted.getType().cast(value);
    }

    /** The parts of a skin as bits: cape, jacket, left and right sleeve, left and right leg, hat. */
    private record Parts(int raw) implements SkinParts {
        private boolean has(int bit) {
            return (raw & 1 << bit) != 0;
        }

        @Override
        public boolean hasCapeEnabled() {
            return has(0);
        }

        @Override
        public boolean hasJacketEnabled() {
            return has(1);
        }

        @Override
        public boolean hasLeftSleeveEnabled() {
            return has(2);
        }

        @Override
        public boolean hasRightSleeveEnabled() {
            return has(3);
        }

        @Override
        public boolean hasLeftPantsEnabled() {
            return has(4);
        }

        @Override
        public boolean hasRightPantsEnabled() {
            return has(5);
        }

        @Override
        public boolean hasHatsEnabled() {
            return has(6);
        }

        @Override
        public int getRaw() {
            return raw;
        }

        @Override
        public Mutable mutableCopy() {
            Mutable copy = SkinParts.allParts();
            copy.setCapeEnabled(hasCapeEnabled());
            copy.setJacketEnabled(hasJacketEnabled());
            copy.setLeftSleeveEnabled(hasLeftSleeveEnabled());
            copy.setRightSleeveEnabled(hasRightSleeveEnabled());
            copy.setLeftPantsEnabled(hasLeftPantsEnabled());
            copy.setRightPantsEnabled(hasRightPantsEnabled());
            copy.setHatsEnabled(hasHatsEnabled());
            return copy;
        }
    }
}
