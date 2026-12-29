package gopher.live.recipe;

import gopher.value.item.Stacks;
import java.util.ArrayList;
import java.util.List;
import org.bukkit.Material;
import org.bukkit.inventory.ItemCraftResult;
import org.bukkit.inventory.ItemStack;

/** What crafting leaves in a grid. */
final class Crafting {
    private Crafting() {}

    private static boolean isEmpty(ItemStack item) {
        return item == null || item.isEmpty();
    }

    /** One of everything is used up when something was made. Buckets and bottles stay. */
    static ItemCraftResult craft(ItemStack made, ItemStack[] grid) {
        ItemStack[] rest = new ItemStack[grid.length];
        List<ItemStack> overflow = new ArrayList<>();
        for (int i = 0; i < grid.length; i++) {
            ItemStack left = isEmpty(grid[i]) ? Stacks.empty() : grid[i].clone();
            if (made != null && !left.isEmpty()) {
                Material kept = left.getType().getCraftingRemainingItem();
                left.setAmount(left.getAmount() - 1);
                if (kept != null && left.isEmpty()) {
                    left = Stacks.of(kept, 1);
                } else if (kept != null) {
                    overflow.add(Stacks.of(kept, 1));
                }
            }
            rest[i] = left;
        }
        ItemStack result = made == null ? Stacks.empty() : made;
        return new ItemCraftResult() {
            @Override
            public ItemStack getResult() {
                return result;
            }

            @Override
            public ItemStack[] getResultingMatrix() {
                return rest;
            }

            @Override
            public List<ItemStack> getOverflowItems() {
                return overflow;
            }
        };
    }
}
