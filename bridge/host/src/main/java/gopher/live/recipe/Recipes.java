package gopher.live.recipe;

import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import gopher.boot.HostContext;
import gopher.boot.pack.Pack;
import gopher.gen.OpException;
import gopher.live.Live;
import gopher.synth.Missing;
import gopher.value.Values;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtJson;
import gopher.value.nbt.NbtWriter;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import org.bukkit.Keyed;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.inventory.BlastingRecipe;
import org.bukkit.inventory.CampfireRecipe;
import org.bukkit.inventory.CookingRecipe;
import org.bukkit.inventory.CraftingRecipe;
import org.bukkit.inventory.FurnaceRecipe;
import org.bukkit.inventory.ItemCraftResult;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.Recipe;
import org.bukkit.inventory.RecipeChoice;
import org.bukkit.inventory.ShapedRecipe;
import org.bukkit.inventory.ShapelessRecipe;
import org.bukkit.inventory.SmithingTransformRecipe;
import org.bukkit.inventory.SmokingRecipe;
import org.bukkit.inventory.StonecuttingRecipe;
import org.bukkit.inventory.recipe.CookingBookCategory;
import org.bukkit.inventory.recipe.CraftingBookCategory;

/**
 * The recipes of the version and those that plugins have added. Those that the game works out itself have no form in
 * the API and are left out.
 */
public final class Recipes {
    private static final String REGISTRY = "recipe";
    private static final String TAG = "#";

    private final Map<NamespacedKey, Recipe> recipes = Collections.synchronizedMap(new LinkedHashMap<>());

    /** What the version and the datapacks bring. */
    private Map<NamespacedKey, Recipe> usual;

    public Recipes() {
        recipes.putAll(files());
        usual = Map.copyOf(recipes);
    }

    private static Map<NamespacedKey, Recipe> files() {
        Map<NamespacedKey, Recipe> found = new LinkedHashMap<>();
        Pack pack = HostContext.current().pack();
        for (String name : pack.keys(REGISTRY)) {
            NamespacedKey key = NamespacedKey.fromString(name);
            try {
                Recipe recipe = read(key, pack.element(REGISTRY, name));
                if (recipe != null) {
                    found.put(key, recipe);
                }
            } catch (RuntimeException e) {
                Live.logger().fine("Plugins do not see the recipe " + name + " of a datapack: " + e); // the server has said what is wrong
            }
        }
        return found;
    }

    /** Follows the datapacks. What plugins have added and removed stays so. */
    public void renew() {
        Map<NamespacedKey, Recipe> now = files();
        synchronized (recipes) {
            Map<NamespacedKey, Recipe> added = new LinkedHashMap<>(recipes);
            added.entrySet().removeIf(entry -> usual.get(entry.getKey()) == entry.getValue());
            Map<NamespacedKey, Recipe> all = new LinkedHashMap<>(now);
            usual.keySet().stream().filter(key -> !recipes.containsKey(key)).forEach(all::remove);
            all.putAll(added);
            recipes.clear();
            recipes.putAll(all);
        }
        usual = Map.copyOf(now);
    }

    public Collection<Recipe> all() {
        synchronized (recipes) {
            return List.copyOf(recipes.values());
        }
    }

    /** Answers whether the core knows recipes of this type. */
    public boolean add(Recipe recipe) {
        if (!(recipe instanceof Keyed keyed)) {
            throw new IllegalArgumentException("a recipe needs a key");
        }
        NamespacedKey key = keyed.getKey();
        if (recipes.containsKey(key)) {
            throw new IllegalStateException("there is a recipe with the key " + key + " already");
        }
        try {
            Live.core().recipeAdd(key.toString(), NbtWriter.network(RecipeForms.of(recipe)));
        } catch (OpException e) {
            Live.requireRefusal(e);
            return false;
        } catch (UnsupportedOperationException e) {
            Missing.refused(e);
            return false;
        }
        recipes.put(key, recipe);
        return true;
    }

    public boolean remove(NamespacedKey key) {
        if (!recipes.containsKey(key)) {
            return false;
        }
        try {
            Live.core().recipeRemove(key.toString());
        } catch (OpException e) {
            Live.requireRefusal(e);
            return false;
        }
        return recipes.remove(key) != null;
    }

    /** The recipe for what lies in a grid, or null. */
    public Recipe crafting(ItemStack[] grid) {
        return Crafting.find(all(), grid);
    }

    public ItemCraftResult craft(ItemStack[] grid) {
        return Crafting.craft(crafting(grid), grid);
    }

    public void clear() {
        keys().forEach(this::remove);
    }

    /** Those of the version come back and all others go. */
    public void reset() {
        keys().stream().filter(key -> recipes.get(key) != usual.get(key)).forEach(this::remove);
        usual.forEach((key, recipe) -> {
            if (!recipes.containsKey(key)) {
                add(recipe);
            }
        });
    }

    private List<NamespacedKey> keys() {
        synchronized (recipes) {
            return List.copyOf(recipes.keySet());
        }
    }

    public Recipe byKey(NamespacedKey key) {
        return recipes.get(key);
    }

    /** Recipes for this item, whatever the amount. */
    public List<Recipe> resultingIn(ItemStack item) {
        List<Recipe> found = new ArrayList<>();
        for (Recipe recipe : all()) {
            if (recipe.getResult().isSimilar(item)) {
                found.add(recipe);
            }
        }
        return found;
    }

    private static Recipe read(NamespacedKey key, JsonObject form) {
        String kind = text(form, "type");
        return switch (kind.substring(kind.indexOf(':') + 1)) {
            case "crafting_shaped" -> described(shaped(key, form), form);
            case "crafting_shapeless" -> described(shapeless(key, form), form);
            case "smelting" -> described(new FurnaceRecipe(key, result(form), choice(form.get("ingredient")),
                    experience(form), time(form, 200)), form);
            case "blasting" -> described(new BlastingRecipe(key, result(form), choice(form.get("ingredient")),
                    experience(form), time(form, 100)), form);
            case "smoking" -> described(new SmokingRecipe(key, result(form), choice(form.get("ingredient")),
                    experience(form), time(form, 100)), form);
            case "campfire_cooking" -> described(new CampfireRecipe(key, result(form), choice(form.get("ingredient")),
                    experience(form), time(form, 100)), form);
            case "stonecutting" -> {
                StonecuttingRecipe recipe = new StonecuttingRecipe(key, result(form), choice(form.get("ingredient")));
                recipe.setGroup(text(form, "group"));
                yield recipe;
            }
            case "smithing_transform" -> new SmithingTransformRecipe(key, result(form), choice(form.get("template")),
                    choice(form.get("base")), choice(form.get("addition")));
            default -> null;
        };
    }

    private static ShapedRecipe shaped(NamespacedKey key, JsonObject form) {
        ShapedRecipe recipe = new ShapedRecipe(key, result(form));
        recipe.shape(form.getAsJsonArray("pattern").asList().stream().map(JsonElement::getAsString)
                .toArray(String[]::new));
        form.getAsJsonObject("key").asMap().forEach((letter, ingredient) ->
                recipe.setIngredient(letter.charAt(0), choice(ingredient)));
        return recipe;
    }

    private static ShapelessRecipe shapeless(NamespacedKey key, JsonObject form) {
        ShapelessRecipe recipe = new ShapelessRecipe(key, result(form));
        form.getAsJsonArray("ingredients").forEach(ingredient -> recipe.addIngredient(choice(ingredient)));
        return recipe;
    }

    private static CraftingRecipe described(CraftingRecipe recipe, JsonObject form) {
        recipe.setGroup(text(form, "group"));
        recipe.setCategory(form.has("category")
                ? CraftingBookCategory.valueOf(text(form, "category").toUpperCase(Locale.ROOT))
                : CraftingBookCategory.MISC);
        return recipe;
    }

    private static CookingRecipe<?> described(CookingRecipe<?> recipe, JsonObject form) {
        recipe.setGroup(text(form, "group"));
        recipe.setCategory(form.has("category")
                ? CookingBookCategory.valueOf(text(form, "category").toUpperCase(Locale.ROOT))
                : CookingBookCategory.MISC);
        return recipe;
    }

    private static String text(JsonObject form, String name) {
        return form.has(name) ? form.get(name).getAsString() : "";
    }

    private static float experience(JsonObject form) {
        return form.has("experience") ? form.get("experience").getAsFloat() : 0;
    }

    private static int time(JsonObject form, int usual) {
        return form.has("cookingtime") ? form.get("cookingtime").getAsInt() : usual;
    }

    private static ItemStack result(JsonObject form) {
        return Stacks.fromForeign((Compound) NbtJson.fromJson(form.get("result")));
    }

    /** The name of an item, that of a tag, or a list of names. */
    private static RecipeChoice choice(JsonElement ingredient) {
        List<Material> materials = new ArrayList<>();
        if (ingredient instanceof JsonArray names) {
            names.forEach(name -> add(name.getAsString(), materials));
        } else {
            add(ingredient.getAsString(), materials);
        }
        return new RecipeChoice.MaterialChoice(materials);
    }

    private static void add(String name, List<Material> into) {
        if (name.startsWith(TAG)) {
            HostContext.current().pack().tags("item").get(name.substring(1)).forEach(item -> add(item, into));
        } else {
            into.add(Values.current().items().byName(name).material());
        }
    }
}
