package gopher.value.registry;

import gopher.boot.registry.Element;
import gopher.boot.registry.ElementTraits;
import gopher.value.Columns;
import gopher.value.Values;
import gopher.value.data.Elements;
import java.util.LinkedHashMap;
import java.util.Locale;
import java.util.Map;
import org.bukkit.Color;
import org.bukkit.NamespacedKey;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.potion.PotionEffectTypeCategory;

/** Status effects. */
@SuppressWarnings({"deprecation", "removal"})
public final class EffectTraits {
    private EffectTraits() {}

    private static final class Table {
        private static final Columns EFFECTS = Definitions.table("mob_effect");
        private static final String[] CATEGORIES = EFFECTS.strings("category", null);
        private static final int[] COLORS = EFFECTS.ints("color");
        private static final int[] INSTANT = EFFECTS.ints("instant");
    }

    private static final class Modifiers {
        private static final Columns MODIFIERS = Definitions.table("mob_effect_modifier");
        private static final int[] EFFECTS = MODIFIERS.ints("effect");
        private static final int[] ATTRIBUTES = MODIFIERS.ints("attribute");
        private static final String[] IDS = MODIFIERS.strings("id", null);
        private static final double[] AMOUNTS = MODIFIERS.doubles("amount");
        private static final int[] OPERATIONS = MODIFIERS.ints("operation");
    }

    /** The API still counts from 1, as the game did once. */
    public static int getId(Object self) {
        return Element.of(self).id() + 1;
    }

    public static String getName(Object self) {
        return OldConstants.name("PotionEffectType", ElementTraits.name(self));
    }

    public static PotionEffect createEffect(Object self, int duration, int amplifier) {
        return new PotionEffect((PotionEffectType) self, isInstant(self) ? 1 : duration, amplifier);
    }

    public static boolean isInstant(Object self) {
        int row = Definitions.row(Table.EFFECTS, self);
        return row >= 0 && Table.INSTANT[row] != 0;
    }

    private static String category(Object self) {
        int row = Definitions.row(Table.EFFECTS, self);
        return row < 0 ? "NEUTRAL" : Table.CATEGORIES[row].toUpperCase(Locale.ROOT);
    }

    public static PotionEffectTypeCategory getCategory(Object self) {
        return PotionEffectTypeCategory.valueOf(category(self));
    }

    public static PotionEffectType.Category getEffectCategory(Object self) {
        return PotionEffectType.Category.valueOf(category(self));
    }

    public static Color getColor(Object self) {
        int row = Definitions.row(Table.EFFECTS, self);
        return Color.fromRGB(row < 0 ? 0 : Table.COLORS[row] & 0xFFFFFF);
    }

    public static double getDurationModifier(Object self) {
        return 1;
    }

    public static Map<Attribute, AttributeModifier> getEffectAttributes(Object self) {
        Map<Attribute, AttributeModifier> modifiers = new LinkedHashMap<>();
        for (int i = 0; i < Modifiers.EFFECTS.length; i++) {
            if (Modifiers.EFFECTS[i] == Element.of(self).id()) {
                String attribute = Values.current().shapes().vocabulary().names("attribute").get(Modifiers.ATTRIBUTES[i]);
                modifiers.put(Elements.require(Attribute.class, attribute), new AttributeModifier(
                        NamespacedKey.minecraft(Modifiers.IDS[i]), Modifiers.AMOUNTS[i],
                        AttributeModifier.Operation.values()[Modifiers.OPERATIONS[i]]));
            }
        }
        return Map.copyOf(modifiers);
    }

    public static double getAttributeModifierAmount(Object self, Attribute attribute, int amplifier) {
        AttributeModifier modifier = getEffectAttributes(self).get(attribute);
        if (modifier == null) {
            throw new IllegalArgumentException(ElementTraits.name(self) + " does not change " + attribute.getKey());
        }
        return modifier.getAmount() * (amplifier + 1);
    }
}
