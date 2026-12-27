package gopher.live.inventory;

import gopher.live.entity.HostEntity;
import gopher.synth.HostObject;

/** The price of a repair. A plugin sets it while the anvil shows what would come out. */
public final class AnvilTraits {
    private static final int USUAL_LIMIT = 40;

    /** What the view of an anvil keeps. */
    static final class Costs {
        private int levels;
        private int materials;
        private int most = USUAL_LIMIT;
    }

    private AnvilTraits() {}

    private static Costs costs(Object self) {
        return HostObject.stateOf(self);
    }

    /** The core has calculated a price. */
    public static void prepare(HostView view, int levels) {
        costs(view).levels = levels;
    }

    /** What the player has typed in, which only the core knows. */
    public static String getRenameText(HostView self) {
        return ((HostEntity) self.getPlayer()).field("anvilText") instanceof String text ? text : null;
    }

    public static int getRepairCost(Object self) {
        return costs(self).levels;
    }

    public static void setRepairCost(Object self, int levels) {
        costs(self).levels = levels;
    }

    public static int getRepairItemCountCost(Object self) {
        return costs(self).materials;
    }

    public static void setRepairItemCountCost(Object self, int materials) {
        costs(self).materials = materials;
    }

    public static int getMaximumRepairCost(Object self) {
        return costs(self).most;
    }

    public static void setMaximumRepairCost(Object self, int levels) {
        costs(self).most = levels;
    }
}
