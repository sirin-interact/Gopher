package gopher.live.recipe;

import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import gopher.boot.HostContext;
import gopher.boot.pack.Pack;
import gopher.gen.Crafted;
import gopher.gen.OpException;
import gopher.live.Live;
import gopher.synth.Missing;
import gopher.value.Values;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtJson;
import gopher.value.nbt.NbtWriter;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.Collections;
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import org.bukkit.Keyed;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.inventory.BlastingRecipe;
import org.bukkit.inventory.CampfireRecipe;
import org.bukkit.inventory.ComplexRecipe;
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
import org.bukkit.inventory.SmithingTrimRecipe;
import org.bukkit.inventory.SmokingRecipe;
import org.bukkit.inventory.StonecuttingRecipe;
import org.bukkit.inventory.TransmuteRecipe;
import org.bukkit.inventory.recipe.CookingBookCategory;
import org.bukkit.inventory.recipe.CraftingBookCategory;

/** The recipes of the version and those that plugins have added. */
public final class Recipes {
    private static final String REGISTRY = "recipe";
    private static final String TAG = "#";
    /** Stands for a recipe of the game that comes back. */
    private static final String USUAL = "usual";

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

    /** What is removed from it is removed from the game. */
    public Iterator<Recipe> iterator() {
        Iterator<Recipe> all = all().iterator();
        return new Iterator<>() {
            private Recipe last;

            @Override
            public boolean hasNext() {
                return all.hasNext();
            }

            @Override
            public Recipe next() {
                last = all.next();
                return last;
            }

            @Override
            public void remove() {
                if (last == null) {
                    throw new IllegalStateException("no recipe was read since the last removal");
                }
                Recipes.this.remove(((Keyed) last).getKey());
                last = null;
            }
        };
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
            boolean brewing = NewerRecipes.isBrewing(recipe);
            boolean known = usual.get(key) == recipe && (brewing || recipe instanceof ComplexRecipe);
            if (brewing && !known) {
                Live.core().recipeMix(key.toString(), NbtWriter.network(NewerRecipes.of(recipe)));
            } else {
                Live.core().recipeAdd(key.toString(),
                        NbtWriter.network(known ? Compound.of("type", USUAL) : RecipeForms.of(recipe)));
            }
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

    public boolean add(NamespacedKey key, JsonObject form) {
        Recipe recipe = read(key, form);
        return recipe != null && add(recipe);
    }

    public boolean remove(NamespacedKey key) {
        Recipe recipe = recipes.get(key);
        if (recipe == null) {
            return false;
        }
        try {
            if (NewerRecipes.isBrewing(recipe) && usual.get(key) != recipe) {
                Live.core().recipeMix(key.toString(), null);
            } else {
                Live.core().recipeRemove(key.toString());
            }
        } catch (OpException e) {
            Live.requireRefusal(e);
            return false;
        }
        return recipes.remove(key) != null;
    }

    /** The recipe for what lies in a grid, or null. */
    public Recipe crafting(ItemStack[] grid) {
        return crafted(ask(checked(grid)).recipe());
    }

    /** The recipe for what lies on a smithing table, or null. */
    public Recipe forged(ItemStack template, ItemStack base, ItemStack addition) {
        return crafted(ask(template, base, addition).recipe());
    }

    /** Whether one of these recipes takes an item. */
    public boolean cooks(Class<? extends CookingRecipe<?>> kind, ItemStack item) {
        return all().stream().anyMatch(recipe -> kind.isInstance(recipe) && kind.cast(recipe).getInputChoice().test(item));
    }

    private static Crafted ask(ItemStack... grid) {
        return Live.core().recipeCraft(Arrays.stream(grid).map(Stacks::toWire).toList());
    }

    /** Three items are a smithing table for the core. */
    private static ItemStack[] checked(ItemStack[] grid) {
        if (grid.length == 3) {
            throw new IllegalArgumentException("a grid has 4 or 9 places");
        }
        return grid;
    }

    /** The recipe with this name, which may be one that nobody else can see, or null for no name. */
    public Recipe crafted(String name) {
        if (name.isEmpty()) {
            return null;
        }
        NamespacedKey key = NamespacedKey.fromString(name);
        Recipe known = recipes.get(key);
        return known != null ? known : new WorkedRecipe(key);
    }

    public ItemCraftResult craft(ItemStack[] grid) {
        Crafted made = ask(checked(grid));
        return Crafting.craft(made.recipe().isEmpty() ? null : Stacks.fromWire(made.result()), grid);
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
        String type = text(form, "type");
        String kind = type.substring(type.indexOf(':') + 1);
        return switch (kind) {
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
            case "crafting_transmute" -> described(new TransmuteRecipe(key, result(form).getType(),
                    choice(form.get("input")), choice(form.get("material"))), form);
            case "smithing_trim" -> new SmithingTrimRecipe(key, choice(form.get("template")), choice(form.get("base")),
                    choice(form.get("addition")), Registry.TRIM_PATTERN.get(NamespacedKey.fromString(text(form, "pattern"))));
            case "brewing" -> NewerRecipes.areKnown() ? NewerRecipes.read(key, form) : null;
            default -> kind.startsWith("crafting_") ? new WorkedRecipe(key) : null;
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
        return result(form.get("result"));
    }

    static ItemStack result(JsonElement form) {
        return Stacks.fromForeign(form.isJsonPrimitive() ? Compound.of("id", form.getAsString())
                : (Compound) NbtJson.fromJson(form));
    }

    /** The name of an item, that of a tag, or a list of names. */
    static RecipeChoice choice(JsonElement ingredient) {
        if (ingredient == null) {
            return RecipeChoice.empty(); // smithing needs neither a template nor an addition
        }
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
