package gopher.live.entity;

import com.destroystokyo.paper.entity.ai.VanillaGoal;
import gopher.live.FieldTable;
import gopher.live.Live;
import gopher.live.boss.HostRaid;
import gopher.live.boss.WorldFights;
import gopher.live.world.HostWorld;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.OfflinePlayer;
import org.bukkit.Raid;
import org.bukkit.Sound;
import org.bukkit.block.Block;
import org.bukkit.boss.BossBar;
import org.bukkit.boss.DragonBattle;
import org.bukkit.entity.AnimalTamer;
import org.bukkit.entity.CopperGolem;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Mob;
import org.bukkit.entity.Panda;

/** What only few kinds of animals and monsters have, as the game saves it. */
public final class WildTraits {
    private WildTraits() {}

    private static boolean bit(HostEntity self, String field, int mask) {
        return (self.integer(field, 0) & mask) != 0;
    }

    private static void bit(HostEntity self, String field, int mask, boolean on) {
        int others = self.integer(field, 0) & ~mask;
        self.field(field, (byte) (on ? others | mask : others));
    }

    /** A place in the world of an entity, or null. */
    private static Location place(HostEntity self, String field) {
        return self.field(field) instanceof int[] at && at.length == 3 ? new Location(self.getWorld(), at[0], at[1], at[2]) : null;
    }

    private static void place(HostEntity self, String field, Location at) {
        self.field(field, at == null ? Compound.EMPTY : new int[] {at.getBlockX(), at.getBlockY(), at.getBlockZ()});
    }

    private static OfflinePlayer player(Object id) {
        UUID known = FieldTable.uuid(id);
        return known == null ? null : Live.players().offline(known);
    }

    public static final class OfFox {
        private static final String FLAGS = "DATA_FLAGS_ID";
        private static final int SITS = 1;
        private static final int SLEEPS = 32;

        private OfFox() {}

        public static boolean isSitting(HostEntity self) {
            return bit(self, FLAGS, SITS);
        }

        public static void setSitting(HostEntity self, boolean sitting) {
            bit(self, FLAGS, SITS, sitting);
        }

        public static boolean isSleeping(HostEntity self) {
            return bit(self, FLAGS, SLEEPS);
        }

        public static AnimalTamer getFirstTrustedPlayer(HostEntity self) {
            return player(self.field("DATA_TRUSTED_ID_0"));
        }

        public static AnimalTamer getSecondTrustedPlayer(HostEntity self) {
            return player(self.field("DATA_TRUSTED_ID_1"));
        }

        /** The file has a list, in which nobody can come second alone. */
        private static void trust(HostEntity self, AnimalTamer first, AnimalTamer second) {
            if (first == null && second != null) {
                throw new IllegalStateException("a fox that trusts somebody second needs a first one");
            }
            List<Object> trusted = new ArrayList<>();
            for (AnimalTamer each : new AnimalTamer[] {first, second}) {
                if (each != null) {
                    trusted.add(FieldTable.stored(each.getUniqueId()));
                }
            }
            self.field("Trusted", trusted.isEmpty() ? Compound.EMPTY : trusted);
        }

        public static void setFirstTrustedPlayer(HostEntity self, AnimalTamer player) {
            trust(self, player, getSecondTrustedPlayer(self));
        }

        public static void setSecondTrustedPlayer(HostEntity self, AnimalTamer player) {
            trust(self, getFirstTrustedPlayer(self), player);
        }
    }

    public static final class OfPanda {
        private static final String FLAGS = "DATA_ID_FLAGS";
        private static final int SITS = 8;

        private OfPanda() {}

        public static boolean isSitting(HostEntity self) {
            return bit(self, FLAGS, SITS);
        }

        public static void setSitting(HostEntity self, boolean sitting) {
            bit(self, FLAGS, SITS, sitting);
        }

        /** Two genes only show when both of them are the same. */
        public static Panda.Gene getCombinedGene(HostEntity self) {
            Panda panda = (Panda) self;
            Panda.Gene main = panda.getMainGene();
            return main.isRecessive() && main != panda.getHiddenGene() ? Panda.Gene.NORMAL : main;
        }
    }

    /** A camel that sits has the time since when below zero. */
    public static final class OfCamel {
        private static final String SINCE = "LastPoseTick";

        private OfCamel() {}

        private static long since(HostEntity self) {
            return self.longInteger(SINCE, 0);
        }

        public static boolean isSitting(HostEntity self) {
            return since(self) < 0;
        }

        public static void setSitting(HostEntity self, boolean sitting) {
            if (sitting != isSitting(self)) {
                long now = Math.max(self.getWorld().getGameTime(), 1);
                self.field(SINCE, sitting ? -now : now);
            }
        }
    }

    public static final class OfTurtle {
        private static final String HOME = "home_pos";

        private OfTurtle() {}

        public static Location getHome(HostEntity self) {
            Location home = place(self, HOME);
            return home == null ? self.getLocation().toBlockLocation() : home;
        }

        public static void setHome(HostEntity self, Location at) {
            place(self, HOME, at);
        }

        public static boolean isGoingHome(HostMob self) {
            return Bukkit.getMobGoals().getRunningGoals(self).stream().anyMatch(goal -> goal.getKey().equals(VanillaGoal.TURTLE_GO_HOME));
        }

        public static boolean isLayingEgg(HostEntity self) {
            return self.flag("LAYING_EGG", false);
        }
    }

    public static final class OfVex {
        private static final String BOUND = "bound_pos";
        private static final String LIFE = "life_ticks";
        private static final String OWNER = "owner";

        private OfVex() {}

        public static Location getBound(HostEntity self) {
            return place(self, BOUND);
        }

        public static void setBound(HostEntity self, Location at) {
            place(self, BOUND, at);
        }

        public static boolean hasLimitedLifetime(HostEntity self) {
            return self.field(LIFE) instanceof Number;
        }

        public static void setLimitedLifetime(HostEntity self, boolean limited) {
            if (limited != hasLimitedLifetime(self)) {
                self.field(LIFE, limited ? 0 : Compound.EMPTY);
            }
        }

        public static void setLifeTicks(HostEntity self, int ticks) {
            self.field(LIFE, ticks);
        }

        /** Older names. */
        public static int getLifeTicks(HostEntity self) {
            return self.integer(LIFE, 0);
        }

        public static boolean hasLimitedLife(HostEntity self) {
            return hasLimitedLifetime(self);
        }

        public static Mob getSummoner(HostEntity self) {
            return getOwner(self) instanceof Mob mob ? mob : null;
        }

        public static void setSummoner(HostEntity self, Mob summoner) {
            setOwner(self, summoner);
        }

        public static LivingEntity getOwner(HostEntity self) {
            UUID owner = FieldTable.uuid(self.field(OWNER));
            return owner != null && Live.entities().byUuid(owner) instanceof LivingEntity being ? being : null;
        }

        public static void setOwner(HostEntity self, LivingEntity owner) {
            self.field(OWNER, FieldTable.stored(owner == null ? null : owner.getUniqueId()));
        }
    }

    public static final class OfPhantom {
        private static final String ANCHOR = "anchor_pos";

        private OfPhantom() {}

        public static Location getAnchorLocation(HostEntity self) {
            return place(self, ANCHOR);
        }

        public static void setAnchorLocation(HostEntity self, Location at) {
            place(self, ANCHOR, at);
        }
    }

    public static final class OfCreaking {
        private OfCreaking() {}

        public static Location getHome(HostEntity self) {
            return place(self, "home_pos");
        }
    }

    public static final class OfRaider {
        private static final String TARGET = "patrol_target";
        private static final String PATROLS = "Patrolling";
        private static final String RAID = "RaidId";
        private static final String OUTSIDE = "outside";

        private OfRaider() {}

        public static int getTicksOutsideRaid(HostEntity self) {
            return self.integer(OUTSIDE, 0);
        }

        public static void setTicksOutsideRaid(HostEntity self, int ticks) {
            self.field(OUTSIDE, ticks);
        }

        public static Block getPatrolTarget(HostEntity self) {
            Location at = place(self, TARGET);
            return at == null ? null : at.getBlock();
        }

        /** Only one that is on patrol has a target. */
        public static void setPatrolTarget(HostEntity self, Block at) {
            self.field(PATROLS, Nbt.flag(at != null));
            place(self, TARGET, at == null ? null : at.getLocation());
        }

        /** Illusioners have none. */
        public static Sound getCelebrationSound(HostEntity self) {
            Sound sound = Voices.of(self.getType(), "celebrate");
            if (sound == null) {
                throw new UnsupportedOperationException("the game has no sound for " + self.getType() + " to celebrate");
            }
            return sound;
        }

        public static Raid getRaid(HostEntity self) {
            return self.field(RAID) instanceof Number id
                    ? WorldFights.getRaid((HostWorld) self.getWorld(), id.intValue()) : null;
        }

        public static void setRaid(HostEntity self, Raid raid) {
            self.field(RAID, raid == null ? Compound.EMPTY : ((HostRaid) raid).getId());
        }
    }

    /** The beam of guardians. */
    public static final class OfGuardian {
        private static final String BEAM = "beam";
        private static final int FIRST = -10;

        private OfGuardian() {}

        private static int beam(HostEntity self, String what) {
            return self.field(BEAM) instanceof Compound beam ? beam.integer(what, 0) : 0;
        }

        public static boolean hasLaser(HostEntity self) {
            return self.integer("DATA_ID_ATTACK_TARGET", 0) != 0;
        }

        public static int getLaserDuration(HostEntity self) {
            return beam(self, "lasts");
        }

        public static int getLaserTicks(HostEntity self) {
            return beam(self, "ticks");
        }

        public static void setLaserTicks(HostEntity self, int ticks) {
            if (ticks < FIRST) {
                throw new IllegalArgumentException("a beam begins at " + FIRST + " and not at " + ticks);
            }
            if (hasLaser(self)) {
                self.field(BEAM, Compound.of("ticks", ticks));
            }
        }
    }

    public static final class OfDeadVillager {
        private static final String HEALER = "ConversionPlayer";

        private OfDeadVillager() {}

        public static OfflinePlayer getConversionPlayer(HostEntity self) {
            return player(self.field(HEALER));
        }

        public static void setConversionPlayer(HostEntity self, OfflinePlayer player) {
            self.field(HEALER, FieldTable.stored(player == null ? null : player.getUniqueId()));
        }
    }

    /** They turn into something else in the overworld, whatever is left of the time. */
    public static final class OfPiglin {
        private OfPiglin() {}

        public static boolean isConverting(HostEntity self) {
            return self.integer("TimeInOverworld", 0) > 0;
        }
    }

    public static final class OfCopperGolem {
        private static final String NEXT = "next_weather_age";
        private static final long UNSET = -1;
        private static final long WAXED = -2;

        private OfCopperGolem() {}

        public static CopperGolem.Oxidizing getOxidizing(HostEntity self) {
            long next = self.longInteger(NEXT, UNSET);
            return next == WAXED ? CopperGolem.Oxidizing.waxed() : next == UNSET ? CopperGolem.Oxidizing.unset()
                    : CopperGolem.Oxidizing.atTime(next);
        }

        public static void setOxidizing(HostEntity self, CopperGolem.Oxidizing oxidizing) {
            self.field(NEXT, oxidizing instanceof CopperGolem.Oxidizing.AtTime at ? at.time()
                    : oxidizing instanceof CopperGolem.Oxidizing.Waxed ? WAXED : UNSET);
        }
    }

    public static final class OfSulfurCube {
        private OfSulfurCube() {}

        public static boolean canExplode(HostEntity self) {
            return self.did("explosive", 0);
        }

        public static boolean ignite(HostEntity self, boolean always) {
            return self.did("explosive", 1);
        }
    }

    public static final class OfDragon {
        private OfDragon() {}

        public static int getDeathAnimationTicks(HostEntity self) {
            return self.integer("DragonDeathTime", 0);
        }

        public static DragonBattle getDragonBattle(HostEntity self) {
            return WorldFights.getEnderDragonBattle((HostWorld) self.getWorld());
        }

        public static BossBar getBossBar(HostEntity self) {
            DragonBattle battle = getDragonBattle(self);
            return battle == null ? null : battle.getBossBar();
        }

        /** Where it lands. */
        public static Location getPodium(HostEntity self) {
            DragonBattle battle = getDragonBattle(self);
            Location portal = battle == null ? null : battle.getEndPortalLocation();
            return portal == null ? new Location(self.getWorld(), 0, 0, 0) : portal;
        }
    }
}
