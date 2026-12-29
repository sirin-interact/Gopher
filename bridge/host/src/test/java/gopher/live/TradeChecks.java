package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.player;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.same;

import gopher.gen.Crafted;
import gopher.value.item.Stacks;
import java.util.Collection;
import java.util.List;
import java.util.Random;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.block.Block;
import org.bukkit.block.Chest;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Player;
import org.bukkit.entity.Villager;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.ItemCraftResult;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.Merchant;
import org.bukkit.inventory.MerchantInventory;
import org.bukkit.inventory.MerchantRecipe;
import org.bukkit.inventory.ShapedRecipe;
import org.bukkit.inventory.ShapelessRecipe;
import org.bukkit.loot.LootContext;
import org.bukkit.loot.LootTable;
import org.bukkit.loot.LootTables;

/** Merchants, loot tables and crafting without a window. */
@SuppressWarnings("deprecation")
final class TradeChecks {
    private TradeChecks() {}

    private static MerchantRecipe offer(Material price, int amount, Material result) {
        MerchantRecipe offer = new MerchantRecipe(new ItemStack(result), 1, 8, true, 5, 0.05F);
        offer.addIngredient(new ItemStack(price, amount));
        return offer;
    }

    private static void sells(Merchant merchant) {
        MerchantRecipe second = offer(Material.STICK, 7, Material.BREAD);
        second.addIngredient(new ItemStack(Material.PAPER));
        merchant.setRecipes(List.of(offer(Material.EMERALD, 3, Material.DIAMOND), second));
        same(2, merchant.getRecipeCount());
        MerchantRecipe first = merchant.getRecipe(0);
        same(new ItemStack(Material.DIAMOND), first.getResult());
        same(List.of(new ItemStack(Material.EMERALD, 3)), first.getIngredients());
        same(List.of(1, 8, 5), List.of(first.getUses(), first.getMaxUses(), first.getVillagerExperience()));
        same(2, merchant.getRecipes().get(1).getIngredients().size());
        merchant.getRecipes().forEach(offer -> offer.setUses(0));
        same(0, merchant.getRecipe(0).getUses());
        merchant.setRecipe(1, offer(Material.DIRT, 1, Material.GRAVEL));
        same(Material.GRAVEL, merchant.getRecipes().get(1).getResult().getType());
        fails(IndexOutOfBoundsException.class, () -> merchant.getRecipe(2));
        fails(IllegalArgumentException.class, () ->
                merchant.setRecipes(List.of(new MerchantRecipe(new ItemStack(Material.STONE), 1))));
        merchant.setRecipes(List.of());
        same(List.of(), merchant.getRecipes());
    }

    public static void villagersAndShopsSell() {
        sells(Bukkit.createMerchant("Shop"));
        Villager villager = world().spawn(world().getSpawnLocation(), Villager.class);
        sells(villager);
        villager.remove();
        same(List.of(), villager.getRecipes());
        holds(!villager.isTrading(), "nobody trades with the dead");
    }

    public static void shopsHaveCustomers() {
        Player alice = player("Alice");
        Merchant shop = Bukkit.createMerchant("Shop");
        shop.setRecipes(List.of(offer(Material.EMERALD, 1, Material.DIAMOND), offer(Material.DIRT, 1, Material.GRAVEL)));
        holds(!shop.isTrading() && shop.getTrader() == null, "nobody yet");
        InventoryView view = alice.openMerchant(shop, true);
        same(InventoryType.MERCHANT, view.getType());
        same("Shop", view.getTitle());
        same(alice, shop.getTrader());
        MerchantInventory window = (MerchantInventory) view.getTopInventory();
        same(shop, window.getMerchant());
        core.extras().choose(alice.getEntityId(), 1);
        same(1, window.getSelectedRecipeIndex());
        same(Material.GRAVEL, window.getSelectedRecipe().getResult().getType());
        core.extras().sell(-10 - (int) core.extras().shops() + 1, 0);
        alice.closeInventory();
        holds(!shop.isTrading(), "she is gone");
    }

    public static void lootComesFromTheCore() {
        Player alice = player("Alice");
        same(null, Bukkit.getLootTable(new NamespacedKey("rules", "nothing")));
        LootTable table = LootTables.SIMPLE_DUNGEON.getLootTable();
        same(LootTables.SIMPLE_DUNGEON.getKey(), table.getKey());
        same(table, Bukkit.getLootTable(table.getKey()));
        LootContext context = new LootContext.Builder(alice.getLocation()).luck(2).killer(alice).build();
        Collection<ItemStack> loot = table.populateLoot(new Random(5), context);
        same(List.of(new ItemStack(Material.STONE, 3), new ItemStack(Material.DIRT)), List.copyOf(loot));
        holds(core.sent().getLast().contains("chests/simple_dungeon") && core.sent().getLast().endsWith(alice.getEntityId() + " 2.0"),
                core.sent().getLast());
        Inventory chest = Bukkit.createInventory(null, 9);
        table.fillInventory(chest, new Random(5), context);
        holds(chest.contains(new ItemStack(Material.STONE, 3)) && chest.contains(Material.DIRT), "filled");
    }

    public static void lootHidesInCreatures() {
        Cow cow = world().spawn(world().getSpawnLocation(), Cow.class);
        same("entities/cow", cow.getLootTable().getKey().getKey());
        cow.setLootTable(LootTables.PIG.getLootTable());
        same(LootTables.PIG.getKey(), cow.getLootTable().getKey());
        cow.remove();
    }

    public static void lootHidesInChests() {
        needsPack();
        Block block = world().getBlockAt(40, 70, 40);
        block.setType(Material.CHEST);
        Chest chest = (Chest) block.getState();
        same(null, chest.getLootTable());
        holds(!chest.hasLootTable(), "no loot");
        chest.setLootTable(LootTables.SIMPLE_DUNGEON.getLootTable(), 7);
        chest.update();
        Chest again = (Chest) block.getState();
        same(LootTables.SIMPLE_DUNGEON.getLootTable(), again.getLootTable());
        same(7L, again.getSeed());
        again.clearLootTable();
        same(null, again.getLootTable());
        block.setType(Material.AIR);
    }

    public static void recipesWorkWithoutAWindow() {
        ShapedRecipe torch = new ShapedRecipe(new NamespacedKey("rules", "odd"), new ItemStack(Material.BEDROCK, 2));
        torch.shape("ab", " a").setIngredient('a', Material.BONE).setIngredient('b', Material.MILK_BUCKET);
        ShapelessRecipe mix = new ShapelessRecipe(new NamespacedKey("rules", "mix"), new ItemStack(Material.SPONGE));
        mix.addIngredient(Material.DIRT).addIngredient(Material.BONE);
        holds(Bukkit.addRecipe(torch, true) && Bukkit.addRecipe(mix), "added");
        ItemStack bone = new ItemStack(Material.BONE, 2);
        ItemStack milk = new ItemStack(Material.MILK_BUCKET);
        ItemStack[] grid = {null, null, null, null, bone, milk, null, null, bone};
        core.crafts(new Crafted("rules:odd", Stacks.toWire(torch.getResult())));
        same(torch.getKey(), ((ShapedRecipe) Bukkit.getCraftingRecipe(grid, world())).getKey());
        ItemCraftResult crafted = Bukkit.craftItemResult(grid, world());
        same(new ItemStack(Material.BEDROCK, 2), crafted.getResult());
        same(1, crafted.getResultingMatrix()[4].getAmount());
        same(2, bone.getAmount());
        core.crafts(null);
        same(null, Bukkit.getCraftingRecipe(new ItemStack[] {new ItemStack(Material.DIRT), null, null, null}, world()));
        core.crafts(new Crafted("rules:mix", Stacks.toWire(mix.getResult())));
        same(mix.getResult(), Bukkit.craftItem(new ItemStack[] {null, bone, new ItemStack(Material.DIRT), null}, world()));
        Bukkit.resetRecipes();
        holds(Bukkit.getRecipe(torch.getKey()) == null && !core.recipes().containsKey("rules:mix"), "gone");
    }
}
