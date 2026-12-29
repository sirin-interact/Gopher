package gopher.live.entity;

import gopher.live.FieldTable;
import gopher.live.Live;
import gopher.live.world.OldData;
import gopher.value.data.Potions;
import org.bukkit.Bukkit;
import org.bukkit.entity.AreaEffectCloud;
import org.bukkit.entity.Arrow;
import org.bukkit.entity.Boat;
import org.bukkit.entity.Enderman;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Ocelot;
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
        private OfBoat() {}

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
