package gopher.live.entity;

import gopher.live.Live;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import org.bukkit.entity.Entity;
import org.bukkit.entity.FishHook;
import org.bukkit.inventory.EquipmentSlot;

/** The bobber of a fishing rod. What a plugin decides about it is one value of the core. */
public final class HookTraits {
    private static final String HOOK = "hook";
    private static final double BITES = 1 / 500.0;
    private static final double BITES_IN_RAIN = 1 / 300.0;
    private static final String CHANCE = "Gopher.BiteChance";

    private HookTraits() {}

    private static Compound now(HostEntity self) {
        return (Compound) self.field(HOOK);
    }

    private static int number(HostEntity self, String name) {
        return now(self).integer(name, 0);
    }

    private static float angle(HostEntity self, String name) {
        return (float) now(self).decimal(name, 0);
    }

    private static void set(HostEntity self, String name, Object value) {
        self.field(HOOK, Compound.of(name, value));
    }

    private static void range(HostEntity self, String least, Number from, String most, Number to, boolean right) {
        if (!right) {
            throw new IllegalArgumentException("nothing is between " + from + " and " + to);
        }
        self.field(HOOK, Compound.builder().put(least, from).put(most, to).build());
    }

    public static int getMinWaitTime(HostEntity self) {
        return number(self, "waitLeast");
    }

    public static int getMaxWaitTime(HostEntity self) {
        return number(self, "waitMost");
    }

    public static void setMinWaitTime(HostEntity self, int ticks) {
        range(self, "waitLeast", ticks, "waitMost", getMaxWaitTime(self), ticks >= 0 && ticks <= getMaxWaitTime(self));
    }

    public static void setMaxWaitTime(HostEntity self, int ticks) {
        range(self, "waitLeast", getMinWaitTime(self), "waitMost", ticks, ticks >= getMinWaitTime(self));
    }

    public static void setWaitTime(HostEntity self, int least, int most) {
        range(self, "waitLeast", least, "waitMost", most, least >= 0 && most >= least);
    }

    public static int getMinLureTime(HostEntity self) {
        return number(self, "lureLeast");
    }

    public static int getMaxLureTime(HostEntity self) {
        return number(self, "lureMost");
    }

    public static void setMinLureTime(HostEntity self, int ticks) {
        range(self, "lureLeast", ticks, "lureMost", getMaxLureTime(self), ticks >= 0 && ticks <= getMaxLureTime(self));
    }

    public static void setMaxLureTime(HostEntity self, int ticks) {
        range(self, "lureLeast", getMinLureTime(self), "lureMost", ticks, ticks >= getMinLureTime(self));
    }

    public static void setLureTime(HostEntity self, int least, int most) {
        range(self, "lureLeast", least, "lureMost", most, least >= 0 && most >= least);
    }

    public static float getMinLureAngle(HostEntity self) {
        return angle(self, "angleLeast");
    }

    public static float getMaxLureAngle(HostEntity self) {
        return angle(self, "angleMost");
    }

    public static void setMinLureAngle(HostEntity self, float degrees) {
        range(self, "angleLeast", degrees, "angleMost", getMaxLureAngle(self), degrees <= getMaxLureAngle(self));
    }

    public static void setMaxLureAngle(HostEntity self, float degrees) {
        range(self, "angleLeast", getMinLureAngle(self), "angleMost", degrees, degrees >= getMinLureAngle(self));
    }

    public static void setLureAngle(HostEntity self, float least, float most) {
        range(self, "angleLeast", least, "angleMost", most, least <= most);
    }

    public static float getMaxFishHookDistance(HostEntity self) {
        return angle(self, "reach");
    }

    public static void setMaxFishHookDistance(HostEntity self, float blocks) {
        set(self, "reach", blocks);
    }

    public static boolean getApplyLure(HostEntity self) {
        return now(self).flag("lure", true);
    }

    public static void setApplyLure(HostEntity self, boolean applies) {
        set(self, "lure", Nbt.flag(applies));
    }

    public static boolean isSkyInfluenced(HostEntity self) {
        return now(self).flag("sky", true);
    }

    public static void setSkyInfluenced(HostEntity self, boolean influenced) {
        set(self, "sky", Nbt.flag(influenced));
    }

    public static boolean isRainInfluenced(HostEntity self) {
        return now(self).flag("rain", true);
    }

    public static void setRainInfluenced(HostEntity self, boolean influenced) {
        set(self, "rain", Nbt.flag(influenced));
    }

    /** The API itself says that the game no longer goes by it. */
    public static double getBiteChance(HostEntity self) {
        return self.field(CHANCE) instanceof Number chance ? chance.doubleValue()
                : self.getWorld().hasStorm() ? BITES_IN_RAIN : BITES;
    }

    public static void setBiteChance(HostEntity self, double chance) {
        if (!(chance >= 0 && chance <= 1)) {
            throw new IllegalArgumentException("the chance of a bite is between 0 and 1, not " + chance);
        }
        self.field(CHANCE, chance);
    }

    public static boolean isInOpenWater(HostEntity self) {
        return now(self).flag("open", true);
    }

    public static Entity getHookedEntity(HostEntity self) {
        return Live.entities().byId(now(self).integer("on", Entities.NOBODY));
    }

    public static void setHookedEntity(HostEntity self, Entity entity) {
        set(self, "on", Entities.idOf(entity));
    }

    public static boolean pullHookedEntity(HostEntity self) {
        return self.did("tug", Compound.EMPTY);
    }

    public static FishHook.HookState getState(HostEntity self) {
        Compound now = now(self);
        return now.integer("on", Entities.NOBODY) != Entities.NOBODY ? FishHook.HookState.HOOKED_ENTITY
                : now.flag("swims", false) ? FishHook.HookState.BOBBING : FishHook.HookState.UNHOOKED;
    }

    public static int getWaitTime(HostEntity self) {
        return number(self, "waiting");
    }

    public static void setWaitTime(HostEntity self, int ticks) {
        set(self, "waiting", Math.max(ticks, 0));
    }

    public static int getTimeUntilBite(HostEntity self) {
        return number(self, "coming");
    }

    public static void setTimeUntilBite(HostEntity self, int ticks) {
        if (ticks < 1) {
            throw new IllegalArgumentException("a fish cannot bite in " + ticks + " ticks");
        }
        set(self, "coming", ticks);
    }

    public static void resetFishingState(HostEntity self) {
        set(self, "waiting", 0);
    }

    /** What the rod wears off belongs to the core. */
    public static int retrieve(HostEntity self, EquipmentSlot hand) {
        if (hand != EquipmentSlot.HAND && hand != EquipmentSlot.OFF_HAND) {
            throw new IllegalArgumentException("a rod is in a hand, not in " + hand);
        }
        return self.did("reel", hand == EquipmentSlot.OFF_HAND ? 1 : 0) ? 1 : 0;
    }
}
