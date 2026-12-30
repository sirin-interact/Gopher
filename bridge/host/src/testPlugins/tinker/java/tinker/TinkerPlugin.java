package tinker;

import io.papermc.paper.event.block.BlockLockCheckEvent;
import io.papermc.paper.potion.PotionMix;
import java.util.Iterator;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.Keyed;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.block.Lockable;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.inventory.CraftItemEvent;
import org.bukkit.inventory.ComplexRecipe;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.Recipe;
import org.bukkit.inventory.RecipeChoice;
import org.bukkit.inventory.SmithingTransformRecipe;
import org.bukkit.inventory.SmithingTrimRecipe;
import org.bukkit.inventory.StonecuttingRecipe;
import org.bukkit.inventory.TransmuteRecipe;
import org.bukkit.inventory.meta.trim.TrimPattern;
import org.bukkit.plugin.java.JavaPlugin;

/** Adds the kinds of recipes that need more than the names of items. */
public final class TinkerPlugin extends JavaPlugin implements Listener {
    private static NamespacedKey key(String name) {
        return new NamespacedKey("tinker", name);
    }

    private static ItemStack named(Material material, String name) {
        ItemStack item = ItemStack.of(material);
        item.editMeta(meta -> meta.displayName(Component.text(name)));
        return item;
    }

    private static RecipeChoice of(Material material) {
        return new RecipeChoice.MaterialChoice(material);
    }

    private static RecipeChoice exactly(ItemStack item) {
        return new RecipeChoice.ExactChoice(item);
    }

    private static boolean isDust(ItemStack item) {
        return item.getType() == Material.SUGAR && item.hasItemMeta() && item.getItemMeta().hasDisplayName();
    }

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
        say("transmute", Bukkit.addRecipe(new TransmuteRecipe(key("gild"), Material.GOLDEN_SWORD,
                of(Material.IRON_SWORD), of(Material.GOLD_INGOT))));
        say("smithing", Bukkit.addRecipe(new SmithingTransformRecipe(key("wand"), named(Material.BLAZE_ROD, "Wand"),
                RecipeChoice.empty(), exactly(named(Material.STICK, "Twig")), of(Material.DIAMOND))));
        say("trim", Bukkit.addRecipe(new SmithingTrimRecipe(key("lace"), exactly(named(Material.STRING, "Lace")),
                of(Material.LEATHER_BOOTS), of(Material.GOLD_INGOT), TrimPattern.COAST)));
        say("cutting", Bukkit.addRecipe(new StonecuttingRecipe(key("gem"), ItemStack.of(Material.EMERALD),
                exactly(named(Material.STONE, "Geode")))));
        Bukkit.getPotionBrewer().addPotionMix(new PotionMix(key("tonic"), named(Material.HONEY_BOTTLE, "Tonic"),
                of(Material.GLASS_BOTTLE), PotionMix.createPredicateChoice(TinkerPlugin::isDust)));
        try {
            Bukkit.getPotionBrewer().addPotionMix(new PotionMix(key("tonic"), ItemStack.of(Material.DIRT),
                    of(Material.GLASS_BOTTLE), of(Material.DIRT)));
        } catch (IllegalArgumentException e) {
            say("twice", "refused");
        }
    }

    private static Recipe vanilla(String name) {
        return Bukkit.getRecipe(NamespacedKey.minecraft(name));
    }

    private static String kind(Recipe recipe) {
        return recipe == null ? "none" : recipe.getClass().getSimpleName();
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        int complex = 0;
        int all = 0;
        for (Iterator<Recipe> recipes = Bukkit.recipeIterator(); recipes.hasNext(); all++) {
            complex += recipes.next() instanceof ComplexRecipe ? 1 : 0;
        }
        say("counts", (all > 1400) + " " + (complex > 50));
        say("kinds", kind(vanilla("red_shulker_box")) + " " + (vanilla("firework_rocket") instanceof ComplexRecipe) + " "
                + ((SmithingTrimRecipe) vanilla("coast_armor_trim_smithing_template_smithing_trim")).getTrimPattern().getKey());
        ItemStack sword = named(Material.IRON_SWORD, "Old");
        ItemStack[] grid = {sword, ItemStack.of(Material.GOLD_INGOT), null, null};
        Recipe gild = Bukkit.getCraftingRecipe(grid, getServer().getWorlds().getFirst());
        ItemStack made = Bukkit.craftItem(grid, getServer().getWorlds().getFirst());
        say("gild", ((TransmuteRecipe) gild).getKey() + " " + made.getType() + " " + made.getItemMeta().hasDisplayName());
        ItemStack[] rocket = {ItemStack.of(Material.PAPER), ItemStack.of(Material.GUNPOWDER), null, null};
        say("rocket", Bukkit.getCraftingRecipe(rocket, getServer().getWorlds().getFirst()) instanceof ComplexRecipe);
        say("gone", Bukkit.removeRecipe(NamespacedKey.minecraft("firework_rocket")) + " "
                + (Bukkit.getCraftingRecipe(rocket, getServer().getWorlds().getFirst()) instanceof ComplexRecipe));
        for (Iterator<Recipe> recipes = Bukkit.recipeIterator(); recipes.hasNext();) {
            if (recipes.next() instanceof Keyed keyed && keyed.getKey().getKey().equals("golden_apple")) {
                recipes.remove();
            }
        }
        say("taken", Bukkit.getRecipe(NamespacedKey.minecraft("golden_apple")) + " " + Bukkit.getRecipesFor(ItemStack.of(Material.GOLDEN_APPLE)).size());
        give((Player) sender, named(Material.STICK, "Twig"), named(Material.STONE, "Geode"), named(Material.SUGAR, "Dust"),
                named(Material.IRON_SWORD, "Old"));
        return true;
    }

    private static void give(Player player, ItemStack... items) {
        player.getInventory().addItem(items);
    }

    @EventHandler
    public void onCraft(CraftItemEvent event) {
        say("craft", kind(event.getRecipe()) + " " + event.getAction() + " " + event.getRecipe().getResult().getType());
    }

    /** A diamond opens every lock, a stick none. */
    @EventHandler
    public void onLock(BlockLockCheckEvent event) {
        Material key = event.getKeyItem().getType();
        say("lock", ((Lockable) event.getBlockState()).isLocked() + " " + key + " " + event.getResult());
        if (key == Material.DIAMOND) {
            event.setKeyItem(named(Material.GOLD_INGOT, "Key"));
        } else if (key == Material.STICK) {
            event.denyWithMessageAndSound(Component.text("No sticks here"), null);
        }
    }

    private void say(String what, Object value) {
        getLogger().info("CHECK " + what + "=" + value);
    }
}
