package gopher.value.item;

import gopher.value.Values;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.util.List;
import org.bukkit.inventory.ItemStack;

/** What the game does with a stack in the hand. */
public final class ItemUse {
    private static final int TICKS_PER_SECOND = 20;
    private static final int AS_LONG_AS_WANTED = 72000;

    private ItemUse() {}

    static int duration(HostStack stack) {
        if (stack.component("minecraft:consumable") instanceof Compound consumable) {
            return (int) (consumable.decimal("consume_seconds", 1.6f) * TICKS_PER_SECOND);
        }
        List<String> classes = stack.kind().classes();
        if (classes.contains("SpyglassItem")) {
            return 1200;
        }
        if (classes.contains("BrushItem") || classes.contains("BundleItem")) {
            return 200;
        }
        boolean held = classes.contains("ProjectileWeaponItem") || classes.contains("TridentItem")
                || stack.component("minecraft:blocks_attacks") != null
                || stack.component("minecraft:kinetic_weapon") != null;
        return held ? AS_LONG_AS_WANTED : 0;
    }

    /** Whether an anvil takes the material to repair the stack. */
    public static boolean isRepairableBy(HostStack stack, ItemStack material) {
        if (!(stack.component("minecraft:repairable") instanceof Compound repairable) || material.isEmpty()) {
            return false;
        }
        String wanted = Stacks.unwrap(material).kind().name();
        Object items = repairable.get("items");
        if (items instanceof String name) {
            return name.startsWith("#")
                    ? Values.current().host().pack().tags("item").get(name.substring(1)).contains(wanted)
                    : name.equals(wanted);
        }
        return Nbt.elements(items).contains(wanted);
    }
}
