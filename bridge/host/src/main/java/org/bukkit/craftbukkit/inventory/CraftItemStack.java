package org.bukkit.craftbukkit.inventory;

import gopher.value.item.Stacks;
import org.bukkit.inventory.ItemStack;

/**
 * The class of the stacks of a server, by the name that plugins look for. Server internals bring one of their own. Without
 * them, a stack of the game is only another copy that nobody can look into.
 */
public abstract class CraftItemStack extends ItemStack {
    protected CraftItemStack() {}

    public static Object asNMSCopy(ItemStack stack) {
        return asCraftCopy(stack);
    }

    public static CraftItemStack asCraftCopy(ItemStack stack) {
        return stack == null ? Stacks.empty() : Stacks.unwrap(stack).clone();
    }

    public static ItemStack asBukkitCopy(Object stack) {
        return asCraftCopy((ItemStack) stack);
    }
}
