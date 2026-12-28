package gopher.live.recipe;

import gopher.value.item.Stacks;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import org.bukkit.Material;
import org.bukkit.inventory.ItemCraftResult;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.Recipe;
import org.bukkit.inventory.RecipeChoice;
import org.bukkit.inventory.ShapedRecipe;
import org.bukkit.inventory.ShapelessRecipe;

/** Finds the recipe for what lies in a grid. */
final class Crafting {
    private static final int SIDE = 3;

    private Crafting() {}

    /** A grid has nine places, or four, row by row. Null when nothing comes of it. */
    static Recipe find(Iterable<Recipe> recipes, ItemStack[] grid) {
        int side = grid.length == SIDE * SIDE ? SIDE : 2;
        if (grid.length != side * side) {
            throw new IllegalArgumentException("a grid has 4 or 9 places, not " + grid.length);
        }
        for (Recipe recipe : recipes) {
            boolean fits = switch (recipe) {
                case ShapedRecipe shaped -> fits(shaped, grid, side);
                case ShapelessRecipe shapeless -> fits(shapeless, grid);
                default -> false;
            };
            if (fits) {
                return recipe;
            }
        }
        return null;
    }

    private static boolean isEmpty(ItemStack item) {
        return item == null || item.isEmpty();
    }

    private static boolean fits(ShapedRecipe recipe, ItemStack[] grid, int side) {
        String[] shape = recipe.getShape();
        for (int x = 0; x + shape[0].length() <= side; x++) {
            for (int y = 0; y + shape.length <= side; y++) {
                if (fits(recipe, grid, side, x, y, false) || fits(recipe, grid, side, x, y, true)) {
                    return true;
                }
            }
        }
        return false;
    }

    private static boolean fits(ShapedRecipe recipe, ItemStack[] grid, int side, int left, int top, boolean mirrored) {
        String[] shape = recipe.getShape();
        int width = shape[0].length();
        Map<Character, RecipeChoice> choices = recipe.getChoiceMap();
        for (int i = 0; i < grid.length; i++) {
            int x = i % side - left;
            int y = i / side - top;
            boolean inside = x >= 0 && y >= 0 && x < width && y < shape.length;
            RecipeChoice wanted = inside ? choices.get(shape[y].charAt(mirrored ? width - 1 - x : x)) : null;
            if (wanted == null ? !isEmpty(grid[i]) : isEmpty(grid[i]) || !wanted.test(grid[i])) {
                return false;
            }
        }
        return true;
    }

    private static boolean fits(ShapelessRecipe recipe, ItemStack[] grid) {
        List<ItemStack> left = new ArrayList<>();
        for (ItemStack item : grid) {
            if (!isEmpty(item)) {
                left.add(item);
            }
        }
        return left.size() == recipe.getChoiceList().size() && fits(recipe.getChoiceList(), 0, left);
    }

    /** One item may do for several ingredients, so all ways are tried. */
    private static boolean fits(List<RecipeChoice> choices, int next, List<ItemStack> left) {
        if (next == choices.size()) {
            return true;
        }
        for (int i = 0; i < left.size(); i++) {
            ItemStack item = left.get(i);
            if (choices.get(next).test(item)) {
                left.remove(i);
                boolean rest = fits(choices, next + 1, left);
                left.add(i, item);
                if (rest) {
                    return true;
                }
            }
        }
        return false;
    }

    /** One of everything is used up. Buckets and bottles stay. */
    static ItemCraftResult craft(Recipe recipe, ItemStack[] grid) {
        ItemStack[] rest = new ItemStack[grid.length];
        List<ItemStack> overflow = new ArrayList<>();
        for (int i = 0; i < grid.length; i++) {
            ItemStack left = isEmpty(grid[i]) ? Stacks.empty() : grid[i].clone();
            if (recipe != null && !left.isEmpty()) {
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
        ItemStack result = recipe == null ? Stacks.empty() : recipe.getResult();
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
