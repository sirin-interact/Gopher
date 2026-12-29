package gopher.live.inventory;

import gopher.live.Registries;
import java.util.List;
import java.util.Objects;
import org.bukkit.Bukkit;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.block.banner.PatternType;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.enchantments.EnchantmentOffer;
import org.bukkit.inventory.StonecuttingRecipe;
import org.bukkit.potion.PotionEffectType;

/** What the windows of blocks that work can tell and take besides items. */
final class StationViews {
    private static final int NONE = -1;

    private StationViews() {}

    private static int positive(int value, String what) {
        if (value < 0) {
            throw new IllegalArgumentException(what + " cannot be " + value);
        }
        return value;
    }

    private static float share(int part, int whole) {
        return part <= 0 || whole <= 0 ? 0 : Math.min((float) part / whole, 1);
    }

    /** The offers have their cost, then comes the seed, then their enchantments and at last the levels of those. */
    public static final class Enchanting {
        private static final int OFFERS = 3;
        private static final int SEED = 3;
        private static final int KIND = 4;
        private static final int LEVEL = 7;

        private Enchanting() {}

        public static int getEnchantmentSeed(HostView self) {
            return Numbers.at(self, SEED);
        }

        public static void setEnchantmentSeed(HostView self, int seed) {
            Numbers.set(self, SEED, seed);
        }

        public static EnchantmentOffer[] getOffers(HostView self) {
            int[] now = Numbers.of(self);
            EnchantmentOffer[] offers = new EnchantmentOffer[OFFERS];
            for (int i = 0; i < OFFERS && now.length >= LEVEL + OFFERS; i++) {
                Enchantment enchantment = now[KIND + i] < 0 ? null : Registries.ENCHANTMENTS.get(now[KIND + i]);
                offers[i] = enchantment == null ? null : new EnchantmentOffer(enchantment, now[LEVEL + i], now[i]);
            }
            return offers;
        }

        public static void setOffers(HostView self, EnchantmentOffer[] offers) {
            if (offers.length != OFFERS) {
                throw new IllegalArgumentException("a table has three offers, not " + offers.length);
            }
            for (int i = 0; i < OFFERS; i++) {
                EnchantmentOffer offer = offers[i];
                Numbers.set(self, i, offer == null ? 0 : offer.getCost());
                Numbers.set(self, KIND + i, offer == null ? NONE : Registries.ENCHANTMENTS.of(offer.getEnchantment()));
                Numbers.set(self, LEVEL + i, offer == null ? NONE : offer.getEnchantmentLevel());
            }
        }
    }

    public static final class Furnaces {
        private static final int LIT = 0;
        private static final int BURNS = 1;
        private static final int DONE = 2;
        private static final int NEEDED = 3;

        private Furnaces() {}

        private static float part(HostView self, int part, int whole) {
            int[] now = Numbers.of(self);
            return now.length <= NEEDED ? 0 : share(now[part], now[whole]);
        }

        public static float getCookTime(HostView self) {
            return part(self, DONE, NEEDED);
        }

        public static float getBurnTime(HostView self) {
            return part(self, LIT, BURNS);
        }

        public static boolean isBurning(HostView self) {
            return Numbers.at(self, LIT) > 0;
        }

        public static void setCookTime(HostView self, int done, int needed) {
            Numbers.set(self, DONE, done);
            Numbers.set(self, NEEDED, needed);
        }

        public static void setBurnTime(HostView self, int left, int burns) {
            Numbers.set(self, LIT, left);
            Numbers.set(self, BURNS, burns);
        }
    }

    public static final class BrewingStands {
        private static final int LEFT = 0;
        private static final int FUEL = 1;
        private static final int NEEDED = 2;

        private BrewingStands() {}

        public static int getFuelLevel(HostView self) {
            return Numbers.at(self, FUEL);
        }

        public static int getBrewingTicks(HostView self) {
            return Numbers.at(self, LEFT);
        }

        public static int getRecipeBrewTime(HostView self) {
            return Numbers.at(self, NEEDED);
        }

        public static void setFuelLevel(HostView self, int level) {
            Numbers.set(self, FUEL, positive(level, "fuel"));
        }

        public static void setBrewingTicks(HostView self, int ticks) {
            Numbers.set(self, LEFT, positive(ticks, "the time that is left"));
        }

        public static void setRecipeBrewTime(HostView self, int ticks) {
            if (ticks <= 0) {
                throw new IllegalArgumentException("brewing cannot take " + ticks + " ticks");
            }
            Numbers.set(self, NEEDED, ticks);
        }
    }

    public static final class Beacons {
        private static final int PRIMARY = 1;
        private static final int SECONDARY = 2;

        private Beacons() {}

        private static PotionEffectType effect(HostView self, int which) {
            int[] now = Numbers.of(self);
            return now.length <= which || now[which] < 0 ? null : Registries.EFFECTS.get(now[which]);
        }

        private static void effect(HostView self, int which, PotionEffectType effect) {
            Numbers.set(self, which, effect == null ? NONE : Registries.EFFECTS.of(effect));
        }

        public static int getTier(HostView self) {
            return Numbers.at(self, 0);
        }

        public static PotionEffectType getPrimaryEffect(HostView self) {
            return effect(self, PRIMARY);
        }

        public static PotionEffectType getSecondaryEffect(HostView self) {
            return effect(self, SECONDARY);
        }

        public static void setPrimaryEffect(HostView self, PotionEffectType effect) {
            effect(self, PRIMARY, effect);
        }

        public static void setSecondaryEffect(HostView self, PotionEffectType effect) {
            effect(self, SECONDARY, effect);
        }
    }

    private static int chosen(HostView self) {
        int[] now = Numbers.of(self);
        return now.length == 0 ? NONE : now[0];
    }

    public static final class Stonecutters {
        private Stonecutters() {}

        public static int getSelectedRecipeIndex(HostView self) {
            return chosen(self);
        }

        public static List<StonecuttingRecipe> getRecipes(HostView self) {
            return Numbers.choices(self).stream().map(name -> Bukkit.getRecipe(NamespacedKey.fromString(name)))
                    .filter(StonecuttingRecipe.class::isInstance).map(StonecuttingRecipe.class::cast).toList();
        }

        public static int getRecipeAmount(HostView self) {
            return Numbers.choices(self).size();
        }
    }

    public static final class Looms {
        private Looms() {}

        public static List<PatternType> getSelectablePatterns(HostView self) {
            return Numbers.choices(self).stream().map(name -> Registry.BANNER_PATTERN.get(NamespacedKey.fromString(name)))
                    .filter(Objects::nonNull).toList();
        }

        public static int getSelectedPatternIndex(HostView self) {
            return chosen(self);
        }
    }

    public static final class Crafters {
        private static final int SLOTS = 9;

        private Crafters() {}

        private static int slot(int slot) {
            if (slot < 0 || slot >= SLOTS) {
                throw new IllegalArgumentException("a crafter has no slot " + slot);
            }
            return slot;
        }

        public static boolean isSlotDisabled(HostView self, int slot) {
            return Numbers.at(self, slot(slot)) != 0;
        }

        public static boolean isPowered(HostView self) {
            return Numbers.at(self, SLOTS) != 0;
        }

        public static void setSlotDisabled(HostView self, int slot, boolean disabled) {
            Numbers.set(self, slot(slot), disabled ? 1 : 0);
        }
    }
}
