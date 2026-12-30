package gopher.live.entity;

import gopher.gen.Flag;
import gopher.live.boss.FightBar;
import gopher.live.world.HostWorld;
import gopher.value.nbt.Nbt;
import org.bukkit.boss.BossBar;
import org.bukkit.entity.Entity;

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
            return self.field("DATA_DROWNED_CONVERSION_ID") instanceof Number on && on.intValue() != 0;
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
        private OfCreeper() {}

        public static void explode(HostEntity self) {
            self.field("explode", Nbt.flag(true));
        }

        public static void ignite(HostEntity self) {
            self.field("DATA_IS_IGNITED", Nbt.flag(true));
        }

        public static void ignite(HostEntity self, Entity igniter) {
            ignite(self);
        }

        /** The core does not remember who it was. */
        public static Entity getIgniter(HostEntity self) {
            return null;
        }
    }

    public static final class Boss {
        private Boss() {}

        public static BossBar getBossBar(HostEntity self) {
            return FightBar.of(() -> (HostWorld) self.getWorld(), "wither:" + self.getEntityId());
        }
    }
}
