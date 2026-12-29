package gopher.live.inventory;

import gopher.live.entity.HostEntity;
import gopher.synth.HostObject;
import org.bukkit.entity.HumanEntity;
import org.bukkit.inventory.Inventory;

/** The price of a repair, and the rules that count for the next ones. */
public final class AnvilTraits {
    private static final int LEVELS = 0;
    private static final int MATERIALS = 1;
    private static final int MOST = 2;
    private static final int BEYOND = 3;

    /** What the view and the inventory of an anvil share. While plugins are asked about an offer, their answer is in here. */
    public static final class Costs {
        private int[] asked;
    }

    private AnvilTraits() {}

    static Costs costsOf(Inventory top) {
        return top instanceof HostObject object && object.gopher$state() instanceof Costs shared ? shared : new Costs();
    }

    private static int get(Object self, int what) {
        int[] asked = HostObject.<Costs>stateOf(self).asked;
        return asked == null ? Numbers.at(self, what) : asked[what];
    }

    private static void set(Object self, int what, int value) {
        int[] asked = HostObject.<Costs>stateOf(self).asked;
        if (asked == null) {
            Numbers.set(self, what, value);
        } else {
            asked[what] = value;
        }
    }

    /** Runs something in which plugins change the cost, the materials, the limit and the rule for levels of an offer. */
    public static int[] ask(HostView view, int[] offer, Runnable question) {
        Costs costs = HostObject.stateOf(view);
        int[] before = costs.asked;
        costs.asked = offer;
        try {
            question.run();
            return offer;
        } finally {
            costs.asked = before;
        }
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
        return get(self, LEVELS);
    }

    public static void setRepairCost(Object self, int levels) {
        set(self, LEVELS, levels);
    }

    public static int getRepairItemCountCost(Object self) {
        return get(self, MATERIALS);
    }

    public static void setRepairItemCountCost(Object self, int materials) {
        set(self, MATERIALS, materials);
    }

    public static int getMaximumRepairCost(Object self) {
        return get(self, MOST);
    }

    public static void setMaximumRepairCost(Object self, int levels) {
        set(self, MOST, levels);
    }

    public static boolean bypassesEnchantmentLevelRestriction(Object self) {
        return get(self, BEYOND) != 0;
    }

    public static void bypassEnchantmentLevelRestriction(Object self, boolean on) {
        set(self, BEYOND, on ? 1 : 0);
    }
}
