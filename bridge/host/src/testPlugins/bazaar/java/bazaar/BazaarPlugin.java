package bazaar;

import java.awt.image.BufferedImage;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.util.ArrayList;
import java.util.List;
import java.util.Random;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.OfflinePlayer;
import org.bukkit.Statistic;
import org.bukkit.TreeType;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;
import org.bukkit.block.Chest;
import org.bukkit.block.Sign;
import org.bukkit.block.sign.Side;
import org.bukkit.block.structure.Mirror;
import org.bukkit.block.structure.StructureRotation;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Pig;
import org.bukkit.entity.Player;
import org.bukkit.entity.Villager;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.server.ServerListPingEvent;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.Merchant;
import org.bukkit.inventory.MerchantRecipe;
import org.bukkit.loot.LootContext;
import org.bukkit.loot.LootTables;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.structure.Structure;
import org.bukkit.util.BlockVector;

/** Uses what few plugins do: merchants, loot, trees, structures and views of single players. */
@SuppressWarnings("deprecation")
public final class BazaarPlugin extends JavaPlugin implements Listener {
    private interface Part {
        void run(Player player, Location at) throws Exception;
    }

    private Merchant shop;

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
    }

    private static void must(boolean condition, String what) {
        if (!condition) {
            throw new IllegalStateException(what);
        }
    }

    private static MerchantRecipe offer(Material price, int amount, ItemStack result) {
        MerchantRecipe offer = new MerchantRecipe(result, 3);
        offer.addIngredient(new ItemStack(price, amount));
        return offer;
    }

    /** Every part works at a place of its own in the air. */
    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] args) {
        Player player = (Player) sender;
        Part part = switch (args[0]) {
            case "shop" -> this::shop;
            case "sold" -> this::sold;
            case "villager" -> this::villager;
            case "loot" -> this::loot;
            case "tree" -> this::tree;
            case "power" -> this::power;
            case "lid" -> this::lid;
            case "sign" -> this::sign;
            case "hut" -> this::hut;
            case "title" -> this::title;
            case "away" -> this::away;
            case "shown" -> this::shown;
            default -> throw new IllegalArgumentException(args[0]);
        };
        try {
            part.run(player, player.getLocation().getBlock().getLocation().add(4, 20, 4));
            player.sendMessage(args[0] + " works");
        } catch (Exception | LinkageError e) {
            getLogger().warning(args[0] + " fails: " + e);
            player.sendMessage(args[0] + " fails: " + e);
        }
        return true;
    }

    private void shop(Player player, Location at) {
        shop = Bukkit.createMerchant("Bazaar");
        shop.setRecipes(List.of(offer(Material.EMERALD, 2, new ItemStack(Material.DIAMOND, 1))));
        player.getInventory().setItem(0, new ItemStack(Material.EMERALD, 5));
        InventoryView view = player.openMerchant(shop, true);
        must(view != null && view.getTitle().equals("Bazaar"), "window " + view);
        must(player.equals(shop.getTrader()), "customer " + shop.getTrader());
    }

    private void sold(Player player, Location at) {
        must(shop.getRecipe(0).getUses() == 2, shop.getRecipe(0).getUses() + " uses");
        must(player.getInventory().contains(Material.DIAMOND), "no diamond");
        player.closeInventory();
        must(!shop.isTrading(), "still there");
    }

    private void villager(Player player, Location at) {
        Villager villager = at.getWorld().spawn(at, Villager.class, each -> each.setAI(false));
        villager.setRecipes(List.of(offer(Material.STICK, 4, new ItemStack(Material.APPLE)),
                offer(Material.DIRT, 1, new ItemStack(Material.BREAD))));
        must(villager.getRecipeCount() == 2 && villager.getRecipe(1).getResult().getType() == Material.BREAD, "offers");
        villager.getRecipe(0).setUses(3);
        must(villager.getRecipes().get(0).getUses() == 3, "uses");
        villager.remove();
    }

    private void loot(Player player, Location at) {
        LootContext context = new LootContext.Builder(at).build();
        int items = 0;
        for (int i = 0; i < 5; i++) {
            items += LootTables.SIMPLE_DUNGEON.getLootTable().populateLoot(new Random(i), context).size();
        }
        must(items > 5, items + " items");
        List<ItemStack> once = new ArrayList<>(LootTables.VILLAGE_ARMORER.getLootTable().populateLoot(new Random(3), context));
        must(once.equals(new ArrayList<>(LootTables.VILLAGE_ARMORER.getLootTable().populateLoot(new Random(3), context))), "not the same");
        at.getBlock().setType(Material.CHEST);
        Chest chest = (Chest) at.getBlock().getState();
        chest.setLootTable(LootTables.SIMPLE_DUNGEON.getLootTable(), 5);
        chest.update();
        must(((Chest) at.getBlock().getState()).hasLootTable(), "no table in the chest");
        must(!((Chest) at.getBlock().getState()).getInventory().isEmpty(), "the chest is empty");
        Pig pig = at.getWorld().spawn(at, Pig.class);
        must(pig.getLootTable() != null, "a pig without loot");
        pig.remove();
        at.getBlock().setType(Material.AIR);
    }

    private void tree(Player player, Location at) {
        Block ground = at.getBlock();
        ground.setType(Material.GRASS_BLOCK);
        must(at.getWorld().generateTree(at.clone().add(0, 1, 0), TreeType.BIRCH), "no birch");
        must(ground.getRelative(0, 1, 0).getType() == Material.BIRCH_LOG, "no trunk but " + ground.getRelative(0, 1, 0).getType());
        for (int y = 0; y < 12; y++) {
            for (int x = -4; x <= 4; x++) {
                for (int z = -4; z <= 4; z++) {
                    ground.getRelative(x, y, z).setType(Material.AIR, false);
                }
            }
        }
    }

    private void power(Player player, Location at) {
        Block block = at.getBlock();
        block.setType(Material.STONE);
        must(!block.isBlockPowered() && !block.isBlockIndirectlyPowered(), "powered by nothing");
        block.getRelative(BlockFace.EAST).setType(Material.REDSTONE_BLOCK);
        must(!block.isBlockPowered() && block.isBlockIndirectlyPowered(), "not powered");
        must(block.getBlockPower() == 15 && block.getBlockPower(BlockFace.EAST) == 0, "wrong side");
        must(block.getRelative(BlockFace.EAST).getBlockPower(BlockFace.WEST) == 15, "wrong source");
        block.getRelative(BlockFace.EAST).setType(Material.AIR);
        block.setType(Material.AIR);
    }

    private void lid(Player player, Location at) {
        at.getBlock().setType(Material.BARREL);
        org.bukkit.block.Barrel barrel = (org.bukkit.block.Barrel) at.getBlock().getState();
        barrel.open();
        must(((org.bukkit.block.data.type.Barrel) at.getBlock().getBlockData()).isOpen(), "shut");
        barrel.close();
        must(!((org.bukkit.block.data.type.Barrel) at.getBlock().getBlockData()).isOpen(), "open");
        at.getBlock().setType(Material.AIR);
    }

    private void sign(Player player, Location at) {
        Block block = player.getLocation().getBlock().getRelative(1, 0, 0);
        block.getRelative(0, -1, 0).setType(Material.STONE);
        block.setType(Material.OAK_SIGN);
        player.openSign((Sign) block.getState(), Side.FRONT);
        Bukkit.getScheduler().runTaskLater(this, () -> // once the client has the empty sign
                player.sendSignChange(block.getLocation(), new String[] {"only for you", "", "", ""}), 5);
    }

    private void hut(Player player, Location at) throws Exception {
        Block corner = at.getBlock();
        corner.setType(Material.STONE);
        corner.getRelative(1, 0, 0).setType(Material.CHEST);
        ((Chest) corner.getRelative(1, 0, 0).getState()).getInventory().addItem(new ItemStack(Material.APPLE, 3));
        Pig pig = at.getWorld().spawn(at.clone().add(0.5, 1, 0.5), Pig.class, each -> each.setAI(false));
        Structure hut = Bukkit.getStructureManager().createStructure();
        hut.fill(at, new BlockVector(2, 3, 1), true);
        pig.remove();
        ByteArrayOutputStream file = new ByteArrayOutputStream();
        Bukkit.getStructureManager().saveStructure(file, hut);
        Structure again = Bukkit.getStructureManager().loadStructure(new ByteArrayInputStream(file.toByteArray()));
        Location to = at.clone().add(6, 0, 0);
        again.place(to, true, StructureRotation.CLOCKWISE_90, Mirror.NONE, 0, 1, new Random(1));
        must(to.getBlock().getType() == Material.STONE, "no stone");
        Block chest = to.getBlock().getRelative(0, 0, 1);
        must(chest.getState() instanceof Chest, "no chest but " + chest.getType());
        Inventory inside = ((Chest) chest.getState()).getInventory();
        must(inside.contains(Material.APPLE, 3), "no apples");
        List<Pig> pigs = new ArrayList<>(to.getWorld().getNearbyEntitiesByType(Pig.class, to, 3));
        must(pigs.size() == 1, pigs.size() + " pigs");
        pigs.get(0).remove();
        for (Block block : List.of(corner, corner.getRelative(1, 0, 0), to.getBlock(), chest)) {
            block.setType(Material.AIR);
        }
    }

    private void title(Player player, Location at) {
        InventoryView view = player.openInventory(Bukkit.createInventory(null, 9, "Page 1"));
        view.setTitle("Page 2");
        must(player.getOpenInventory().getTitle().equals("Page 2"), player.getOpenInventory().getTitle());
    }

    /** Somebody who has played before and is away. */
    private void away(Player player, Location at) {
        for (OfflinePlayer other : Bukkit.getOfflinePlayers()) {
            if (!other.isOnline()) {
                int before = other.getStatistic(Statistic.JUMP);
                other.incrementStatistic(Statistic.JUMP, 5);
                must(Bukkit.getOfflinePlayer(other.getUniqueId()).getStatistic(Statistic.JUMP) == before + 5, "not counted");
                return;
            }
        }
        throw new IllegalStateException("everybody is here");
    }

    private void shown(Player player, Location at) {
        World world = at.getWorld();
        player.sendBlockDamage(at, 0.5F, player);
        player.sendHealthUpdate(3, 4, 5);
        player.sendExperienceChange(0.5F, 7);
        player.sendOpLevel((byte) 4);
        player.addResourcePack(new UUID(1, 2), "http://127.0.0.1:1/none.zip", null, "take it", false);
        player.removeResourcePack(new UUID(1, 2));
        must(world.getSpawnLimit(org.bukkit.entity.SpawnCategory.MONSTER) == 70, "limit");
        must(world.getTemperature(0, 64, 0) > -1, "climate");
        must(world.hasCollisionsIn(player.getBoundingBox().shift(0, -1, 0)), "the ground");
    }

    @EventHandler
    public void onPing(ServerListPingEvent event) throws Exception {
        event.setMotd("Bazaar");
        event.setServerIcon(Bukkit.loadServerIcon(new BufferedImage(64, 64, BufferedImage.TYPE_INT_ARGB)));
    }
}
