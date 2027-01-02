package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.elsewhere;
import static gopher.live.LiveChecks.player;
import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.patch;
import static gopher.value.Check.same;

import gopher.live.world.state.BlockStates;
import gopher.live.world.state.HostBlockState;
import gopher.value.Values;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtWriter;
import gopher.value.nbt.Snbt;
import io.papermc.paper.block.MovingPiston;
import io.papermc.paper.block.TileStateInventoryHolder;
import io.papermc.paper.block.fluid.FluidData;
import io.papermc.paper.block.fluid.type.FallingFluidData;
import io.papermc.paper.block.fluid.type.FlowingFluidData;
import io.papermc.paper.math.Position;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.function.Supplier;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.DyeColor;
import org.bukkit.Fluid;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.block.Banner;
import org.bukkit.block.Barrel;
import org.bukkit.block.Bell;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;
import org.bukkit.block.BlockState;
import org.bukkit.block.Chest;
import org.bukkit.block.CommandBlock;
import org.bukkit.block.Conduit;
import org.bukkit.block.CreatureSpawner;
import org.bukkit.block.EnderChest;
import org.bukkit.block.Furnace;
import org.bukkit.block.Jukebox;
import org.bukkit.block.Lectern;
import org.bukkit.block.SculkCatalyst;
import org.bukkit.block.SculkSensor;
import org.bukkit.block.SculkShrieker;
import org.bukkit.block.Sign;
import org.bukkit.block.Skull;
import org.bukkit.block.TileState;
import org.bukkit.block.data.Lightable;
import org.bukkit.block.sign.Side;
import org.bukkit.entity.Cat;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Player;
import org.bukkit.entity.Zombie;
import org.bukkit.entity.minecart.CommandMinecart;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.HandlerList;
import org.bukkit.event.Listener;
import org.bukkit.event.block.BlockPlaceEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.BlockStateMeta;
import org.bukkit.persistence.PersistentDataContainer;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.util.Vector;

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

    /** Plugins for graves do this to everybody who dies. */
    public static void headsKnowTheirOwner() {
        needsPack();
        Block block = fresh(11, Material.PLAYER_HEAD);
        UUID id = new UUID(7, 11);
        Skull head = (Skull) block.getState();
        holds(!head.hasOwner(), "a new head belongs to nobody");
        head.setPlayerProfile(Bukkit.createProfile(id, "Alice"));
        holds(head.update(), "written");
        Skull again = (Skull) block.getState();
        same(id, again.getPlayerProfile().getId());
        same("Alice", again.getPlayerProfile().getName());
        again.setOwningPlayer(Bukkit.getOfflinePlayer(new UUID(7, 12)));
        holds(again.update(), "written again");
        same(new UUID(7, 12), ((Skull) block.getState()).getOwningPlayer().getUniqueId());
    }

    private static final int SIGN_COMPONENTS = 777;

    /** The core takes what has a component of its own only from there, not from the data of the block. */
    public static void itemsCarryWhatIsInsideOfBlocks() {
        needsPack();
        carries(Material.DECORATED_POT, "{item:{id:'minecraft:diamond',count:3}}",
                "{'minecraft:container':[{slot:0,item:{id:'minecraft:diamond',count:3}}]}");
        carries(Material.SUSPICIOUS_SAND, "{item:{id:'minecraft:diamond',count:3}}",
                "{'minecraft:block_entity_data':{item:{id:'minecraft:diamond',count:3},id:'minecraft:brushable_block'}}");
        carries(Material.CHEST, "{LootTable:'minecraft:chests/igloo_chest',LootTableSeed:5L}",
                "{'minecraft:container_loot':{loot_table:'minecraft:chests/igloo_chest',seed:5L}}");
        String front = "{messages:['a','','',''],color:'red',has_glowing_text:1b}";
        String plain = "{messages:['','','',''],color:'black',has_glowing_text:0b}";
        String sign = "{front_text:" + front + ",back_text:" + plain + ",is_waxed:1b}";
        for (Material material : List.of(Material.OAK_SIGN, Material.OAK_HANGING_SIGN)) {
            String kind = material == Material.OAK_SIGN ? "minecraft:sign" : "minecraft:hanging_sign";
            carries(material, sign, Values.current().protocol() >= SIGN_COMPONENTS
                    ? "{'minecraft:sign_text_front':" + front + ",'minecraft:waxed':{}}"
                    : "{'minecraft:block_entity_data':" + sign.replace("is_waxed:1b", "is_waxed:1b,id:'" + kind + "'") + "}");
        }
    }

    private static void carries(Material material, String inside, String components) {
        ItemStack stack = new ItemStack(material);
        BlockStateMeta meta = (BlockStateMeta) stack.getItemMeta();
        meta.setBlockState(BlockStates.loose(material.createBlockData(), (Compound) Snbt.parse(inside)));
        stack.setItemMeta(meta);
        patch(components, stack);
        Compound again = BlockStates.tileOf(((BlockStateMeta) stack.getItemMeta()).getBlockState());
        ((Compound) Snbt.parse(inside)).forEach((name, value) -> {
            if (!name.equals("back_text")) {
                same(value, again.get(name));
            }
        });
    }

    /** Since 26.3 commands on signs work only where somebody has allowed it. */
    public static void signsMayBeAllowedToRunCommands() {
        needsPack();
        if (Values.current().protocol() < SIGN_COMPONENTS) {
            return;
        }
        Block block = fresh(10, Material.OAK_SIGN);
        Sign sign = (Sign) block.getState();
        holds(!sign.isOperatorFeaturesAllowed(), "a new sign may do nothing");
        sign.setOperatorFeaturesAllowed(true);
        holds(sign.update() && ((Sign) block.getState()).isOperatorFeaturesAllowed(), "allowed");
        same((byte) 1, BlockStates.tileOf(block.getState()).get("allow_op_features"));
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

    public static void somethingAboveKeepsLidsShut() {
        needsPack();
        for (Material kind : List.of(Material.CHEST, Material.ENDER_CHEST)) {
            Block block = fresh(7, kind);
            Supplier<Boolean> shut = () -> block.getState() instanceof Chest chest ? chest.isBlocked() : ((EnderChest) block.getState()).isBlocked();
            Block above = block.getRelative(0, 1, 0);
            above.setType(Material.STONE);
            holds(shut.get(), kind + " below a stone");
            above.setBlockData(Material.OAK_SLAB.createBlockData("[type=double]"));
            holds(shut.get(), kind + " below two slabs");
            for (Material open : List.of(Material.GLASS, Material.OAK_SLAB, Material.AIR)) {
                above.setType(open);
                holds(!shut.get(), kind + " below " + open);
            }
            Cat cat = world().spawn(above.getLocation().add(0.5, 0, 0.5), Cat.class);
            holds(!shut.get(), kind + " below a cat that stands");
            cat.setSitting(true);
            same(kind == Material.CHEST, shut.get());
            cat.remove();
        }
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

    private static void inside(Block block, String content) {
        Live.core().blockSetEntity(0, block.getX(), block.getY(), block.getZ(),
                NbtWriter.network((Compound) Snbt.parse(content)));
    }

    private static Compound inside(Block block) {
        return ((HostBlockState) block.getState()).tile();
    }

    /** A chest shop sells what is in the chest and counts that in the state it began with. The items must not come back. */
    public static void liveStatesBringNothingBack() {
        needsPack();
        Block block = fresh(20, Material.BARREL);
        inside(block, "{Items:[{Slot:0b,id:'minecraft:diamond',count:5}],Lock:'x'}");
        NamespacedKey key = new NamespacedKey("rules", "sold");
        TileState shop = (TileState) block.getState(false);
        inside(block, "{Items:[],Lock:'x'}");
        shop.getPersistentDataContainer().set(key, PersistentDataType.INTEGER, 5);
        same(List.of(), inside(block).get("Items"));
        holds(shop.update(), "still a barrel");
        same(List.of(), inside(block).get("Items"));
        same("x", inside(block).get("Lock"));
        same(5, ((TileState) block.getState()).getPersistentDataContainer().get(key, PersistentDataType.INTEGER));
        block.setType(Material.STONE);
        shop.getPersistentDataContainer().set(key, PersistentDataType.INTEGER, 6);
        same(Material.STONE, block.getType());
    }

    /** Plugins keep the state of a block, and read it again after others have changed the block. */
    public static void liveStatesFollowTheirBlock() {
        needsPack();
        Block block = fresh(23, Material.BARREL);
        inside(block, "{CustomName:'first'}");
        Barrel kept = (Barrel) block.getState(false);
        Barrel copy = (Barrel) block.getState();
        same(Component.text("first"), kept.customName());
        inside(block, "{CustomName:'second'}");
        same(Component.text("second"), kept.customName());
        same(Component.text("first"), copy.customName());
        NamespacedKey mine = new NamespacedKey("rules", "mine");
        NamespacedKey others = new NamespacedKey("rules", "others");
        PersistentDataContainer data = kept.getPersistentDataContainer();
        ((TileState) block.getState(false)).getPersistentDataContainer().set(others, PersistentDataType.INTEGER, 1);
        same(1, data.get(others, PersistentDataType.INTEGER));
        data.set(mine, PersistentDataType.INTEGER, 2);
        same(Set.of(mine, others), ((TileState) block.getState()).getPersistentDataContainer().getKeys());
        data.remove(others);
        same(Set.of(mine), ((TileState) block.getState()).getPersistentDataContainer().getKeys());
        block.setType(Material.AIR);
        same(Component.text("second"), kept.customName());
        same(Set.of(mine), data.getKeys());
        holds(!kept.update() && kept.update(true), "only when forced");
        same("second", inside(block).get("CustomName"));
        same(Set.of(mine), ((TileState) block.getState()).getPersistentDataContainer().getKeys());
    }

    /** What was in a block that has gone is not in a new one there, and not in the copy of the block either. */
    public static void inventoriesGoWithTheirBlock() {
        needsPack();
        Block block = fresh(24, Material.BARREL);
        ((Barrel) block.getState()).getInventory().setItem(0, new ItemStack(Material.DIAMOND, 5));
        Barrel copy = (Barrel) block.getState();
        Barrel live = (Barrel) block.getState(false);
        copy.getSnapshotInventory().setItem(0, new ItemStack(Material.EMERALD));
        for (Material next : List.of(Material.AIR, Material.BARREL, Material.CHEST)) {
            block.setType(next);
            for (Barrel old : List.of(copy, live)) {
                same(Material.DIAMOND, old.getInventory().getItem(0).getType());
            }
        }
        copy.getInventory().setItem(0, null);
        same(null, live.getInventory().getItem(0));
        same(null, copy.getInventory().getItem(0)); // whatever the copy itself has saved
    }

    /** The core has forgotten the number of a container that nobody used for a while, and then somebody breaks it and takes what was inside. */
    public static void forgottenItemsStayAway() {
        Block block = fresh(27, Material.BARREL);
        inside(block, "{CustomName:'shop',Items:[{Slot:0b,id:'minecraft:diamond',count:5}]}");
        Barrel written = (Barrel) block.getState(false);
        Barrel read = (Barrel) block.getState(false);
        Barrel filled = (Barrel) block.getState(false);
        holds(inside(block).get("Items") != null, "there are items");
        core.renumberInventories();
        block.setType(Material.AIR);
        same(null, BlockStates.tileOf(read).get("Items"));
        holds(read.getInventory().isEmpty(), "what others have");
        holds(written.update(true), "put down again");
        same(null, inside(block).get("Items"));
        same("shop", inside(block).get("CustomName"));
        block.setType(Material.AIR);
        filled.getSnapshotInventory().setItem(1, new ItemStack(Material.STONE));
        holds(filled.update(true), "put down with something else");
        List<Object> items = Nbt.list(inside(block).get("Items"));
        same(1, items.size());
        same("minecraft:stone", ((Compound) items.getFirst()).string("id"));
    }

    /** Another thread copies a state that nobody has looked at since its block was broken. */
    public static void otherThreadsCopyNoOldItems() throws InterruptedException {
        Block block = fresh(28, Material.BARREL);
        inside(block, "{CustomName:'shop',Items:[{Slot:0b,id:'minecraft:diamond',count:5}]}");
        Barrel kept = (Barrel) block.getState(false);
        holds(inside(block).get("Items") != null, "there are items");
        core.renumberInventories();
        block.setType(Material.AIR);
        elsewhere(() -> {
            for (BlockState copy : List.of(kept.copy(), kept.copy(block.getLocation()))) {
                same(null, BlockStates.tileOf(copy).get("Items"));
                same("shop", BlockStates.tileOf(copy).get("CustomName"));
            }
        });
        same(null, BlockStates.tileOf(kept).get("Items"));
    }

    public static void lecternsHaveOnlySoManyPages() {
        needsPack();
        Block block = fresh(25, Material.LECTERN);
        for (boolean snapshot : new boolean[] {true, false}) {
            inside(block, "{Book:{id:'minecraft:writable_book',count:1,components:{'minecraft:writable_book_content':{pages:['a','b','c']}}},Page:1}");
            Lectern lectern = (Lectern) block.getState(snapshot);
            lectern.setPage(2);
            same(2, lectern.getPage());
            lectern.setPage(99);
            same(2, lectern.getPage());
            lectern.setPage(-4);
            same(0, lectern.getPage());
            inside(block, "{}");
            Lectern empty = (Lectern) block.getState(snapshot);
            empty.setPage(3);
            same(0, empty.getPage());
        }
    }

    /** Plugins stop the music some time after they have looked at the jukebox. By then somebody has the disc. */
    public static void jukeboxesDoNotRememberDiscs() {
        needsPack();
        Block block = fresh(21, Material.JUKEBOX);
        String disc = "{RecordItem:{id:'minecraft:music_disc_13',count:1},ticks_since_song_started:7L}";
        inside(block, disc);
        Jukebox seen = (Jukebox) block.getState();
        inside(block, "{}");
        seen.stopPlaying();
        same(null, inside(block).get("RecordItem"));
        holds(!seen.startPlaying(), "nothing to play");
        same(null, inside(block).get("RecordItem"));
        inside(block, disc);
        seen.stopPlaying();
        holds(inside(block).get("RecordItem") != null && inside(block).get("ticks_since_song_started") == null, "silent");
        holds(seen.startPlaying(), "plays again");
        same(0L, inside(block).get("ticks_since_song_started"));
        inside(block, disc);
        Jukebox broken = (Jukebox) block.getState();
        block.setType(Material.AIR);
        broken.stopPlaying();
        same(Material.AIR, block.getType());
    }

    /** Blocks with one slot save it in another way than all others. */
    public static void singleSlotsAreWritten() {
        needsPack();
        Map<Material, List<Object>> blocks = Map.of(Material.LECTERN, List.of("Book", Material.WRITTEN_BOOK),
                Material.JUKEBOX, List.of("RecordItem", Material.MUSIC_DISC_CAT), Material.DECORATED_POT, List.of("item", Material.DIAMOND));
        blocks.forEach((material, about) -> {
            Block block = fresh(22, material);
            String name = (String) about.getFirst();
            ItemStack item = new ItemStack((Material) about.getLast());
            TileStateInventoryHolder state = (TileStateInventoryHolder) block.getState();
            state.getSnapshotInventory().setItem(0, item);
            same(null, inside(block).get(name));
            holds(state.update(), "written");
            same(item.getType().getKey().toString(), ((Compound) inside(block).get(name)).string("id"));
            state = (TileStateInventoryHolder) block.getState();
            same(item, state.getSnapshotInventory().getItem(0));
            state.getSnapshotInventory().clear();
            holds(state.update(), "emptied");
            same(null, inside(block).get(name));
        });
    }

    /** The core plays what counts its ticks, and the block shows whether there is a record. */
    public static void newRecordsPlay() {
        needsPack();
        Block block = fresh(23, Material.JUKEBOX);
        Jukebox copy = (Jukebox) block.getState();
        copy.setRecord(new ItemStack(Material.MUSIC_DISC_CAT));
        same(null, inside(block).get("RecordItem"));
        holds(copy.update(), "written");
        plays(block, 0L);
        copy = (Jukebox) block.getState();
        copy.setPlaying(null);
        copy.update();
        plays(block, null);
        ((Jukebox) block.getState(false)).setRecord(new ItemStack(Material.MUSIC_DISC_CAT));
        same(0L, inside(block).get("ticks_since_song_started"));
        inside(block, "{RecordItem:{id:'minecraft:music_disc_13',count:1},ticks_since_song_started:7L}");
        copy = (Jukebox) block.getState();
        copy.setRecord(new ItemStack(Material.MUSIC_DISC_13));
        copy.update();
        plays(block, 7L); // the same one goes on
        Jukebox live = (Jukebox) block.getState(false);
        holds(live.eject() && live.update(), "ejected");
        plays(block, null);
    }

    private static void plays(Block block, Long ticks) {
        same(ticks, inside(block).get("ticks_since_song_started"));
        same(ticks != null, inside(block).get("RecordItem") != null);
        same(ticks != null, ((org.bukkit.block.data.type.Jukebox) block.getBlockData()).hasRecord());
    }

    public static void furnacesShowTheirFire() {
        needsPack();
        Block block = fresh(25, Material.FURNACE);
        for (int ticks : new int[] {200, 0}) {
            Furnace furnace = (Furnace) block.getState();
            furnace.setBurnTime((short) ticks);
            same(ticks == 0, ((Lightable) block.getBlockData()).isLit());
            holds(furnace.update(), "written");
            same(ticks > 0, ((Lightable) block.getBlockData()).isLit());
            same(ticks, (int) ((Furnace) block.getState()).getBurnTime());
        }
    }

    /** Plugins mark blocks while they are being placed. */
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
            refuse[0] = true;
            holds(!core.place(alice.getEntityId(), 8, 80, -40, Material.CHEST), "refused");
        } finally {
            HandlerList.unregisterAll(listener);
        }
        same(List.of("Alice", "Alice"), seen);
        TileState state = (TileState) block.getState();
        same("Alice", state.getPersistentDataContainer().get(key, PersistentDataType.STRING));
        same(Material.AIR, world().getBlockAt(8, 80, -40).getType());
    }

    /** What a conduit does now is asked of the world, and one that is in no world does nothing. */
    public static void conduitsKnowTheirFrame() {
        needsPack();
        Block block = fresh(6, Material.CONDUIT);
        Conduit conduit = (Conduit) block.getState();
        holds(!conduit.isActive() && !conduit.isHunting() && conduit.getRange() == 0 && conduit.getFrameBlocks().isEmpty(), "asleep");
        core.extras().answers.put("conduit", Compound.of("active", (byte) 1).with("range", 32).with("frame", new int[] {6, 82, -40, 6, 78, -40}));
        same(List.of(true, false, 32, 2), List.of(conduit.isActive(), conduit.isHunting(), conduit.getRange(), conduit.getFrameBlockCount()));
        same(List.of(block.getRelative(0, 2, 0), block.getRelative(0, -2, 0)), List.copyOf(conduit.getFrameBlocks()));
        Conduit nowhere = (Conduit) Material.CONDUIT.createBlockData().createBlockState();
        fails(IllegalStateException.class, nowhere::getFrameBlockCount);
        fails(IllegalStateException.class, nowhere::getTarget);
        core.extras().answers.clear();
        Zombie zombie = world().spawn(block.getLocation(), Zombie.class);
        holds(conduit.setTarget(zombie) && !conduit.setTarget(zombie) && conduit.hasTarget(), "it has a target");
        same(zombie, ((Conduit) block.getState()).getTarget());
        holds(conduit.setTarget(null) && !conduit.setTarget(null) && !conduit.hasTarget(), "it has none");
        zombie.teleport(block.getLocation().add(7, 0, 0));
        holds(conduit.setTarget(zombie) && conduit.hasTarget(), "it reaches 7 blocks");
        zombie.teleport(block.getLocation().add(8, 0, 0));
        conduit.setTarget(null);
        holds(conduit.setTarget(zombie) && !conduit.hasTarget(), "it does not reach 8");
        zombie.remove();
        holds(!core.tile(0, 6, 80, -40).has("Target"), "the world has none either");
        block.setType(Material.AIR);
        holds(!conduit.setTarget(null) && conduit.getTarget() == null, "it is gone");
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

    public static void sculkIsTold() {
        needsPack();
        Block block = fresh(9, Material.CALIBRATED_SCULK_SENSOR);
        SculkSensor sensor = (SculkSensor) block.getState();
        same(16, sensor.getListenerRange());
        fails(IllegalArgumentException.class, () -> sensor.setListenerRange(0));
        sensor.setListenerRange(3);
        same(16, ((SculkSensor) block.getState()).getListenerRange());
        sensor.update();
        same(3, ((SculkSensor) block.getState()).getListenerRange());
        same(3, core.tile(0, 9, 80, -40).get("Paper.ListenerRange"));
        sensor.setListenerRange(16);
        sensor.update();
        holds(!core.tile(0, 9, 80, -40).has("Paper.ListenerRange"), "the usual range is not saved");
        block.setType(Material.SCULK_SHRIEKER);
        ((SculkShrieker) block.getState()).tryShriek(player("Alice"));
        same(Compound.of("by", player("Alice").getEntityId()), core.extras().orders.get("shriek"));
        block.setType(Material.SCULK_CATALYST);
        SculkCatalyst catalyst = (SculkCatalyst) block.getState();
        catalyst.bloom(block.getRelative(1, 0, 0), 7);
        same(Compound.of("at", new int[] {10, 80, -40}).with("charge", 7), core.extras().orders.get("bloom"));
        catalyst.bloom(Position.fine(-0.5, 63.9, 2), 5);
        same(Compound.of("at", new int[] {-1, 63, 2}).with("charge", 5), core.extras().orders.get("bloom"));
        fails(IllegalArgumentException.class, () -> catalyst.bloom(block, 0));
        block.setType(Material.AIR);
    }

    /** The core counts from the moment it began. */
    public static void bellsSwingAndHum() {
        needsPack();
        Block block = world().getBlockAt(70, 64, 70);
        block.setType(Material.BELL);
        Bell bell = (Bell) block.getState();
        holds(!bell.isShaking() && !bell.isResonating() && bell.getShakingTicks() + bell.getResonatingTicks() == 0, "silent");
        core.extras().answers.putAll(Map.of("swings", 0L, "hums", -1L));
        holds(bell.isShaking() && bell.getShakingTicks() == 0 && !bell.isResonating(), "just rung");
        core.extras().answers.putAll(Map.of("swings", 12L, "hums", 6L));
        same(List.of(true, 12, true, 6), List.of(bell.isShaking(), bell.getShakingTicks(), bell.isResonating(), bell.getResonatingTicks()));
        core.extras().answers.clear();
        block.setType(Material.AIR);
    }

    /** Measured on Paper: the face is that of the piston, also when it pulls. What moves is saved in different forms. */
    public static void movingBlocksAreNamed() {
        needsPack();
        Compound stairs = Compound.of("Properties", Compound.of("facing", "west")).with("Name", "minecraft:oak_stairs");
        for (Object saved : List.of("minecraft:stone", stairs, Compound.of("id", "minecraft:oak_stairs").with("properties", stairs.get("Properties")))) {
            MovingPiston out = moving(Compound.of("blockState", saved).with("facing", (byte) 5).with("extending", (byte) 1));
            same(saved instanceof String ? Material.STONE.createBlockData() : Bukkit.createBlockData("oak_stairs[facing=west]"), out.getMovingBlock());
            same(List.of(BlockFace.EAST, true, false), List.of(out.getDirection(), out.isExtending(), out.isPistonHead()));
        }
        MovingPiston back = moving(Compound.of("facing", (byte) 1).with("source", (byte) 1));
        same(List.of(Material.AIR, BlockFace.UP, false, true),
                List.of(back.getMovingBlock().getMaterial(), back.getDirection(), back.isExtending(), back.isPistonHead()));
    }

    private static MovingPiston moving(Compound inside) {
        return (MovingPiston) BlockStates.loose(Material.MOVING_PISTON.createBlockData(), inside);
    }

    public static void commandBlocksKnowTheirResult() {
        needsPack();
        Block block = fresh(10, Material.COMMAND_BLOCK);
        CommandBlock state = (CommandBlock) block.getState();
        same(Component.empty(), state.lastOutput());
        state.lastOutput(Component.text("done"));
        state.setSuccessCount(4);
        state.update();
        CommandBlock now = (CommandBlock) block.getState();
        same(List.of(Component.text("done"), 4), List.of(now.lastOutput(), now.getSuccessCount()));
        now.setCommand("say hi");
        same(List.of("say hi", 0), List.of(now.getCommand(), now.getSuccessCount()));
        now.setCommand(null);
        same("", now.getCommand());
        CommandMinecart cart = world().spawn(block.getLocation(), CommandMinecart.class);
        cart.lastOutput(Component.text("done"));
        cart.setSuccessCount(4);
        same(List.of(Component.text("done"), 4), List.of(cart.lastOutput(), cart.getSuccessCount()));
        cart.setCommand("say hi");
        same(List.of("say hi", 0), List.of(cart.getCommand(), cart.getSuccessCount()));
        cart.setName("Ann");
        same("Ann", cart.getName());
        cart.setName(null);
        same("@", cart.getName());
        cart.remove();
        block.setType(Material.AIR);
    }

    public static void spawnersWaitForPlayers() {
        needsPack();
        Location at = player("Alice").getLocation();
        Block block = at.getBlock().getRelative(0, 5, 0);
        block.setType(Material.SPAWNER);
        CreatureSpawner spawner = (CreatureSpawner) block.getState();
        spawner.setRequiredPlayerRange(6);
        holds(spawner.isActivated(), "somebody is near");
        spawner.setRequiredPlayerRange(3);
        holds(!spawner.isActivated(), "nobody is near enough");
        spawner.setRequiredPlayerRange(-1);
        holds(spawner.isActivated(), "somebody is in the world");
        spawner.setRequiredPlayerRange(0);
        holds(!spawner.isActivated(), "nobody will do");
        CreatureSpawner nowhere = (CreatureSpawner) Material.SPAWNER.createBlockData().createBlockState();
        fails(IllegalStateException.class, nowhere::isActivated);
        fails(IllegalStateException.class, nowhere::resetTimer);
        spawner.setRequiredPlayerRange(6);
        player("Alice").setAffectsSpawning(false);
        holds(!spawner.isActivated(), "nobody counts");
        player("Alice").setAffectsSpawning(true);
        spawner.setMaxSpawnDelay(51);
        spawner.setMinSpawnDelay(50);
        int before = ((CreatureSpawner) block.getState()).getDelay();
        spawner.resetTimer();
        same(List.of(50, before), List.of(spawner.getDelay(), ((CreatureSpawner) block.getState()).getDelay()));
        spawner.update();
        same(50, ((CreatureSpawner) block.getState()).getDelay());
        block.setType(Material.AIR);
    }

    /** A fluid is the same everywhere, but where it stands and runs depends on the blocks around. */
    public static void fluidsAreNamed() throws InterruptedException {
        fluid("fluid:1,64,1", Compound.builder().put("id", 3).put("type", "minecraft:water").put("level", 6).put("source", (byte) 0).put("falling", (byte) 1).build());
        fluid("fluid:2,64,1,3", Compound.builder().put("height", 1f).put("flow", List.of(0.0, -1.0, 0.0)).build());
        fluid("fluid:3,64,1", Compound.builder().put("id", 1).put("type", "minecraft:water").put("level", 8).put("source", (byte) 1).build());
        Location beside = new Location(world(), 2, 64, 1);
        FluidData water = world().getFluidData(1, 64, 1);
        same(List.of(Fluid.WATER, 6, false, 1f, new Vector(0, -1, 0)),
                List.of(water.getFluidType(), water.getLevel(), water.isSource(), water.computeHeight(beside), water.computeFlowDirection(beside)));
        holds(water instanceof FlowingFluidData flowing && flowing.isFalling() && water.equals(water.clone()), water + " falls");
        FluidData spring = world().getFluidData(new Location(world(), 3, 64, 1));
        holds(spring.isSource() && spring instanceof FallingFluidData still && !still.isFalling() && !(spring instanceof FlowingFluidData), spring + " is a spring");
        FluidData none = world().getFluidData(4, 64, 1);
        same(List.of(Fluid.EMPTY, 0, false), List.of(none.getFluidType(), none.getLevel(), none.isSource()));
        fluid("fluid:4000,64,1", Compound.of("type", "minecraft:lava"));
        holds(!world().isChunkLoaded(250, 0), "nobody has been there");
        elsewhere(() -> same(Fluid.LAVA, world().getFluidData(4000, 64, 1).getFluidType()));
    }

    private static void fluid(String field, Compound about) {
        Live.core().worldSet(0, field, NbtWriter.network(about));
    }
}
