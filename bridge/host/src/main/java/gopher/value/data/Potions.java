package gopher.value.data;

import gopher.boot.pack.Pack;
import gopher.boot.pack.PackTables;
import gopher.value.Values;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import org.bukkit.Color;
import org.bukkit.NamespacedKey;
import org.bukkit.potion.PotionData;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.potion.PotionType;

/** The effects of brewed potions and the names of their stronger and longer variants. */
@SuppressWarnings({"deprecation", "removal"})
public final class Potions {
    private static final String STRONG = "strong_";
    private static final String LONG = "long_";
    private static final Color WATER = Color.fromRGB(0x385DC6);

    private Potions() {}

    /** The effects of every potion, read once. */
    private static final class Table {
        private static final Map<String, List<PotionEffect>> EFFECTS = read(Values.current().host().pack());

        private static Map<String, List<PotionEffect>> read(Pack pack) {
            Map<String, List<PotionEffect>> effects = new HashMap<>();
            PackTables.Table table = pack.tables().table("potion_effect");
            if (table.rows() > 0) {
                List<String> potions = pack.keys("potion");
                List<String> types = pack.keys("mob_effect");
                int[] potion = table.ints("potion");
                int[] effect = table.ints("effect");
                int[] duration = table.ints("duration");
                int[] amplifier = table.ints("amplifier");
                int[] ambient = table.ints("ambient");
                int[] visible = table.ints("visible");
                int[] icon = table.ints("icon");
                for (int i = 0; i < potion.length; i++) {
                    PotionEffectType type = Elements.require(PotionEffectType.class, types.get(effect[i]));
                    effects.computeIfAbsent(potions.get(potion[i]), ignored -> new ArrayList<>())
                            .add(new PotionEffect(type, duration[i], amplifier[i],
                                    ambient[i] != 0, visible[i] != 0, icon[i] != 0));
                }
            }
            return effects;
        }
    }

    public static List<PotionEffect> effects(NamespacedKey potion) {
        return List.copyOf(Table.EFFECTS.getOrDefault(potion.toString(), List.of()));
    }

    public static List<PotionEffect> allEffects(PotionType base, List<PotionEffect> custom) {
        List<PotionEffect> all = new ArrayList<>(base == null ? List.of() : effects(base.getKey()));
        all.addAll(custom);
        return List.copyOf(all);
    }

    /** The colour of the liquid: stronger effects count more, invisible ones not at all. */
    public static Color mixedColor(List<PotionEffect> effects) {
        int red = 0;
        int green = 0;
        int blue = 0;
        int total = 0;
        for (PotionEffect effect : effects) {
            if (effect.hasParticles()) {
                Color color = effect.getType().getColor();
                int weight = effect.getAmplifier() + 1;
                red += weight * color.getRed();
                green += weight * color.getGreen();
                blue += weight * color.getBlue();
                total += weight;
            }
        }
        return total == 0 ? WATER : Color.fromRGB(red / total, green / total, blue / total);
    }

    private static PotionType find(String key) {
        return Elements.find(PotionType.class, key);
    }

    /** What the constants of the API know about themselves. */
    public static PotionType.InternalPotionData internalData(NamespacedKey potion) {
        return new InternalData(potion);
    }

    private record InternalData(NamespacedKey potion) implements PotionType.InternalPotionData {
        private boolean hasVariant(String prefix) {
            return Values.current().shapes().vocabulary()
                    .id("potion", potion.getNamespace() + ':' + prefix + potion.getKey()) >= 0;
        }

        @Override
        public PotionEffectType getEffectType() {
            List<PotionEffect> effects = getPotionEffects();
            return effects.isEmpty() ? null : effects.getFirst().getType();
        }

        @Override
        public List<PotionEffect> getPotionEffects() {
            return effects(potion);
        }

        @Override
        public boolean isInstant() {
            return getEffectType() != null && getEffectType().isInstant();
        }

        @Override
        public boolean isUpgradeable() {
            return hasVariant(STRONG);
        }

        @Override
        public boolean isExtendable() {
            return hasVariant(LONG);
        }

        @Override
        public int getMaxLevel() {
            return isUpgradeable() ? 2 : 1;
        }
    }

    public static PotionType fromData(PotionData data) {
        if (data == null) {
            return null;
        }
        String prefix = data.isUpgraded() ? STRONG : data.isExtended() ? LONG : "";
        NamespacedKey key = data.getType().getKey();
        PotionType type = find(key.getNamespace() + ':' + prefix + key.getKey());
        if (type == null) {
            throw new IllegalArgumentException("there is no potion " + prefix + key.getKey());
        }
        return type;
    }

    public static PotionData toData(PotionType type) {
        if (type == null) {
            return null;
        }
        String name = type.getKey().getKey();
        boolean strong = name.startsWith(STRONG);
        boolean extended = name.startsWith(LONG);
        String base = strong ? name.substring(STRONG.length()) : extended ? name.substring(LONG.length()) : name;
        return new PotionData(find(type.getKey().getNamespace() + ':' + base), extended, strong);
    }
}
