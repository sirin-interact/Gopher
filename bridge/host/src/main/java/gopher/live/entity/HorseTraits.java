package gopher.live.entity;

import gopher.live.Live;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeInstance;
import org.bukkit.entity.Horse;
import org.bukkit.entity.LivingEntity;
import org.bukkit.inventory.Inventory;

/** What horses, donkeys and llamas have in common. */
public final class HorseTraits {
    private static final int USUAL_TEMPER = 100;

    private HorseTraits() {}

    public static Inventory getInventory(HostEntity self) {
        return Live.inventories().of(self, 0);
    }

    public static double getJumpStrength(HostEntity self) {
        AttributeInstance jump = ((LivingEntity) self).getAttribute(Attribute.JUMP_STRENGTH);
        return jump == null ? 0 : jump.getValue();
    }

    public static void setJumpStrength(HostEntity self, double strength) {
        if (strength < 0 || strength > 2) {
            throw new IllegalArgumentException("a horse cannot jump with a strength of " + strength);
        }
        AttributeInstance jump = ((LivingEntity) self).getAttribute(Attribute.JUMP_STRENGTH);
        if (jump != null) { // null once the horse is gone
            jump.setBaseValue(strength);
        }
    }

    public static int getMaxDomestication(HostEntity self) {
        return self.field("Bukkit.MaxDomestication") instanceof Number most ? most.intValue() : USUAL_TEMPER;
    }

    public static void setMaxDomestication(HostEntity self, int most) {
        self.field("Bukkit.MaxDomestication", most);
    }

    /** The colour is the lower half of the number, the pattern the upper. */
    public static final class OfHorse {
        private static final String VARIANT = "DATA_ID_TYPE_VARIANT";
        private static final int BYTE = 0xFF;

        private OfHorse() {}

        private static int variant(HostEntity self) {
            return self.field(VARIANT) instanceof Number number ? number.intValue() : 0;
        }

        public static Horse.Color getColor(HostEntity self) {
            return Horse.Color.values()[variant(self) & BYTE];
        }

        public static void setColor(HostEntity self, Horse.Color color) {
            self.field(VARIANT, variant(self) & ~BYTE | color.ordinal());
        }

        public static Horse.Style getStyle(HostEntity self) {
            return Horse.Style.values()[variant(self) >> 8 & BYTE];
        }

        public static void setStyle(HostEntity self, Horse.Style style) {
            self.field(VARIANT, variant(self) & BYTE | style.ordinal() << 8);
        }

        /** Only its relatives carry chests. */
        public static boolean isCarryingChest(HostEntity self) {
            return false;
        }

        public static void setCarryingChest(HostEntity self, boolean chest) {
            throw new UnsupportedOperationException("a horse cannot carry a chest");
        }
    }
}
