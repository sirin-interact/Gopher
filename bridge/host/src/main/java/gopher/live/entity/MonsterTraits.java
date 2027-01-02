package gopher.live.entity;

import com.destroystokyo.paper.event.entity.CreeperIgniteEvent;
import gopher.gen.Flag;
import gopher.live.FieldTable;
import gopher.live.Live;
import gopher.live.boss.FightBar;
import gopher.live.world.HostWorld;
import gopher.live.world.Places;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.block.BlockFace;
import org.bukkit.boss.BossBar;
import org.bukkit.entity.Creeper;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.event.entity.CreeperPowerEvent;
import org.bukkit.util.Vector;

/** Creatures that attack. */
public final class MonsterTraits {
    private MonsterTraits() {}

    /** Zombies and their like stay small for ever. */
    public static final class Young {
        private static final String DROWNS = "DrownedConversionTime";

        private Young() {}

        public static boolean isBaby(HostEntity self) {
            return self.flag(Flag.BABY);
        }

        public static void setBaby(HostEntity self, boolean baby) {
            self.flag(Flag.BABY, baby);
        }

        public static boolean isConverting(HostEntity self) {
            return self.flag("DATA_DROWNED_CONVERSION_ID", false);
        }

        public static boolean isDrowning(HostEntity self) {
            return isConverting(self);
        }

        public static boolean isVillager(HostEntity self) {
            return false;
        }

        public static void startDrowning(HostEntity self, int ticks) {
            self.field(DROWNS, ticks);
        }

        public static void stopDrowning(HostEntity self) {
            self.field(DROWNS, -1);
        }
    }

    public static final class OfPigZombie {
        private static final String ANGER = "anger_end_time";
        private static final int USUAL_ANGER = 400;

        private OfPigZombie() {}

        public static int getAnger(HostEntity self) {
            return AnimalTraits.angerOf(self, ANGER);
        }

        public static void setAnger(HostEntity self, int ticks) {
            AnimalTraits.anger(self, ANGER, ticks);
        }

        public static boolean isAngry(HostEntity self) {
            return getAnger(self) > 0;
        }

        public static void setAngry(HostEntity self, boolean angry) {
            setAnger(self, angry ? USUAL_ANGER : 0);
        }
    }

    public static final class OfCreeper {
        private static final String IGNITER = "igniter";
        private static final String LIT = "DATA_IS_IGNITED";
        private static final String POWERED = "DATA_IS_POWERED";

        private OfCreeper() {}

        public static void explode(HostEntity self) {
            self.field("explode", Nbt.flag(true));
        }

        public static void ignite(HostEntity self) {
            light(self, true, null);
        }

        public static void ignite(HostEntity self, Entity igniter) {
            light(self, true, igniter);
        }

        public static void setIgnited(HostEntity self, boolean ignited) {
            light(self, ignited, null);
        }

        private static void light(HostEntity self, boolean ignited, Entity igniter) {
            if (self.flag(LIT, false) == ignited) {
                return;
            }
            CreeperIgniteEvent event = new CreeperIgniteEvent((Creeper) self, ignited);
            if (event.callEvent()) {
                self.field(LIT, Nbt.flag(event.isIgnited()));
                self.field(IGNITER, Entities.idOf(igniter));
            }
        }

        public static void setPowered(HostEntity self, boolean powered) {
            if (self.flag(POWERED, false) == powered) {
                return;
            }
            if (Bukkit.isPrimaryThread() && !new CreeperPowerEvent((Creeper) self,
                    powered ? CreeperPowerEvent.PowerCause.SET_ON : CreeperPowerEvent.PowerCause.SET_OFF).callEvent()) {
                return;
            }
            self.field(POWERED, Nbt.flag(powered));
        }

        public static Entity getIgniter(HostEntity self) {
            return Live.entities().byId(self.integer(IGNITER, Entities.NOBODY));
        }
    }

    public static final class OfSkeleton {
        private OfSkeleton() {}

        public static int inPowderedSnowTime(HostEntity self) {
            return self.integer("snowedFor", 0);
        }
    }

    /** Those that hit from afar. */
    public static final class Shooting {
        private Shooting() {}

        public static void rangedAttack(HostEntity self, LivingEntity target, float force) {
            self.order("fire", Compound.of("target", target.getEntityId()).with("force", (double) force));
        }

        public static void setChargingAttack(HostEntity self, boolean charging) {
            self.flag(Flag.AGGRESSIVE, charging);
        }

        public static boolean isChargingAttack(HostEntity self) {
            return self.flag(Flag.AGGRESSIVE);
        }
    }

    public static final class OfBullet {
        private static final String SIDE = "Dir";

        private OfBullet() {}

        /** Null while it flies straight to its target. */
        public static BlockFace getCurrentMovementDirection(HostEntity self) {
            return self.field(SIDE) instanceof Number side ? Places.face(side.intValue()) : null;
        }

        public static void setCurrentMovementDirection(HostEntity self, BlockFace side) {
            if (side != null && !side.isCartesian()) {
                throw new IllegalArgumentException("a bullet does not fly " + side);
            }
            self.field(SIDE, side == null ? Compound.EMPTY : Places.number(side));
        }

        public static Vector getTargetDelta(HostEntity self) {
            return new Vector(self.decimal("TXD", 0), self.decimal("TYD", 0), self.decimal("TZD", 0));
        }

        public static void setTargetDelta(HostEntity self, Vector way) {
            self.field("TXD", way.getX());
            self.field("TYD", way.getY());
            self.field("TZD", way.getZ());
        }

        public static Entity getTarget(HostEntity self) {
            return self.field("prey") instanceof Compound prey && !prey.isEmpty() ? Live.entities().byId(prey.integer("target", -1)) : null;
        }

        public static void setTarget(HostEntity self, Entity target) {
            self.order("aim", Entities.idOf(target));
        }
    }

    public static final class OfGoat {
        private OfGoat() {}

        public static void ram(HostEntity self, LivingEntity target) {
            self.order("ram", target.getEntityId());
        }
    }

    public static final class OfPhantom {
        private OfPhantom() {}

        public static UUID getSpawningEntity(HostEntity self) {
            return FieldTable.uuid(self.field("Paper.SpawningEntity"));
        }
    }

    public static final class OfWither {
        private static final String TRAVELS = "Gopher.Travels";

        private OfWither() {}

        public static boolean canTravelThroughPortals(HostEntity self) {
            return self.flag(TRAVELS, false);
        }

        public static void setCanTravelThroughPortals(HostEntity self, boolean travels) {
            self.field(TRAVELS, Nbt.flag(travels));
        }
    }

    public static final class Boss {
        private Boss() {}

        public static BossBar getBossBar(HostEntity self) {
            return FightBar.of(() -> (HostWorld) self.getWorld(), "wither:" + self.getEntityId());
        }
    }
}
