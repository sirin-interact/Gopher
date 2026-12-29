package gopher.live.recipe;

import gopher.value.item.Stacks;
import org.bukkit.NamespacedKey;
import org.bukkit.inventory.ComplexRecipe;
import org.bukkit.inventory.CraftingRecipe;
import org.bukkit.inventory.ItemStack;

/** A recipe whose result depends on what lies in the grid, so that nobody can say more than its name. */
public final class WorkedRecipe extends CraftingRecipe implements ComplexRecipe {
    WorkedRecipe(NamespacedKey key) {
        super(key, Stacks.empty());
    }
}
