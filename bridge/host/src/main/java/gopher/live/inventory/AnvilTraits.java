package gopher.live.inventory;

import gopher.live.entity.HostEntity;
import gopher.synth.HostObject;
import org.bukkit.entity.HumanEntity;
import org.bukkit.inventory.Inventory;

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

    /** The view and the inventory of an anvil have the same prices. */
    static Costs costsOf(Inventory top) {
        return top instanceof HostObject object && object.gopher$state() instanceof Costs shared ? shared : new Costs();
    }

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

    /** The first player who looks into an anvil is the one who types. */
    public static final class OfInventory {
        private OfInventory() {}

        public static String getRenameText(HostInventory self) {
            for (HumanEntity player : self.getViewers()) {
                return player.getOpenInventory() instanceof HostView view ? AnvilTraits.getRenameText(view) : null;
            }
            return null;
        }

        public static int getRepairCostAmount(Object self) {
            return getRepairItemCountCost(self);
        }

        public static void setRepairCostAmount(Object self, int materials) {
            setRepairItemCountCost(self, materials);
        }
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
