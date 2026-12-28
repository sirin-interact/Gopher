package gopher.value.meta;

import gopher.value.data.EnumForms;
import gopher.value.data.Forms;
import gopher.value.nbt.Compound;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import org.bukkit.Color;
import org.bukkit.DyeColor;
import org.bukkit.FireworkEffect;
import org.bukkit.block.banner.Pattern;
import org.bukkit.inventory.meta.trim.ArmorTrim;

/** Armour, banners, shields and fireworks. */
public final class DecorationMetas {
    private static final Color UNDYED_LEATHER = Color.fromRGB(0xA06540);

    private DecorationMetas() {}

    public static final class Armor {
        private Armor() {}

        public static boolean hasTrim(HostMeta self) {
            return self.has("trim");
        }

        public static ArmorTrim getTrim(HostMeta self) {
            return (ArmorTrim) Forms.toJava(ArmorTrim.class, self.get("trim"), null);
        }

        public static void setTrim(HostMeta self, ArmorTrim trim) {
            self.set("trim", trim == null ? null : Forms.toStored(trim));
        }
    }

    public static final class Leather {
        private Leather() {}

        public static Color getColor(HostMeta self) {
            return isDyed(self) ? Forms.color((Number) self.get("dyed_color")) : UNDYED_LEATHER;
        }

        public static void setColor(HostMeta self, Color color) {
            self.set("dyed_color", color == null ? null : color.asRGB());
        }

        public static boolean isDyed(HostMeta self) {
            return self.has("dyed_color");
        }
    }

    public static final class Banner {
        private static final String PATTERNS = "banner_patterns";

        private Banner() {}

        public static List<Pattern> getPatterns(HostMeta self) {
            List<Pattern> patterns = new ArrayList<>();
            stored(self).forEach(pattern -> patterns.add((Pattern) Forms.toJava(Pattern.class, pattern, null)));
            return patterns;
        }

        private static List<Object> stored(HostMeta self) {
            return new ArrayList<>(self.has(PATTERNS) ? self.patch().list("minecraft:" + PATTERNS) : List.of());
        }

        private static void write(HostMeta self, List<Object> patterns) {
            self.set(PATTERNS, patterns.isEmpty() ? null : patterns);
        }

        public static void setPatterns(HostMeta self, List<Pattern> patterns) {
            write(self, patterns.stream().map(Forms::toStored).toList());
        }

        public static void addPattern(HostMeta self, Pattern pattern) {
            List<Object> patterns = stored(self);
            patterns.add(Forms.toStored(pattern));
            write(self, patterns);
        }

        public static Pattern getPattern(HostMeta self, int index) {
            return getPatterns(self).get(index);
        }

        public static Pattern removePattern(HostMeta self, int index) {
            Pattern removed = getPattern(self, index);
            List<Object> patterns = stored(self);
            patterns.remove(index);
            write(self, patterns);
            return removed;
        }

        public static void setPattern(HostMeta self, int index, Pattern pattern) {
            List<Object> patterns = stored(self);
            patterns.set(index, Forms.toStored(pattern));
            write(self, patterns);
        }

        public static int numberOfPatterns(HostMeta self) {
            return stored(self).size();
        }
    }

    public static final class Shield {
        private Shield() {}

        public static DyeColor getBaseColor(HostMeta self) {
            return self.has("base_color") ? EnumForms.find(DyeColor.class, self.get("base_color")) : null;
        }

        public static void setBaseColor(HostMeta self, DyeColor color) {
            self.set("base_color", color == null ? null : EnumForms.stored(color));
        }
    }

    public static final class Firework {
        private static final String FIREWORKS = "fireworks";

        private Firework() {}

        private static List<Object> stored(HostMeta self) {
            return new ArrayList<>(self.base(FIREWORKS).list("explosions"));
        }

        private static void write(HostMeta self, List<Object> explosions) {
            self.setField(FIREWORKS, "explosions", explosions);
        }

        public static void addEffect(HostMeta self, FireworkEffect effect) {
            addEffects(self, List.of(effect));
        }

        public static void addEffects(HostMeta self, FireworkEffect... effects) {
            addEffects(self, Arrays.asList(effects));
        }

        public static void addEffects(HostMeta self, Iterable<FireworkEffect> effects) {
            List<Object> explosions = stored(self);
            effects.forEach(effect -> explosions.add(Forms.stored(effect)));
            write(self, explosions);
        }

        public static List<FireworkEffect> getEffects(HostMeta self) {
            return stored(self).stream().map(explosion -> Forms.explosion((Compound) explosion)).toList();
        }

        public static int getEffectsSize(HostMeta self) {
            return stored(self).size();
        }

        public static void removeEffect(HostMeta self, int index) {
            List<Object> explosions = stored(self);
            explosions.remove(index);
            write(self, explosions);
        }

        public static void clearEffects(HostMeta self) {
            write(self, List.of());
        }

        public static boolean hasEffects(HostMeta self) {
            return !stored(self).isEmpty();
        }

        public static boolean hasPower(HostMeta self) {
            return self.get(FIREWORKS) instanceof Compound fireworks && fireworks.has("flight_duration");
        }

        public static int getPower(HostMeta self) {
            return self.base(FIREWORKS).integer("flight_duration", 0) & 0xFF;
        }

        public static void setPower(HostMeta self, int power) {
            self.setField(FIREWORKS, "flight_duration", power);
        }
    }

    public static final class Charge {
        private Charge() {}

        public static boolean hasEffect(HostMeta self) {
            return self.has("firework_explosion");
        }

        public static FireworkEffect getEffect(HostMeta self) {
            return hasEffect(self) ? Forms.explosion(self.base("firework_explosion")) : null;
        }

        public static void setEffect(HostMeta self, FireworkEffect effect) {
            self.set("firework_explosion", effect == null ? null : Forms.stored(effect));
        }
    }
}
