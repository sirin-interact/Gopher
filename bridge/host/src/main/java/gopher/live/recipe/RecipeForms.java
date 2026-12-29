package gopher.live.recipe;

import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import io.papermc.paper.registry.TypedKey;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import net.kyori.adventure.key.Key;
import org.bukkit.Material;
import org.bukkit.inventory.BlastingRecipe;
import org.bukkit.inventory.CampfireRecipe;
import org.bukkit.inventory.CookingRecipe;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.Recipe;
import org.bukkit.inventory.RecipeChoice;
import org.bukkit.inventory.ShapedRecipe;
import org.bukkit.inventory.ShapelessRecipe;
import org.bukkit.inventory.SmithingTransformRecipe;
import org.bukkit.inventory.SmithingTrimRecipe;
import org.bukkit.inventory.SmokingRecipe;
import org.bukkit.inventory.StonecuttingRecipe;
import org.bukkit.inventory.TransmuteRecipe;

/** Recipes of plugins in the form of a datapack. */
final class RecipeForms {
    private RecipeForms() {}

    /** Fails with an UnsupportedOperationException for what the core cannot carry out yet. */
    static Compound of(Recipe recipe) {
        Compound.Builder form = Compound.builder().put("result",
                recipe.getResult().isEmpty() ? null : Stacks.toTemplate(recipe.getResult()));
        switch (recipe) {
            case ShapedRecipe shaped -> shaped(shaped, form);
            case ShapelessRecipe shapeless -> form.put("type", "minecraft:crafting_shapeless")
                    .put("group", shapeless.getGroup()).put("category", name(shapeless.getCategory()))
                    .put("ingredients", shapeless.getChoiceList().stream().map(RecipeForms::ingredient).toList());
            case CookingRecipe<?> cooking -> form.put("type", typeOf(cooking)).put("group", cooking.getGroup())
                    .put("category", name(cooking.getCategory())).put("ingredient", ingredient(cooking.getInputChoice()))
                    .put("experience", cooking.getExperience()).put("cookingtime", cooking.getCookingTime());
            case StonecuttingRecipe cutting -> form.put("type", "minecraft:stonecutting").put("group", cutting.getGroup())
                    .put("ingredient", ingredient(cutting.getInputChoice()));
            case TransmuteRecipe turned -> form.put("type", "minecraft:crafting_transmute").put("group", turned.getGroup())
                    .put("category", name(turned.getCategory())).put("input", ingredient(turned.getInput()))
                    .put("material", ingredient(turned.getMaterial()));
            case SmithingTrimRecipe trim -> {
                if (trim.getTrimPattern() == null) {
                    throw new UnsupportedOperationException("trims without a pattern");
                }
                return Compound.builder().put("type", "minecraft:smithing_trim")
                        .put("template", ingredient(trim.getTemplate())).put("base", ingredient(trim.getBase()))
                        .put("addition", ingredient(trim.getAddition()))
                        .put("pattern", trim.getTrimPattern().getKey().toString()).build();
            }
            case SmithingTransformRecipe smithing -> form.put("type", "minecraft:smithing_transform")
                    .put("template", ingredient(smithing.getTemplate())).put("base", ingredient(smithing.getBase()))
                    .put("addition", ingredient(smithing.getAddition()));
            default -> throw new UnsupportedOperationException(
                    "recipes of the type " + recipe.getClass().getSimpleName());
        }
        return form.build();
    }

    static Compound mix(RecipeChoice input, RecipeChoice ingredient, ItemStack result) {
        return Compound.builder().put("input", ingredient(input)).put("ingredient", ingredient(ingredient))
                .put("result", Stacks.toTemplate(result)).build();
    }

    /** Letters without an ingredient stand for empty slots, which a datapack writes as spaces. */
    private static void shaped(ShapedRecipe recipe, Compound.Builder form) {
        Compound.Builder keys = Compound.builder();
        List<String> rows = new ArrayList<>(List.of(recipe.getShape()));
        for (Map.Entry<Character, RecipeChoice> entry : recipe.getChoiceMap().entrySet()) {
            Object ingredient = ingredient(entry.getValue());
            if (ingredient == null) {
                rows.replaceAll(row -> row.replace(entry.getKey(), ' '));
            } else {
                keys.put(entry.getKey().toString(), ingredient);
            }
        }
        form.put("type", "minecraft:crafting_shaped").put("group", recipe.getGroup())
                .put("category", name(recipe.getCategory())).put("pattern", trimmed(rows)).put("key", keys.build());
    }

    /** The game wants a pattern without empty rows and columns around it. */
    private static List<String> trimmed(List<String> rows) {
        List<String> left = new ArrayList<>(rows);
        while (!left.isEmpty() && left.getFirst().isBlank()) {
            left.removeFirst();
        }
        while (!left.isEmpty() && left.getLast().isBlank()) {
            left.removeLast();
        }
        while (!left.isEmpty() && left.stream().allMatch(row -> row.charAt(0) == ' ')) {
            left.replaceAll(row -> row.substring(1));
        }
        while (!left.isEmpty() && left.stream().allMatch(row -> row.charAt(row.length() - 1) == ' ')) {
            left.replaceAll(row -> row.substring(0, row.length() - 1));
        }
        return left;
    }

    private static String typeOf(CookingRecipe<?> recipe) {
        return switch (recipe) {
            case BlastingRecipe ignored -> "minecraft:blasting";
            case SmokingRecipe ignored -> "minecraft:smoking";
            case CampfireRecipe ignored -> "minecraft:campfire_cooking";
            default -> "minecraft:smelting";
        };
    }

    private static String name(Enum<?> category) {
        return category.name().toLowerCase(Locale.ROOT);
    }

    /** Null for a slot that stays empty. */
    private static Object ingredient(RecipeChoice choice) {
        return switch (choice) {
            case null -> null;
            case RecipeChoice.MaterialChoice materials ->
                    materials.getChoices().stream().map(Material::getKey).map(Object::toString).toList();
            case RecipeChoice.ExactChoice stacks ->
                    Compound.of("items", stacks.getChoices().stream().map(Stacks::toTemplate).toList());
            case RecipeChoice.ItemTypeChoice types ->
                    types.itemTypes().values().stream().map(TypedKey::key).map(Key::asString).toList();
            default -> {
                if (choice == RecipeChoice.empty()) {
                    yield null;
                }
                yield Compound.of("test", Choices.number(choice));
            }
        };
    }
}
