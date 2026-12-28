package gopher.live;

import static gopher.live.LiveChecks.world;
import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.same;

import java.util.List;
import net.kyori.adventure.text.Component;
import org.bukkit.DyeColor;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.block.Banner;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.block.Chest;
import org.bukkit.block.CreatureSpawner;
import org.bukkit.block.Sign;
import org.bukkit.block.TileState;
import org.bukkit.block.sign.Side;
import org.bukkit.entity.EntityType;
import org.bukkit.inventory.ItemStack;
import org.bukkit.persistence.PersistentDataType;

/** Copies of blocks, and what blocks have inside. */
final class StateChecks {
    private StateChecks() {}

    private static Block fresh(int x, Material material) {
        Block block = world().getBlockAt(x, 80, -40);
        block.setType(material);
        return block;
    }

    public static void aStateIsACopy() {
        Block block = fresh(0, Material.STONE);
        BlockState state = block.getState();
        block.setType(Material.DIRT);
        same(Material.STONE, state.getType());
        holds(!state.update(), "another block is there now");
        same(Material.DIRT, block.getType());
        holds(state.update(true), "forced");
        same(Material.STONE, block.getType());
        state.setType(Material.SAND);
        same(Material.STONE, block.getType());
        holds(state.update(true, false), "forced");
        same(Material.SAND, block.getType());
    }

    public static void signsKeepTheirLines() {
        needsPack();
        Block block = fresh(1, Material.OAK_SIGN);
        Sign sign = (Sign) block.getState();
        sign.getSide(Side.FRONT).line(1, Component.text("front"));
        sign.getSide(Side.BACK).line(0, Component.text("back"));
        sign.getSide(Side.FRONT).setColor(DyeColor.RED);
        sign.getSide(Side.FRONT).setGlowingText(true);
        same(Component.empty(), ((Sign) block.getState()).getSide(Side.FRONT).line(1));
        sign.update();
        Sign again = (Sign) block.getState();
        same(Component.text("front"), again.getSide(Side.FRONT).line(1));
        same(Component.text("back"), again.getSide(Side.BACK).line(0));
        same(DyeColor.RED, again.getSide(Side.FRONT).getColor());
        holds(again.getSide(Side.FRONT).isGlowingText() && !again.getSide(Side.BACK).isGlowingText(), "one side glows");
    }

    /** What a block had inside goes when another block takes its place. */
    public static void statesBecomeOtherBlocks() {
        needsPack();
        Block block = fresh(6, Material.CHEST);
        ((Chest) block.getState()).getInventory().setItem(0, new ItemStack(Material.DIAMOND));
        BlockState state = block.getState();
        state.setType(Material.STONE);
        holds(state.update(true), "stone");
        same(Material.STONE, block.getType());
        block.setType(Material.CHEST);
        state = block.getState();
        state.setBlockData(Material.BARREL.createBlockData());
        holds(state.update(true) && state.copy().update(true), "a barrel");
        same(Material.BARREL, block.getType());
    }

    /** The inventory of a chest is real, that of its copy is not. */
    public static void chestsHaveTwoInventories() {
        needsPack();
        Block block = fresh(2, Material.CHEST);
        Chest chest = (Chest) block.getState();
        chest.getInventory().setItem(3, new ItemStack(Material.DIAMOND, 5));
        same(5, ((Chest) block.getState()).getInventory().getItem(3).getAmount());
        chest.getSnapshotInventory().setItem(4, new ItemStack(Material.STONE));
        same(null, chest.getInventory().getItem(4));
        same(27, chest.getInventory().getSize());
        same(block.getLocation(), chest.getInventory().getLocation());
    }

    public static void statesKeepDataOfPlugins() {
        needsPack();
        Block block = fresh(3, Material.BARREL);
        NamespacedKey key = new NamespacedKey("rules", "owner");
        TileState state = (TileState) block.getState();
        state.getPersistentDataContainer().set(key, PersistentDataType.STRING, "Alice");
        holds(!((TileState) block.getState()).getPersistentDataContainer().has(key), "not before the update");
        state.update();
        same("Alice", ((TileState) block.getState()).getPersistentDataContainer().get(key, PersistentDataType.STRING));
    }

    public static void spawnersAndBannersAreChanged() {
        needsPack();
        Block block = fresh(4, Material.SPAWNER);
        CreatureSpawner spawner = (CreatureSpawner) block.getState();
        spawner.setSpawnedType(EntityType.BLAZE);
        spawner.setSpawnCount(9);
        spawner.update();
        same(EntityType.BLAZE, ((CreatureSpawner) block.getState()).getSpawnedType());
        same(9, ((CreatureSpawner) block.getState()).getSpawnCount());
        Banner banner = (Banner) fresh(5, Material.WHITE_BANNER).getState();
        same(DyeColor.WHITE, banner.getBaseColor());
        same(List.of(), banner.getPatterns());
    }
}
