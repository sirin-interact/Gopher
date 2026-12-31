package gopher.value.meta;

import gopher.value.data.Elements;
import gopher.value.data.Forms;
import gopher.value.data.Potions;
import gopher.value.nbt.Compound;
import io.papermc.paper.potion.SuspiciousEffectEntry;
import java.util.ArrayList;
import java.util.List;
import java.util.function.Consumer;
import java.util.function.Predicate;
import org.bukkit.Color;
import org.bukkit.potion.PotionData;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.potion.PotionType;

/** Everything that gives effects when it is drunk or eaten. */
@SuppressWarnings({"deprecation", "removal"})
public final class PotionMetas {
    private PotionMetas() {}

    private static Predicate<Object> isOf(PotionEffectType type) {
        return effect -> Elements.nameOf(type).equals(((Compound) effect).get("id"));
    }

    /** Returns whether the list changed. */
    private static boolean add(List<Object> effects, PotionEffectType type, Object effect, boolean overwrite) {
        for (int i = 0; i < effects.size(); i++) {
            if (isOf(type).test(effects.get(i))) {
                return overwrite && !effect.equals(effects.set(i, effect));
            }
        }
        return effects.add(effect);
    }

    /** Returns whether there was one, and only then passes on what is left. */
    private static boolean remove(List<Object> effects, PotionEffectType type, Consumer<List<Object>> writer) {
        boolean removed = effects.removeIf(isOf(type));
        if (removed) {
            writer.accept(effects);
        }
        return removed;
    }

    private static boolean has(List<Object> effects, PotionEffectType type) {
        return effects.stream().anyMatch(isOf(type));
    }

    public static final class Potion {
        private static final String CONTENTS = "potion_contents";
        private static final String EFFECTS = "custom_effects";

        private Potion() {}

        private static List<Object> effects(HostMeta self) {
            return new ArrayList<>(self.base(CONTENTS).list(EFFECTS));
        }

        private static void write(HostMeta self, List<Object> effects) {
            setField(self, EFFECTS, effects.isEmpty() ? null : effects);
        }

        private static void setField(HostMeta self, String field, Object value) {
            self.setField(CONTENTS, field, value);
            if (self.base(CONTENTS).isEmpty()) {
                self.set(CONTENTS, null);
            }
        }

        public static PotionType getBasePotionType(HostMeta self) {
            return HostMeta.element(PotionType.class, self.base(CONTENTS).get("potion"));
        }

        public static void setBasePotionType(HostMeta self, PotionType type) {
            setField(self, "potion", type == null ? null : Elements.nameOf(type));
        }

        public static boolean hasBasePotionType(HostMeta self) {
            return self.base(CONTENTS).has("potion");
        }

        public static PotionData getBasePotionData(HostMeta self) {
            return Potions.toData(getBasePotionType(self));
        }

        public static void setBasePotionData(HostMeta self, PotionData data) {
            setBasePotionType(self, Potions.fromData(data));
        }

        public static boolean hasCustomEffects(HostMeta self) {
            return !effects(self).isEmpty();
        }

        public static List<PotionEffect> getCustomEffects(HostMeta self) {
            return effects(self).stream().map(effect -> Forms.effect((Compound) effect)).toList();
        }

        public static List<PotionEffect> getAllEffects(HostMeta self) {
            return Potions.allEffects(getBasePotionType(self), getCustomEffects(self));
        }

        public static boolean addCustomEffect(HostMeta self, PotionEffect effect, boolean overwrite) {
            List<Object> effects = effects(self);
            Object stored = HostMeta.shapes().effect().normalise(Forms.stored(effect));
            boolean changed = add(effects, effect.getType(), stored, overwrite);
            if (changed) {
                write(self, effects);
            }
            return changed;
        }

        public static boolean removeCustomEffect(HostMeta self, PotionEffectType type) {
            return remove(effects(self), type, left -> write(self, left));
        }

        public static boolean hasCustomEffect(HostMeta self, PotionEffectType type) {
            return has(effects(self), type);
        }

        /** Moves the effect to the front of the list. */
        public static boolean setMainEffect(HostMeta self, PotionEffectType type) {
            List<Object> effects = effects(self);
            for (int i = 1; i < effects.size(); i++) {
                if (isOf(type).test(effects.get(i))) {
                    effects.addFirst(effects.remove(i));
                    write(self, effects);
                    return true;
                }
            }
            return false;
        }

        public static boolean clearCustomEffects(HostMeta self) {
            boolean changed = hasCustomEffects(self);
            if (changed) {
                write(self, List.of());
            }
            return changed;
        }

        public static boolean hasColor(HostMeta self) {
            return self.base(CONTENTS).has("custom_color");
        }

        public static Color getColor(HostMeta self) {
            return hasColor(self) ? Forms.color(self.base(CONTENTS).integer("custom_color", 0)) : null;
        }

        public static void setColor(HostMeta self, Color color) {
            setField(self, "custom_color", color == null ? null : Forms.stored(color));
        }

        public static Color computeEffectiveColor(HostMeta self) {
            return hasColor(self) ? getColor(self) : Potions.mixedColor(getAllEffects(self));
        }

        public static boolean hasCustomPotionName(HostMeta self) {
            return self.base(CONTENTS).has("custom_name");
        }

        public static String getCustomPotionName(HostMeta self) {
            return self.base(CONTENTS).string("custom_name");
        }

        public static void setCustomPotionName(HostMeta self, String name) {
            setField(self, "custom_name", name);
        }
    }

    public static final class Stew {
        private static final String EFFECTS = "suspicious_stew_effects";
        private static final int USUAL_DURATION = 160;

        private Stew() {}

        private static List<Object> effects(HostMeta self) {
            return new ArrayList<>(self.has(EFFECTS) ? self.patch().list("minecraft:" + EFFECTS) : List.of());
        }

        private static void write(HostMeta self, List<Object> effects) {
            self.set(EFFECTS, effects.isEmpty() ? null : effects);
        }

        public static boolean hasCustomEffects(HostMeta self) {
            return !effects(self).isEmpty();
        }

        public static List<PotionEffect> getCustomEffects(HostMeta self) {
            return effects(self).stream().map(effect -> {
                Compound stored = (Compound) effect;
                return HostMeta.element(PotionEffectType.class, stored.get("id"))
                        .createEffect(stored.integer("duration", USUAL_DURATION), 0);
            }).toList();
        }

        public static boolean addCustomEffect(HostMeta self, PotionEffect effect, boolean overwrite) {
            return addCustomEffect(self, SuspiciousEffectEntry.create(effect.getType(), effect.getDuration()), overwrite);
        }

        public static boolean addCustomEffect(HostMeta self, SuspiciousEffectEntry entry, boolean overwrite) {
            List<Object> effects = effects(self);
            boolean changed = add(effects, entry.effect(), Forms.toStored(entry), overwrite);
            if (changed) {
                write(self, effects);
            }
            return changed;
        }

        public static boolean removeCustomEffect(HostMeta self, PotionEffectType type) {
            return remove(effects(self), type, left -> write(self, left));
        }

        public static boolean hasCustomEffect(HostMeta self, PotionEffectType type) {
            return has(effects(self), type);
        }

        public static boolean clearCustomEffects(HostMeta self) {
            boolean changed = hasCustomEffects(self);
            write(self, List.of());
            return changed;
        }
    }

    public static final class OminousBottle {
        private static final String AMPLIFIER = "ominous_bottle_amplifier";

        private OminousBottle() {}

        public static boolean hasAmplifier(HostMeta self) {
            return self.has(AMPLIFIER);
        }

        public static int getAmplifier(HostMeta self) {
            return self.get(AMPLIFIER) instanceof Number amplifier ? amplifier.intValue() : 0;
        }

        public static void setAmplifier(HostMeta self, int amplifier) {
            self.set(AMPLIFIER, amplifier);
        }
    }
}
