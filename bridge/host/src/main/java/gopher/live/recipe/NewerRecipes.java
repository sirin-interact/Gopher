package gopher.live.recipe;

import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import gopher.boot.HostContext;
import gopher.value.nbt.Compound;
import java.util.ArrayList;
import java.util.List;
import java.util.TreeSet;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.inventory.BrewingRecipe;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.Recipe;
import org.bukkit.inventory.RecipeChoice;
import org.bukkit.inventory.meta.PotionMeta;
import org.bukkit.potion.PotionType;

/** Brewing recipes, which older versions of the API do not have. Nothing but {@link #isBrewing} may be used there. */
final class NewerRecipes {
    private static final String TYPE = "org.bukkit.inventory.BrewingRecipe";

    private NewerRecipes() {}

    static boolean areKnown() {
        return HostContext.current().synthesizer().exists(TYPE);
    }

    static boolean isBrewing(Recipe recipe) {
        return recipe.getClass().getName().equals(TYPE);
    }

    static Compound of(Recipe recipe) {
        BrewingRecipe brewing = (BrewingRecipe) recipe;
        return RecipeForms.mix(brewing.getInput(), brewing.getIngredient(), brewing.getResult());
    }

    static NamespacedKey key(Recipe recipe) {
        return ((BrewingRecipe) recipe).getKey();
    }

    static Recipe read(NamespacedKey key, JsonObject form) {
        JsonObject input = form.getAsJsonObject("input");
        RecipeChoice bottles = Recipes.choice(input.get("item"));
        if (input.has("potion_contents") && input.getAsJsonObject("potion_contents").has("potions")) {
            List<ItemStack> filled = new ArrayList<>();
            for (Material bottle : ((RecipeChoice.MaterialChoice) bottles).getChoices()) {
                potions(input.getAsJsonObject("potion_contents").get("potions")).forEach(potion ->
                        filled.add(bottle(bottle, potion)));
            }
            bottles = new RecipeChoice.ExactChoice(filled);
        }
        return new BrewingRecipe(key, Recipes.result(form.get("output")), bottles,
                Recipes.choice(form.getAsJsonObject("reagent").get("item")));
    }

    private static Iterable<String> potions(JsonElement wanted) {
        if (wanted instanceof JsonArray names) {
            return names.asList().stream().map(JsonElement::getAsString).toList();
        }
        String name = wanted.getAsString();
        return name.startsWith("#")
                ? new TreeSet<>(HostContext.current().pack().tags("potion").get(name.substring(1))) : List.of(name);
    }

    private static ItemStack bottle(Material material, String potion) {
        ItemStack bottle = ItemStack.of(material);
        PotionType type = Registry.POTION.get(NamespacedKey.fromString(potion));
        bottle.editMeta(PotionMeta.class, meta -> meta.setBasePotionType(type));
        return bottle;
    }
}
