package gopher.live.entity;

import gopher.live.FieldTable;
import gopher.live.Live;
import gopher.live.world.OldData;
import gopher.value.data.Potions;
import java.util.Collections;
import java.util.Map;
import java.util.WeakHashMap;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.block.data.BlockData;
import org.bukkit.entity.AreaEffectCloud;
import org.bukkit.entity.Arrow;
import org.bukkit.entity.Boat;
import org.bukkit.entity.Bogged;
import org.bukkit.entity.Camel;
import org.bukkit.entity.Donkey;
import org.bukkit.entity.ElderGuardian;
import org.bukkit.entity.Enderman;
import org.bukkit.entity.Evoker;
import org.bukkit.entity.Horse;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Llama;
import org.bukkit.entity.Minecart;
import org.bukkit.entity.Mule;
import org.bukkit.entity.Ocelot;
import org.bukkit.entity.Parched;
import org.bukkit.entity.Skeleton;
import org.bukkit.entity.SkeletonHorse;
import org.bukkit.entity.Spellcaster;
import org.bukkit.entity.Stray;
import org.bukkit.entity.WitherSkeleton;
import org.bukkit.entity.ZombieHorse;
import org.bukkit.material.MaterialData;
import org.bukkit.potion.PotionData;

/** Methods from the time when the game had fewer kinds of entities. What is a kind of its own today cannot be changed into another. */
@SuppressWarnings("deprecation")
public final class FormerTraits {
    private FormerTraits() {}

    private static UnsupportedOperationException anotherKind(HostEntity self) {
        return new UnsupportedOperationException(
                self.getType() + " is a type of its own today, so spawn an entity of the type that you want");
    }

    public static final class OfEnderman {
        private OfEnderman() {}

        public static MaterialData getCarriedMaterial(HostEntity self) {
            var block = ((Enderman) self).getCarriedBlock();
            return block == null ? null : OldData.dataOf(block);
        }

        public static void setCarriedMaterial(HostEntity self, MaterialData block) {
            ((Enderman) self).setCarriedBlock(block == null ? null : Bukkit.getUnsafe().fromLegacy(block).createBlockData());
        }
    }

    public static final class OfArrow {
        private OfArrow() {}

        public static PotionData getBasePotionData(HostEntity self) {
            return Potions.toData(((Arrow) self).getBasePotionType());
        }

        public static void setBasePotionData(HostEntity self, PotionData potion) {
            ((Arrow) self).setBasePotionType(Potions.fromData(potion));
        }
    }

    public static final class OfCloud {
        private OfCloud() {}

        public static PotionData getBasePotionData(HostEntity self) {
            return Potions.toData(((AreaEffectCloud) self).getBasePotionType());
        }

        public static void setBasePotionData(HostEntity self, PotionData potion) {
            ((AreaEffectCloud) self).setBasePotionType(Potions.fromData(potion));
        }
    }

    public static final class OfZombie {
        private OfZombie() {}

        public static void setVillager(HostEntity self, boolean villager) {
            if (villager != self.getType().name().equals("ZOMBIE_VILLAGER")) {
                throw anotherKind(self);
            }
        }
    }

    public static final class OfOcelot {
        private OfOcelot() {}

        public static Ocelot.Type getCatType(HostEntity self) {
            return Ocelot.Type.WILD_OCELOT;
        }

        public static void setCatType(HostEntity self, Ocelot.Type type) {
            if (type != Ocelot.Type.WILD_OCELOT) {
                throw anotherKind(self);
            }
        }
    }

    public static final class OfBoat {
        /** Clients steer boats by themselves, so these values only stay what a plugin makes them as long as the boat is there. */
        private static final Map<HostEntity, Map<String, Double>> VALUES = Collections.synchronizedMap(new WeakHashMap<>());
        private static final String SPEED = "speed";
        private static final String FULL = "full";
        private static final String EMPTY = "empty";
        private static final String LAND = "land";

        private OfBoat() {}

        private static double value(HostEntity self, String name, double usual) {
            Map<String, Double> values = VALUES.get(self);
            return values == null ? usual : values.getOrDefault(name, usual);
        }

        private static void keep(HostEntity self, String name, double value) {
            VALUES.computeIfAbsent(self, boat -> new ConcurrentHashMap<>()).put(name, value);
        }

        public static double getMaxSpeed(HostEntity self) {
            return value(self, SPEED, 0.4);
        }

        public static void setMaxSpeed(HostEntity self, double speed) {
            if (speed >= 0) {
                keep(self, SPEED, speed);
            }
        }

        public static double getOccupiedDeceleration(HostEntity self) {
            return value(self, FULL, 0.2);
        }

        public static void setOccupiedDeceleration(HostEntity self, double rate) {
            keep(self, FULL, rate);
        }

        public static double getUnoccupiedDeceleration(HostEntity self) {
            return value(self, EMPTY, -1);
        }

        public static void setUnoccupiedDeceleration(HostEntity self, double rate) {
            keep(self, EMPTY, rate);
        }

        public static boolean getWorkOnLand(HostEntity self) {
            return value(self, LAND, 0) != 0;
        }

        public static void setWorkOnLand(HostEntity self, boolean works) {
            keep(self, LAND, works ? 1 : 0);
        }

        public static Boat.Type getBoatType(HostEntity self) {
            String wood = self.getType().name().replace("_CHEST_", "_").replace("_BOAT", "").replace("_RAFT", "");
            return Boat.Type.valueOf(wood);
        }

        public static void setBoatType(HostEntity self, Boat.Type type) {
            if (type != getBoatType(self)) {
                throw anotherKind(self);
            }
        }
    }

    public static final class OfGuardian {
        private OfGuardian() {}

        public static boolean isElder(HostEntity self) {
            return self instanceof ElderGuardian;
        }

        public static void setElder(HostEntity self, boolean elder) {
            if (elder != isElder(self)) {
                throw anotherKind(self);
            }
        }
    }

    public static final class OfHorse {
        private OfHorse() {}

        public static Horse.Variant getVariant(HostEntity self) {
            return switch (self) {
                case Donkey donkey -> Horse.Variant.DONKEY;
                case Mule mule -> Horse.Variant.MULE;
                case ZombieHorse zombie -> Horse.Variant.UNDEAD_HORSE;
                case SkeletonHorse skeleton -> Horse.Variant.SKELETON_HORSE;
                case Llama llama -> Horse.Variant.LLAMA;
                case Camel camel -> Horse.Variant.CAMEL;
                default -> Horse.Variant.HORSE;
            };
        }
    }

    public static final class OfSkeleton {
        private OfSkeleton() {}

        /** Kinds that are newer than this method have no name here. */
        public static Skeleton.SkeletonType getSkeletonType(HostEntity self) {
            return switch (self) {
                case Skeleton usual -> Skeleton.SkeletonType.NORMAL;
                case WitherSkeleton wither -> Skeleton.SkeletonType.WITHER;
                case Stray stray -> Skeleton.SkeletonType.STRAY;
                case Bogged bogged -> Skeleton.SkeletonType.BOGGED;
                case Parched parched -> Skeleton.SkeletonType.PARCHED;
                default -> throw anotherKind(self);
            };
        }
    }

    /** Both lists of spells have the same order. */
    public static final class OfEvoker {
        private OfEvoker() {}

        public static Evoker.Spell getCurrentSpell(HostEntity self) {
            return Evoker.Spell.values()[((Spellcaster) self).getSpell().ordinal()];
        }

        public static void setCurrentSpell(HostEntity self, Evoker.Spell spell) {
            ((Spellcaster) self).setSpell(Spellcaster.Spell.values()[spell == null ? 0 : spell.ordinal()]);
        }
    }

    public static final class OfMinecart {
        private OfMinecart() {}

        public static MaterialData getDisplayBlock(HostEntity self) {
            BlockData block = ((Minecart) self).getDisplayBlockData();
            return OldData.dataOf(block == null ? Material.AIR.createBlockData() : block);
        }

        public static void setDisplayBlock(HostEntity self, MaterialData block) {
            ((Minecart) self).setDisplayBlockData(
                    block == null ? null : Bukkit.getUnsafe().fromLegacy(block.getItemType(), block.getData()));
        }
    }

    public static final class OfFangs {
        private OfFangs() {}

        public static LivingEntity getOwner(HostEntity self) {
            var owner = FieldTable.uuid(self.field("Owner"));
            return owner != null && Live.entities().byUuid(owner) instanceof LivingEntity living ? living : null;
        }

        public static void setOwner(HostEntity self, LivingEntity owner) {
            self.field("Owner", FieldTable.stored(owner == null ? null : owner.getUniqueId()));
        }
    }
}
