package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.player;
import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.same;

import gopher.live.world.state.HostBlockState;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtWriter;
import java.util.ArrayList;
import java.util.List;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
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
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.HandlerList;
import org.bukkit.event.Listener;
import org.bukkit.event.block.BlockPlaceEvent;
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

    /** Most plugins ask the sign itself, which only newer versions pass on to its front. */
    @SuppressWarnings("deprecation")
    public static void signsKnowTheirFront() {
        needsPack();
        Block block = fresh(9, Material.OAK_SIGN);
        Sign sign = (Sign) block.getState();
        sign.setLine(0, "[Shop]");
        sign.line(1, Component.text("16"));
        sign.setGlowingText(true);
        sign.setEditable(false);
        holds(sign.update(), "written");
        Sign again = (Sign) block.getState();
        same("[Shop]", again.getLine(0));
        same(List.of("[Shop]", "16", "", ""), List.of(again.getLines()));
        same(Component.text("16"), again.lines().get(1));
        same(Component.text("16"), again.getSide(Side.FRONT).line(1));
        holds(again.isGlowingText() && again.isWaxed() && !again.isEditable(), "the rest");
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

    /** Plugins mark blocks while they are being placed. The core has them only when the event is over. */
    public static void placedBlocksAreMarked() {
        needsPack();
        NamespacedKey key = new NamespacedKey("rules", "owner");
        List<String> seen = new ArrayList<>();
        boolean[] refuse = {false};
        Listener listener = new Listener() {
            @EventHandler
            void on(BlockPlaceEvent event) {
                TileState state = (TileState) event.getBlockPlaced().getState();
                state.getPersistentDataContainer().set(key, PersistentDataType.STRING, "Alice");
                holds(state.update(), "marked");
                event.setCancelled(refuse[0]);
            }

            @EventHandler(priority = EventPriority.MONITOR)
            void later(BlockPlaceEvent event) {
                seen.add(owner(event.getBlock()));
            }

            private String owner(Block block) {
                return ((TileState) block.getState()).getPersistentDataContainer().get(key, PersistentDataType.STRING);
            }
        };
        Player alice = player("Alice");
        Block block = world().getBlockAt(7, 80, -40);
        Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
        ticks(1);
        try {
            holds(core.place(alice.getEntityId(), 7, 80, -40, Material.CHEST), "placed");
            Live.core().blockSetEntity(0, 7, 80, -40, NbtWriter.network(Compound.of("LootTable", "minecraft:x")));
            refuse[0] = true;
            holds(!core.place(alice.getEntityId(), 8, 80, -40, Material.CHEST), "refused");
        } finally {
            HandlerList.unregisterAll(listener);
        }
        ticks(1);
        same(List.of("Alice", "Alice"), seen);
        TileState state = (TileState) block.getState();
        same("Alice", state.getPersistentDataContainer().get(key, PersistentDataType.STRING));
        same("minecraft:x", ((HostBlockState) state).field("LootTable"));
        same(Material.AIR, world().getBlockAt(8, 80, -40).getType());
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
