package gopher.live.entity;

import gopher.gen.Flag;
import gopher.gen.Num;
import gopher.live.FieldTable;
import gopher.live.Live;
import gopher.value.data.Locations;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.util.UUID;
import net.kyori.adventure.util.TriState;
import org.bukkit.Bukkit;
import org.bukkit.DyeColor;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.entity.AbstractHorse;
import org.bukkit.entity.AnimalTamer;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Rabbit;
import org.bukkit.entity.Strider;
import org.bukkit.entity.TropicalFish;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;

/** Growing up, love and obedience. */
public final class AnimalTraits {
    private static final int CHILDHOOD = -24000;
    private static final int BREEDING_PAUSE = 6000;

    private AnimalTraits() {}

    public static final class Aging {
        private Aging() {}

        public static int getAge(HostEntity self) {
            return self.integer(Num.BREEDINGAGE);
        }

        public static void setAge(HostEntity self, int ticks) {
            self.number(Num.BREEDINGAGE, ticks);
        }

        public static boolean isAdult(HostEntity self) {
            return !self.flag(Flag.BABY);
        }

        public static void setAdult(HostEntity self) {
            self.flag(Flag.BABY, false);
        }

        public static void setBaby(HostEntity self) {
            self.flag(Flag.BABY, true);
        }

        public static boolean getAgeLock(HostEntity self) {
            return self.flag("AgeLocked", false);
        }

        public static void setAgeLock(HostEntity self, boolean locked) {
            self.field("AgeLocked", Nbt.flag(locked));
        }

        public static boolean canBreed(HostEntity self) {
            return getAge(self) == 0;
        }

        public static void setBreed(HostEntity self, boolean ready) {
            int age = getAge(self);
            if (ready) {
                setAge(self, 0);
            } else if (age == 0) {
                setAge(self, BREEDING_PAUSE);
            }
        }
    }

    public static final class OfParrot {
        private OfParrot() {}

        public static boolean isDancing(HostEntity self) {
            return self.flag("sways", false);
        }
    }

    public static final class Love {
        private Love() {}

        public static int getLoveModeTicks(HostEntity self) {
            return self.integer(Num.INLOVE);
        }

        public static void setLoveModeTicks(HostEntity self, int ticks) {
            if (ticks < 0) {
                throw new IllegalArgumentException("love cannot last for " + ticks + " ticks");
            }
            self.number(Num.INLOVE, ticks);
        }

        public static boolean isLoveMode(HostEntity self) {
            return getLoveModeTicks(self) > 0;
        }

        public static UUID getBreedCause(HostEntity self) {
            return FieldTable.uuid(self.field("LoveCause"));
        }

        public static void setBreedCause(HostEntity self, UUID player) {
            self.field("LoveCause", FieldTable.stored(player));
        }

        public static boolean isBreedItem(HostEntity self, ItemStack item) {
            return isBreedItem(self, item.getType());
        }

        /** The game has one tag of food per animal. */
        public static boolean isBreedItem(HostEntity self, Material item) {
            var tag = Bukkit.getTag("items",
                    NamespacedKey.minecraft(self.getType().getKey().getKey() + "_food"), Material.class);
            return tag != null && tag.isTagged(item);
        }
    }

    public static final class Taming {
        private Taming() {}

        /** Horses keep it among flags of their own. */
        private static final String HORSE = "DATA_ID_FLAGS";
        private static final int TAMED = 2;

        private static int flags(HostEntity self) {
            return self.integer(HORSE, 0);
        }

        private static void tame(HostEntity self, boolean tamed) {
            if (self instanceof AbstractHorse) {
                self.field(HORSE, (byte) (tamed ? flags(self) | TAMED : flags(self) & ~TAMED));
            } else {
                self.flag(Flag.TAMED, tamed);
            }
        }

        public static boolean isTamed(HostEntity self) {
            return self instanceof AbstractHorse ? (flags(self) & TAMED) != 0 : self.flag(Flag.TAMED);
        }

        public static void setTamed(HostEntity self, boolean tamed) {
            tame(self, tamed);
            if (!tamed) {
                self.field("Owner", Compound.EMPTY);
            }
        }

        public static UUID getOwnerUniqueId(HostEntity self) {
            return FieldTable.uuid(self.field("Owner"));
        }

        public static AnimalTamer getOwner(HostEntity self) {
            UUID owner = getOwnerUniqueId(self);
            return owner == null ? null : Live.players().offline(owner);
        }

        public static void setOwner(HostEntity self, AnimalTamer owner) {
            tame(self, owner != null);
            self.field("Owner", FieldTable.stored(owner == null ? null : owner.getUniqueId()));
        }
    }

    public static final class Sitting {
        private Sitting() {}

        public static boolean isSitting(HostEntity self) {
            return self.flag(Flag.SITTING);
        }

        public static void setSitting(HostEntity self, boolean sitting) {
            self.flag(Flag.SITTING, sitting);
        }
    }

    /** The wool of a sheep shares its number with a flag. */
    public static final class Dyeing {
        private static final int COLORS = 16;

        private Dyeing() {}

        private static String field(HostEntity self) {
            return self.getType() == EntityType.SHEEP ? "DATA_WOOL_ID"
                    : self.getType() == EntityType.SHULKER ? "DATA_COLOR_ID" : "DATA_COLOR";
        }

        private static int number(HostEntity self) {
            return self.integer(field(self), 0);
        }

        /** A shulker without a color has none of the numbers. */
        public static DyeColor getColor(HostEntity self) {
            int number = number(self);
            return self.getType() == EntityType.SHEEP ? DyeColor.values()[number % COLORS]
                    : number >= COLORS ? null : DyeColor.values()[number];
        }

        public static void setColor(HostEntity self, DyeColor color) {
            int number = color == null ? COLORS : color.ordinal();
            self.field(field(self), (byte) (self.getType() == EntityType.SHEEP ? number(self) & COLORS | number : number));
        }
    }

    public static final class Saddling {
        private static final String BOOST = "boost";

        private Saddling() {}

        private static int boost(HostEntity self, String what) {
            return self.field(BOOST) instanceof Compound boost ? boost.integer(what, 0) : 0;
        }

        public static int getBoostTicks(HostEntity self) {
            return boost(self, "lasts");
        }

        public static void setBoostTicks(HostEntity self, int ticks) {
            self.field(BOOST, Compound.of("lasts", ticks));
        }

        public static int getCurrentBoostTicks(HostEntity self) {
            return boost(self, "over");
        }

        public static void setCurrentBoostTicks(HostEntity self, int ticks) {
            int lasts = getBoostTicks(self);
            if (ticks < 0 || ticks > lasts) {
                throw new IllegalArgumentException(ticks + " ticks of " + lasts + " cannot be over");
            }
            self.field(BOOST, Compound.of("over", ticks));
        }

        public static boolean hasSaddle(HostEntity self) {
            return !((LivingEntity) self).getEquipment().getItem(EquipmentSlot.SADDLE).isEmpty();
        }

        public static void setSaddle(HostEntity self, boolean saddled) {
            ((LivingEntity) self).getEquipment().setItem(
                    EquipmentSlot.SADDLE, saddled ? new ItemStack(Material.SADDLE) : null);
        }

        public static Material getSteerMaterial(HostEntity self) {
            return self instanceof Strider ? Material.WARPED_FUNGUS_ON_A_STICK : Material.CARROT_ON_A_STICK;
        }
    }

    /** Anger is kept as the time when it ends. */
    static int angerOf(HostEntity self, String field) {
        return self.field(field) instanceof Number end
                ? (int) Math.max(0, end.longValue() - self.getWorld().getGameTime()) : 0;
    }

    static void anger(HostEntity self, String field, int ticks) {
        self.field(field, ticks <= 0 ? -1L : self.getWorld().getGameTime() + ticks);
    }

    public static final class OfWolf {
        private static final String ANGER = "DATA_ANGER_END_TIME";
        private static final int USUAL_ANGER = 400;

        private OfWolf() {}

        public static boolean isAngry(HostEntity self) {
            return angerOf(self, ANGER) > 0;
        }

        public static void setAngry(HostEntity self, boolean angry) {
            anger(self, ANGER, angry ? USUAL_ANGER : 0);
        }

        public static boolean isWet(HostEntity self) {
            return self.flag("wet", false);
        }
    }

    public static final class OfBee {
        private static final String ANGER = "DATA_ANGER_END_TIME";
        private static final String STUNG_FOR = "stungFor";
        private static final String ROLLS = "rolls";

        private OfBee() {}

        /** The core keeps both in the order of TriState. */
        public static TriState getRollingOverride(HostEntity self) {
            return TriState.values()[self.integer(ROLLS, 0)];
        }

        public static void setRollingOverride(HostEntity self, TriState state) {
            self.field(ROLLS, state.ordinal());
        }

        public static int getAnger(HostEntity self) {
            return angerOf(self, ANGER);
        }

        public static void setAnger(HostEntity self, int ticks) {
            anger(self, ANGER, ticks);
        }

        public static int getTimeSinceSting(HostEntity self) {
            return self.integer(STUNG_FOR, 0);
        }

        public static void setTimeSinceSting(HostEntity self, int ticks) {
            if (ticks < 0) {
                throw new IllegalArgumentException("a bee cannot have stung " + -(long) ticks + " ticks from now");
            }
            self.field(STUNG_FOR, ticks);
        }

        private static Location place(HostEntity self, String field) {
            return Locations.in(self.getWorld(), self.field(field));
        }

        private static void place(HostEntity self, String field, Location at) {
            self.field(field, Locations.position(at));
        }

        public static Location getHive(HostEntity self) {
            return place(self, "hive_pos");
        }

        public static void setHive(HostEntity self, Location at) {
            place(self, "hive_pos", at);
        }

        public static Location getFlower(HostEntity self) {
            return place(self, "flower_pos");
        }

        public static void setFlower(HostEntity self, Location at) {
            place(self, "flower_pos", at);
        }
    }

    /** The evil one has a number of its own. */
    public static final class OfRabbit {
        private static final String KIND = "RabbitType";
        private static final int KILLER = 99;

        private OfRabbit() {}

        public static Rabbit.Type getRabbitType(HostEntity self) {
            Rabbit.Type[] types = Rabbit.Type.values();
            int number = self.integer(KIND, 0);
            return number == KILLER ? Rabbit.Type.THE_KILLER_BUNNY : types[number < 0 || number >= types.length ? 0 : number];
        }

        public static void setRabbitType(HostEntity self, Rabbit.Type type) {
            self.field(KIND, type == Rabbit.Type.THE_KILLER_BUNNY ? KILLER : type.ordinal());
        }
    }

    /** Shape and pattern sit in the lower half of one number, the colours in the upper. */
    public static final class OfTropicalFish {
        private static final String VARIANT = "DATA_ID_TYPE_VARIANT";
        private static final int BYTE = 0xFF;
        private static final int BODY = 16;
        private static final int PATTERN_COLOR = 24;
        private static final int SHAPES = 2;
        private static final int PATTERNS_PER_SHAPE = 6;

        private OfTropicalFish() {}

        private static int variant(HostEntity self) {
            return self.integer(VARIANT, 0);
        }

        public static DyeColor getBodyColor(HostEntity self) {
            return DyeColor.values()[variant(self) >> BODY & BYTE];
        }

        public static void setBodyColor(HostEntity self, DyeColor color) {
            self.field(VARIANT, variant(self) & ~(BYTE << BODY) | color.ordinal() << BODY);
        }

        public static DyeColor getPatternColor(HostEntity self) {
            return DyeColor.values()[variant(self) >>> PATTERN_COLOR];
        }

        public static void setPatternColor(HostEntity self, DyeColor color) {
            self.field(VARIANT, variant(self) & ~(BYTE << PATTERN_COLOR) | color.ordinal() << PATTERN_COLOR);
        }

        public static TropicalFish.Pattern getPattern(HostEntity self) {
            int variant = variant(self);
            int shape = variant & BYTE;
            return TropicalFish.Pattern.values()[shape % SHAPES * PATTERNS_PER_SHAPE + (variant >> 8 & BYTE) % PATTERNS_PER_SHAPE];
        }

        public static void setPattern(HostEntity self, TropicalFish.Pattern pattern) {
            int number = pattern.ordinal() / PATTERNS_PER_SHAPE | pattern.ordinal() % PATTERNS_PER_SHAPE << 8;
            self.field(VARIANT, variant(self) & 0xFFFF0000 | number);
        }
    }
}
