package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.player;
import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.same;

import com.google.gson.JsonParser;
import gopher.gen.Crafted;
import gopher.live.inventory.HostInventory;
import gopher.live.inventory.HostPlayerInventory;
import gopher.live.inventory.Mirrors;
import gopher.live.recipe.Choices;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Snbt;
import java.lang.reflect.Field;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.Callable;
import java.util.concurrent.CyclicBarrier;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import net.kyori.adventure.bossbar.BossBar;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.GameMode;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.block.Block;
import org.bukkit.block.Chest;
import org.bukkit.block.DoubleChest;
import org.bukkit.block.ShulkerBox;
import org.bukkit.entity.Item;
import org.bukkit.entity.Player;
import org.bukkit.entity.Zombie;
import org.bukkit.event.EventHandler;
import org.bukkit.event.HandlerList;
import org.bukkit.event.Listener;
import org.bukkit.event.inventory.InventoryClickEvent;
import org.bukkit.event.inventory.InventoryCloseEvent;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.event.inventory.InventoryType.SlotType;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.inventory.BlastingRecipe;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.FurnaceInventory;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.ItemType;
import org.bukkit.inventory.PlayerInventory;
import org.bukkit.inventory.RecipeChoice;
import org.bukkit.inventory.ShapedRecipe;
import org.bukkit.inventory.ShapelessRecipe;
import org.bukkit.inventory.SmithingInventory;
import org.bukkit.inventory.SmithingTransformRecipe;
import org.bukkit.inventory.meta.BlockStateMeta;

/** Inventories of players, blocks and plugins. */
final class InventoryChecks {
    private InventoryChecks() {}

    private static ItemStack stones(int amount) {
        return new ItemStack(Material.STONE, amount);
    }

    public static void typesOfPlayerSlots() {
        Player alice = player("Alice");
        alice.closeInventory();
        var mode = alice.getGameMode();
        try {
            alice.setGameMode(GameMode.SURVIVAL);
            InventoryView own = alice.getOpenInventory();
            same(SlotType.RESULT, own.getSlotType(0));
            same(SlotType.ARMOR, own.getSlotType(5));
            same(SlotType.ARMOR, own.getSlotType(8));
            same(SlotType.CONTAINER, own.getSlotType(9));
            same(SlotType.CONTAINER, own.getSlotType(35));
            same(SlotType.QUICKBAR, own.getSlotType(36));
            same(SlotType.QUICKBAR, own.getSlotType(45));
            same(SlotType.QUICKBAR, own.getSlotType(47));
            alice.setGameMode(GameMode.CREATIVE);
            InventoryView creative = alice.getOpenInventory();
            same(SlotType.CONTAINER, creative.getSlotType(0));
            same(SlotType.CONTAINER, creative.getSlotType(5));
            same(SlotType.CONTAINER, creative.getSlotType(33));
            same(SlotType.QUICKBAR, creative.getSlotType(34));
            for (int size : new int[] {9, 27, 54}) {
                InventoryView chest = alice.openInventory(Bukkit.createInventory(null, size));
                int first = size + 29;
                same(0, chest.convertSlot(size + 27));
                same(SlotType.CONTAINER, chest.getSlotType(first - 1));
                same(SlotType.QUICKBAR, chest.getSlotType(first));
                same(SlotType.QUICKBAR, chest.getSlotType(chest.countSlots()));
                same(SlotType.OUTSIDE, chest.getSlotType(InventoryView.OUTSIDE));
                alice.closeInventory();
            }
        } finally {
            alice.closeInventory();
            alice.setGameMode(mode);
        }
    }

    public static void itemsAreAddedAndTaken() {
        Inventory chest = Bukkit.createInventory(null, 9);
        same(Map.of(), new HashMap<>(chest.addItem(stones(40), stones(40))));
        same(64, chest.getItem(0).getAmount());
        same(16, chest.getItem(1).getAmount());
        same(2, chest.firstEmpty());
        same(0, chest.first(Material.STONE));
        holds(chest.contains(Material.STONE, 80) && !chest.contains(Material.STONE, 81), "80 stones");
        same(Map.of(), new HashMap<>(chest.removeItem(stones(70))));
        same(10, Arrays.stream(chest.getContents()).filter(item -> item != null).mapToInt(ItemStack::getAmount).sum());
        ItemStack[] full = new ItemStack[9];
        Arrays.fill(full, stones(64));
        chest.setContents(full);
        same(5, chest.addItem(stones(5)).get(0).getAmount());
        same(-1, chest.firstEmpty());
        chest.clear();
        holds(chest.isEmpty(), "empty");
        fails(IllegalArgumentException.class, () -> Bukkit.createInventory(null, 10));
        for (int slot : new int[] {-1, 9, Integer.MAX_VALUE}) {
            fails(ArrayIndexOutOfBoundsException.class, () -> chest.getItem(slot));
            fails(ArrayIndexOutOfBoundsException.class, () -> chest.setItem(slot, stones(1)));
        }
        holds(chest.isEmpty(), "the invalid writes left no items");
    }

    public static void oneInventoryForConcurrentReaders() throws Exception {
        try (var threads = Executors.newFixedThreadPool(4)) {
            for (int i = 0; i < 12; i++) {
                int id = core.join("FirstAccess");
                try {
                    Player owner = player("FirstAccess");
                    var ready = new CyclicBarrier(4);
                    Callable<PlayerInventory> read = () -> {
                        ready.await(10, TimeUnit.SECONDS);
                        PlayerInventory inventory = owner.getInventory();
                        holds(inventory.getHolder() == owner, "owner visible to the reader");
                        return inventory;
                    };
                    for (var answer : threads.invokeAll(List.of(read, read, read, read))) {
                        PlayerInventory inventory = answer.get();
                        holds(inventory == owner.getInventory(), "one inventory per player");
                    }
                } finally {
                    core.quit(id);
                }
            }
        }
    }

    /** Plugins may still change what somebody has after the quit. */
    public static void theOwnInventoryClosesBehindTheQuit() {
        Player paula = player("Paula");
        paula.getInventory().setItem(3, stones(5));
        BossBar bar = BossBar.bossBar(Component.text("Arena"), 1, BossBar.Color.RED, BossBar.Overlay.PROGRESS);
        List<String> heard = new ArrayList<>();
        Listener listener = new Listener() {
            @EventHandler
            void on(PlayerQuitEvent event) {
                heard.add("quit");
            }

            @EventHandler
            void on(InventoryCloseEvent event) {
                heard.add(event.getReason() + " " + event.getInventory().getType());
                event.getPlayer().getInventory().clear();
                event.getPlayer().showBossBar(bar);
            }
        };
        Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
        try {
            core.quit(paula.getEntityId());
        } finally {
            HandlerList.unregisterAll(listener);
        }
        same(List.of("quit", "DISCONNECT CRAFTING"), heard);
        holds(paula.getInventory().isEmpty(), "the stones do not come back");
        holds(!bar.viewers().iterator().hasNext(), "nobody is there to see the bar");
    }

    public static void theEndOfAPlayerInventory() {
        PlayerInventory inventory = player("Alice").getInventory();
        int end = inventory.getSize();
        same(null, inventory.getItem(end));
        same(null, inventory.getItem(Integer.MAX_VALUE));
        fails(ArrayIndexOutOfBoundsException.class, () -> inventory.getItem(-1));
        fails(ArrayIndexOutOfBoundsException.class, () -> inventory.setItem(end, stones(2)));
        fails(ArrayIndexOutOfBoundsException.class, () -> inventory.setItem(-1, stones(2)));
        fails(ArrayIndexOutOfBoundsException.class, () -> inventory.clear(end));
    }

    public static void repeatedInventoryReadsSeeWhatWasLent() {
        Player alice = player("Alice");
        int id = alice.getEntityId();
        PlayerInventory inventory = alice.getInventory();
        inventory.setItem(8, stones(2));
        try {
            gopher.link.TestRegion.inventoryRevision(Live.region(), id, core.inventoryRevision(id));
            same(stones(2), inventory.getItem(8));
            Lent.lender(new Lent.Lender() {
                private boolean told;

                @Override
                public void hurry() {
                    if (!told) {
                        told = true;
                        Live.core().playerSetInvItem(id, (short) 8, Stacks.toWire(stones(6)));
                        gopher.link.TestRegion.inventoryRevision(Live.region(), id, core.inventoryRevision(id));
                    }
                }

                @Override
                public void collect(boolean isLast) {}

                @Override
                public void changed() {}
            });
            same(stones(6), inventory.getItem(8));
        } finally {
            Lent.lender(null);
            gopher.link.TestRegion.inventoryRevision(Live.region(), id, -1);
            inventory.clear();
        }
    }

    public static void repeatedInventoryReadsFollowThePlayerRevision() {
        Player alice = player("Alice");
        int id = alice.getEntityId();
        PlayerInventory inventory = alice.getInventory();
        inventory.clear();
        inventory.setItem(8, stones(2));
        try {
            gopher.link.TestRegion.inventoryRevision(Live.region(), id, core.inventoryRevision(id));
            same(stones(2), inventory.getItem(8));
            List<Integer> calls = core.record();
            ItemStack first = inventory.getItem(8);
            same(stones(2), first);
            same(List.of(), calls);
            ItemStack[] contents = inventory.getStorageContents();
            contents[8] = null;
            calls = core.record();
            same(stones(2), inventory.getContents()[8]);
            same(8, inventory.first(Material.STONE));
            same(null, inventory.getItem(6));
            same(List.of(), calls);
            first.clone().setAmount(15);
            same(stones(2), inventory.getItem(8));
            first.setAmount(4);
            same(4, core.carried(id, 8).count());
            gopher.link.TestRegion.inventoryRevision(Live.region(), id, core.inventoryRevision(id));
            same(stones(4), inventory.getItem(8));
            Live.core().playerSetInvItem(id, (short) 8, gopher.value.item.Stacks.toWire(stones(7)));
            gopher.link.TestRegion.inventoryRevision(Live.region(), id, core.inventoryRevision(id));
            same(stones(7), inventory.getStorageContents()[8]);
            first.setAmount(5);
            same(7, core.carried(id, 8).count());
            gopher.link.TestRegion.inventoryRevision(Live.region(), id, -1);
            Live.core().playerSetInvItem(id, (short) 8, gopher.value.item.Stacks.toWire(stones(12)));
            same(stones(12), inventory.getItem(8));

            ItemStack large = stones(1);
            large.editMeta(meta -> meta.getPersistentDataContainer().set(NamespacedKey.minecraft("large"),
                    org.bukkit.persistence.PersistentDataType.BYTE_ARRAY, new byte[33 * 1024]));
            inventory.setItem(8, large);
            gopher.link.TestRegion.inventoryRevision(Live.region(), id, core.inventoryRevision(id));
            same(large, inventory.getItem(8));
            calls = core.record();
            same(large, inventory.getItem(8));
            same(1, calls.size());
        } finally {
            gopher.link.TestRegion.inventoryRevision(Live.region(), id, -1);
            inventory.clear();
        }
    }

    /** Plugins that are older than windows with changing titles write into the container. */
    @SuppressWarnings("deprecation")
    public static void titlesCanBeWrittenIntoTheContainer() throws ReflectiveOperationException {
        Inventory menu = Bukkit.createInventory(null, 9, "one");
        Field container = Class.forName("org.bukkit.craftbukkit.inventory.CraftInventory").getDeclaredField("inventory");
        container.setAccessible(true);
        Field title = Class.forName("org.bukkit.craftbukkit.inventory.CraftInventoryCustom$MinecraftInventory").getDeclaredField("title");
        title.setAccessible(true);
        same("one", title.get(container.get(menu)));
        title.set(container.get(menu), "§4two");
        same("§4two", player("Alice").openInventory(menu).getTitle());
    }

    /** The numbers of windows come again. */
    public static void windowsAreNotTakenForOlderOnes() {
        Player alice = player("Alice");
        core.numberWindowsFrom(7);
        Inventory first = Bukkit.createInventory(null, 9);
        Inventory second = Bukkit.createInventory(null, 18);
        alice.openInventory(first);
        core.closeWindow(alice.getEntityId(), "PLAYER");
        core.numberWindowsFrom(7);
        List<Inventory> clicked = new ArrayList<>();
        Listener listener = new Listener() {
            @EventHandler
            void on(InventoryClickEvent event) {
                clicked.add(event.getInventory());
            }
        };
        core.open(alice.getEntityId(), ((gopher.live.inventory.HostInventory) second).id());
        Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
        LiveChecks.runtime.plugins().subscriptions().refresh();
        core.click(alice.getEntityId(), 0);
        HandlerList.unregisterAll(listener);
        same(List.of(second), clicked);
        alice.closeInventory();
    }

    public static void crafterResultsFollowTheWindow() {
        Player alice = player("Alice");
        PlayerInventory carried = alice.getInventory();
        Inventory source = Bukkit.createInventory(null, InventoryType.CRAFTER);
        try {
            InventoryView view = alice.openInventory(source);
            Inventory top = view.getTopInventory();
            same(9, source.getSize());
            same(10, top.getSize());
            same(9, top.getContents().length);
            same(9, top.getStorageContents().length);
            same(10 + carried.getSize(), view.countSlots());
            holds(view.getInventory(9) == carried && view.getInventory(45) == top, "crafter result follows hotbar");
            same(9, view.convertSlot(9));
            same(0, view.convertSlot(36));
            same(9, view.convertSlot(45));
            same(InventoryType.SlotType.QUICKBAR, view.getSlotType(36));
            same(InventoryType.SlotType.RESULT, view.getSlotType(45));
            carried.setItem(9, stones(2));
            same(stones(2), view.getItem(9));
            holds(view.getItem(45).isEmpty(), "empty result");
            view.setItem(45, stones(3));
            same(stones(3), top.getItem(9));
            top.getItem(9).setAmount(4);
            same(stones(4), view.getItem(45));
            source.clear();
            same(stones(4), view.getItem(45));
            same(stones(2), carried.getItem(9));
            holds(top.isEmpty() && !top.contains(Material.STONE), "the result is outside storage");
            top.setStorageContents(new ItemStack[9]);
            same(null, top.getItem(9));
            ItemStack[] all = new ItemStack[10];
            all[9] = stones(5);
            top.setContents(all);
            same(stones(5), view.getItem(45));
            fails(ArrayIndexOutOfBoundsException.class, () -> source.getItem(9));
            fails(IndexOutOfBoundsException.class, () -> view.getItem(46));
            alice.closeInventory();
            same(null, alice.openInventory(source).getTopInventory().getItem(9));
            alice.closeInventory();
            Inventory custom = Bukkit.createInventory(alice, InventoryType.CRAFTER);
            InventoryView own = alice.openInventory(custom);
            same(9, own.getTopInventory().getSize());
            same(stones(2), own.getItem(45));
            holds(own.getInventory(45) == carried, "a custom window keeps the player slots");
        } finally {
            alice.closeInventory();
            carried.clear(9);
        }
    }

    public static void menuTopsShareTheUnderlyingInventory() {
        Player alice = player("Alice");
        try {
            for (InventoryType type : List.of(InventoryType.HOPPER, InventoryType.DISPENSER, InventoryType.DROPPER,
                    InventoryType.FURNACE, InventoryType.BLAST_FURNACE, InventoryType.SMOKER, InventoryType.BREWING,
                    InventoryType.CRAFTER)) {
                Inventory made = Bukkit.createInventory(null, type);
                same(null, made.getLocation());
                Inventory top = alice.openInventory(made).getTopInventory();
                holds(top != made && top.equals(made) && made.equals(top), "a menu has its own wrapper");
                same(made.hashCode(), top.hashCode());
                holds(top == alice.getOpenInventory().getTopInventory(), "the same open menu");
                var origin = new org.bukkit.Location(alice.getWorld(), 0, 0, 0);
                same(origin, top.getLocation());
                top.getLocation().add(1, 2, 3);
                same(origin, made.getLocation());
                made.setMaxStackSize(17);
                same(17, top.getMaxStackSize());
                top.setMaxStackSize(16);
                same(16, made.getMaxStackSize());
                made.setItem(0, stones(3));
                same(stones(3), top.getItem(0));
                top.setItem(0, stones(5));
                same(stones(5), made.getItem(0));
                alice.closeInventory();
                same(origin, made.getLocation());
                Inventory next = alice.openInventory(made).getTopInventory();
                holds(top != next && top.equals(next), "another view of the same inventory");
                same(stones(5), next.getItem(0));
                alice.closeInventory();

                Inventory owned = Bukkit.createInventory(alice, type);
                holds(owned == alice.openInventory(owned).getTopInventory(), "a custom window keeps its inventory");
                same(null, owned.getLocation());
                alice.closeInventory();
            }
        } finally {
            alice.closeInventory();
        }
    }

    public static void settingAirLeavesTheBackingMirrorAttached() {
        var slot = new ArrayList<>(List.of(Stacks.unwrap(stones(4))));
        var plugin = Mirrors.of(slot.getFirst(), slot::getFirst, item -> slot.set(0, Stacks.unwrap(item).clone()));
        var retained = plugin.view();
        plugin.setType(Material.AIR);
        same(ItemStack.empty(), plugin);
        same(stones(4), retained);
        same(stones(4), slot.getFirst());
        retained.setAmount(2);
        same(stones(2), slot.getFirst());
        plugin.setType(Material.APPLE);
        plugin.setAmount(9);
        same(stones(2), slot.getFirst());
    }

    public static void mirrorsShareComponentsButNotChanges() {
        var original = Stacks.unwrap(new ItemStack(Material.DIAMOND_SWORD));
        original.editMeta(meta -> meta.setUnbreakable(true));
        var slot = new ArrayList<>(List.of(original));
        var view = Mirrors.of(original, slot::getFirst, item -> slot.set(0, Stacks.unwrap(item).clone()));
        holds(view != original && view.isMirror() && !original.isMirror(), "separate views");
        holds(!original.patch().isEmpty() && original.patch() == view.patch(), "reuse the immutable components");
        view.editMeta(meta -> meta.setUnbreakable(false));
        holds(original.getItemMeta().isUnbreakable(), "the original stays unchanged");
        holds(!slot.getFirst().getItemMeta().isUnbreakable(), "the slot follows the edit");
        view.clone().setAmount(3);
        same(1, slot.getFirst().getAmount());
        slot.set(0, Stacks.unwrap(stones(7)));
        view.setAmount(2);
        same(stones(7), slot.getFirst());
    }

    public static void allViewsOfAPlayerSlotSeeItsChanges() {
        Player alice = player("Alice");
        PlayerInventory inventory = alice.getInventory();
        int slot = 23;
        inventory.setItem(slot, stones(5));
        ItemStack first = inventory.getItem(slot);
        ItemStack second = inventory.getContents()[slot];
        ItemStack third = inventory.getStorageContents()[slot];
        ItemStack copy = first.clone();
        holds(first != second && first != third, "separate wrappers");
        first.setAmount(7);
        same(7, second.getAmount());
        same(7, third.getAmount());
        same(5, copy.getAmount());
        inventory.setItem(slot + 1, stones(3));
        second.editMeta(meta -> meta.setUnbreakable(true));
        holds(first.getItemMeta().isUnbreakable(), "same components");
        same(third, inventory.getItem(slot));
        third.setAmount(0);
        same(null, inventory.getItem(slot));
        holds(first.isEmpty(), "empty in all views");
        first.setAmount(2);
        same(2, second.getAmount());
        same(2, core.carried(alice.getEntityId(), slot).count());
        inventory.clear();
    }

    public static void armorAndExtraContentsShareOnlyTheirSlots() {
        Player alice = player("Alice");
        int id = alice.getEntityId();
        PlayerInventory inventory = alice.getInventory();
        inventory.clear();
        try {
            inventory.setItem(35, stones(8));
            inventory.setBoots(new ItemStack(Material.IRON_BOOTS));
            inventory.setHelmet(new ItemStack(Material.IRON_HELMET));
            inventory.setItemInOffHand(stones(2));
            gopher.link.TestRegion.inventoryRevision(Live.region(), id, core.inventoryRevision(id));
            List<Integer> calls = core.record();
            ItemStack[] extra = inventory.getExtraContents();
            same(List.of(124), calls);
            same(inventory.getSize() - 40, extra.length);
            same(stones(2), extra[0]);
            ItemStack[] armor = inventory.getArmorContents();
            same(4, armor.length);
            same(List.of(124), calls);
            same(Material.IRON_BOOTS, armor[0].getType());
            same(null, armor[1]);
            same(null, armor[2]);
            same(Material.IRON_HELMET, armor[3].getType());
            calls = core.record();
            ItemStack[] all = inventory.getContents();
            same(stones(8), all[35]);
            same(List.of(), calls);
            holds(extra[0] != all[40] && armor[3] != all[39], "separate wrappers");
            extra[0].setAmount(5);
            same(5, all[40].getAmount());
            same(5, core.carried(id, 40).count());
            gopher.link.TestRegion.inventoryRevision(Live.region(), id, core.inventoryRevision(id));
            armor[3].editMeta(meta -> meta.setUnbreakable(true));
            holds(all[39].getItemMeta().isUnbreakable(), "shared helmet");
            armor[0] = null;
            extra[0] = null;
            gopher.link.TestRegion.inventoryRevision(Live.region(), id, core.inventoryRevision(id));
            same(Material.IRON_BOOTS, inventory.getBoots().getType());
            same(stones(5), inventory.getExtraContents()[0]);
            inventory.clear();
            gopher.link.TestRegion.inventoryRevision(Live.region(), id, core.inventoryRevision(id));
            same(null, inventory.getExtraContents()[0]);
            same(null, inventory.getArmorContents()[3]);
        } finally {
            gopher.link.TestRegion.inventoryRevision(Live.region(), id, -1);
            inventory.clear();
        }
    }

    public static void transfersReturnTheRemainingInput() {
        Inventory chest = Bukkit.createInventory(null, 9);
        ItemStack[] items = new ItemStack[9];
        Arrays.fill(items, stones(64));
        items[0] = stones(60);
        items[1] = stones(60);
        chest.setContents(items);
        ItemStack offer = stones(12);
        var left = chest.addItem(offer);
        holds(left.get(0) == offer, "the leftover must be the original stack");
        same(4, offer.getAmount());
        same(64, chest.getItem(0).getAmount());
        same(64, chest.getItem(1).getAmount());
        ItemStack full = stones(9);
        holds(chest.addItem(full).get(0) == full, "a full inventory returned a copy");

        chest.clear();
        ItemStack large = stones(130);
        holds(chest.addItem(large).isEmpty(), "room for all three stacks");
        same(2, large.getAmount());
        same(2, chest.getItem(2).getAmount());

        ItemStack exact = stones(128);
        holds(chest.removeItem(exact).isEmpty(), "two full stacks present");
        same(128, exact.getAmount());
        ItemStack wanted = stones(5);
        var missing = chest.removeItem(wanted);
        holds(missing.get(0) == wanted, "the missing amount must be on the request");
        same(3, wanted.getAmount());
        holds(chest.isEmpty(), "the final two items were taken");
    }

    public static void equalReplacementsDetachExistingViews() {
        Player alice = player("Alice");
        PlayerInventory inventory = alice.getInventory();
        int slot = 23;
        inventory.setItem(slot, stones(5));
        ItemStack before = inventory.getItem(slot);
        ItemStack other = inventory.getItem(slot);
        inventory.setItem(slot, before);
        other.setAmount(9);
        same(5, inventory.getItem(slot).getAmount());
        same(9, before.getAmount());
        ItemStack replaced = inventory.getItem(slot);
        Live.core().playerSetInvItem(alice.getEntityId(), (short) slot, Stacks.toWire(stones(5)));
        replaced.setAmount(12);
        same(stones(5), inventory.getItem(slot));
        ItemStack old = inventory.getItem(slot);
        inventory.clear(slot);
        inventory.setItem(slot, stones(5));
        old.setAmount(14);
        same(stones(5), inventory.getItem(slot));
        inventory.clear();
    }

    public static void addingALiveInputCanReopenAnEarlierSlot() {
        Inventory chest = Bukkit.createInventory(null, 9);
        chest.setItem(0, stones(64));
        chest.setItem(1, stones(7));
        ItemStack input = chest.getItem(0);
        ItemStack other = chest.getContents()[0];

        holds(chest.addItem(input).isEmpty(), "the remainder fits back in the first slot");
        same(14, input.getAmount());
        same(14, other.getAmount());
        same(14, chest.getItem(0).getAmount());
        same(64, chest.getItem(1).getAmount());
        same(null, chest.getItem(2));
        other.setAmount(2);
        same(2, input.getAmount());
        same(14, chest.getItem(0).getAmount());
    }

    public static void splittingALiveInputCanReopenItsOwnSlot() {
        Inventory chest = Bukkit.createInventory(null, 9);
        chest.setItem(0, stones(65));
        ItemStack input = chest.getItem(0);
        holds(chest.addItem(input).isEmpty(), "all items fit");
        same(2, input.getAmount());
        same(stones(2), chest.getItem(0));
        same(stones(64), chest.getItem(1));
        same(null, chest.getItem(2));
    }

    public static void transfersAdjustTheOldStackBeforeReplacingIt() {
        Inventory chest = Bukkit.createInventory(null, 9);
        chest.setItem(0, stones(4));
        ItemStack first = chest.getItem(0);
        ItemStack second = chest.getStorageContents()[0];
        chest.addItem(stones(2));
        same(6, first.getAmount());
        same(6, second.getAmount());
        first.setAmount(11);
        same(11, second.getAmount());
        same(6, chest.getItem(0).getAmount());

        ItemStack before = chest.getItem(0);
        chest.removeItem(stones(2));
        same(4, before.getAmount());
        before.setAmount(7);
        same(4, chest.getItem(0).getAmount());

        ItemStack removed = chest.getItem(0);
        chest.removeItem(stones(4));
        same(4, removed.getAmount());
        removed.setAmount(3);
        same(null, chest.getItem(0));
    }

    public static void repeatedReadsOfACustomSlotShareItsItem() {
        Inventory inventory = Bukkit.createInventory(null, 9);
        ItemStack source = stones(4);
        inventory.setItem(4, source);
        inventory.setItem(5, source);
        ItemStack a = inventory.getItem(4);
        ItemStack b = inventory.getStorageContents()[4];
        ItemStack c = inventory.getContents()[4];
        holds(a != b && a != c && b != c, "each read needs a wrapper");
        a.setAmount(3);
        same(3, b.getAmount());
        inventory.setItem(2, new ItemStack(Material.APPLE));
        b.setAmount(5);
        same(5, a.getAmount());
        same(5, c.getAmount());
        same(5, inventory.getItem(4).getAmount());
        same(4, inventory.getItem(5).getAmount());
        same(4, source.getAmount());

        c.setAmount(0);
        same(null, inventory.getItem(4));
        a.setAmount(6);
        same(6, inventory.getItem(4).getAmount());
        inventory.setItem(4, b);
        c.setAmount(8);
        same(8, a.getAmount());
        same(6, inventory.getItem(4).getAmount());
        ItemStack next = inventory.getItem(4);
        inventory.setContents(inventory.getContents());
        next.setAmount(9);
        same(6, inventory.getItem(4).getAmount());

        ItemStack last = inventory.getItem(4);
        int id = ((HostInventory) inventory).id();
        Live.core().invSet(id, 4, Stacks.toWire(stones(6)));
        last.setAmount(11);
        same(6, inventory.getItem(4).getAmount());
    }

    /** A stack from a slot changes the slot, but only while the slot still holds it. */
    public static void stacksWriteIntoTheirSlot() {
        PlayerInventory inventory = player("Alice").getInventory();
        inventory.setItem(4, stones(10));
        ItemStack held = inventory.getItem(4);
        held.setAmount(3);
        same(3, core.carried(player("Alice").getEntityId(), 4).count());
        held.setAmount(2);
        same(2, inventory.getItem(4).getAmount());
        inventory.setItem(4, new ItemStack(Material.DIAMOND));
        held.setAmount(64);
        same(new ItemStack(Material.DIAMOND), inventory.getItem(4));
        ItemStack last = inventory.getItem(4);
        last.setAmount(0);
        same(null, inventory.getItem(4));
        ItemStack mine = stones(7);
        inventory.setItem(4, mine);
        mine.setAmount(1);
        same(7, inventory.getItem(4).getAmount());
        inventory.clear();
    }

    /** Two plugins take an item each. When the second one is not heard, its reward is free. */
    public static void allStacksOfOnePlaceSeeItsChanges() {
        Player alice = player("Alice");
        Block block = world().getBlockAt(0, 97, 0);
        block.setType(Material.CHEST);
        Inventory chest = Live.inventories().of(block, true);
        chest.setItem(3, stones(5));
        ItemStack first = chest.getItem(3);
        ItemStack second = chest.getContents()[3];
        takeOne(first);
        takeOne(second);
        same(3, chest.getItem(3).getAmount());
        chest.setItem(3, new ItemStack(Material.DIAMOND));
        takeOne(first);
        same(new ItemStack(Material.DIAMOND), chest.getItem(3));

        alice.setItemOnCursor(stones(5));
        ItemStack cursor = alice.getItemOnCursor();
        ItemStack again = alice.getItemOnCursor();
        takeOne(cursor);
        takeOne(again);
        same(stones(3), alice.getItemOnCursor());
        alice.setItemOnCursor(null);

        Zombie zombie = world().spawn(alice.getLocation(), Zombie.class);
        zombie.getEquipment().setHelmet(stones(5));
        ItemStack helmet = zombie.getEquipment().getHelmet();
        ItemStack hat = zombie.getEquipment().getHelmet();
        takeOne(helmet);
        takeOne(hat);
        same(stones(3), zombie.getEquipment().getHelmet());
        zombie.remove();
    }

    private static void takeOne(ItemStack stack) {
        stack.setAmount(stack.getAmount() - 1);
    }

    /** One handler takes what the event names, another one what the hand holds. */
    public static void eventsShareTheItemInTheHand() {
        PlayerInventory inventory = player("Alice").getInventory();
        inventory.setHeldItemSlot(2);
        inventory.setItem(2, stones(5));
        ItemStack ofEvent = ((HostPlayerInventory) inventory).held(0, Stacks.toWire(stones(5)));
        ItemStack ofHand = inventory.getItemInMainHand();
        takeOne(ofHand);
        takeOne(ofEvent);
        same(stones(3), inventory.getItem(2));
        inventory.clear();
    }

    /** Plugins ask a database first and take the voucher on the thread that got the answer. */
    public static void otherThreadsTakeItemsToo() throws Exception {
        PlayerInventory inventory = player("Alice").getInventory();
        Inventory shop = Bukkit.createInventory(null, 9);
        inventory.setItem(5, stones(5));
        inventory.setItem(6, stones(5));
        shop.setItem(1, stones(5));
        ItemStack[] vouchers = {inventory.getItem(5), inventory.getItem(6), shop.getItem(1)};
        Thread other = new Thread(() -> {
            for (ItemStack voucher : vouchers) {
                takeOne(voucher);
            }
        });
        other.start();
        other.join();
        inventory.setItem(6, new ItemStack(Material.DIAMOND));
        ticks(1);
        same(stones(4), inventory.getItem(5));
        same(new ItemStack(Material.DIAMOND), inventory.getItem(6));
        same(stones(4), shop.getItem(1));
        inventory.clear();
    }

    /** What players take out of a box in the hand must not be in the box when the plugin puts it back into its item. */
    public static void boxesInTheHandLoseWhatIsTaken() {
        needsPack();
        Player alice = player("Alice");
        ItemStack item = new ItemStack(Material.SHULKER_BOX);
        BlockStateMeta meta = (BlockStateMeta) item.getItemMeta();
        ShulkerBox box = (ShulkerBox) meta.getBlockState();
        box.getInventory().setItem(0, stones(5));
        box.getInventory().setItem(1, stones(7));
        InventoryView view = alice.openInventory(box.getInventory());
        view.getTopInventory().setItem(0, null); // as a click does
        view.getTopInventory().setItem(2, new ItemStack(Material.DIAMOND));
        same(null, box.getInventory().getItem(0));
        box.getInventory().setItem(1, stones(6));
        same(stones(6), view.getTopInventory().getItem(1));
        alice.closeInventory();
        meta.setBlockState(box);
        item.setItemMeta(meta);
        Inventory now = ((ShulkerBox) ((BlockStateMeta) item.getItemMeta()).getBlockState()).getInventory();
        same(null, now.getItem(0));
        same(stones(6), now.getItem(1));
        same(new ItemStack(Material.DIAMOND), now.getItem(2));
    }

    /** The same goes for the cursor, for what creatures wear and for things on the ground. Otherwise items double. */
    public static void oldStacksChangeNothing() {
        Player alice = player("Alice");
        alice.setItemOnCursor(stones(5));
        ItemStack cursor = alice.getItemOnCursor();
        cursor.setAmount(4);
        same(stones(4), alice.getItemOnCursor());
        alice.setItemOnCursor(null);
        cursor.setAmount(3);
        same(true, alice.getItemOnCursor().isEmpty());
        Zombie zombie = world().spawn(alice.getLocation(), Zombie.class);
        zombie.getEquipment().setHelmet(stones(1));
        ItemStack helmet = zombie.getEquipment().getHelmet();
        zombie.getEquipment().setHelmet(null);
        helmet.setAmount(2);
        same(true, zombie.getEquipment().getHelmet().isEmpty());
        Item item = world().dropItem(alice.getLocation(), stones(5));
        ItemStack lying = item.getItemStack();
        lying.setAmount(4);
        same(stones(4), item.getItemStack());
        item.setItemStack(new ItemStack(Material.DIAMOND));
        lying.setAmount(64);
        same(new ItemStack(Material.DIAMOND), item.getItemStack());
    }

    public static void stopAtTheRequestedNumberOfStacks() {
        Inventory chest = Bukkit.createInventory(null, 9);
        chest.setItem(0, stones(1));
        chest.setItem(1, stones(3));
        chest.setItem(3, stones(3));
        chest.setItem(8, stones(3));
        class Pattern extends ItemStack {
            int reads;

            Pattern() {
                super(Material.STONE, 3);
            }

            @Override
            public int getAmount() {
                reads++;
                return super.getAmount();
            }
        }
        Pattern pattern = new Pattern();
        pattern.reads = 0;
        same(true, chest.contains(pattern, 2));
        same(3, pattern.reads);
        same(true, chest.contains(stones(3), 3));
        same(false, chest.contains(stones(3), 4));
        same(true, chest.containsAtLeast(stones(3), 10));
        same(false, chest.contains((ItemStack) null, 0));
        same(true, chest.contains(stones(64), 0));
        same(3, chest.all(stones(3)).size());
    }

    public static void storageSearchesLeaveEquipmentAlone() {
        PlayerInventory inventory = player("Alice").getInventory();
        inventory.clear();
        try {
            inventory.setHelmet(stones(2));
            inventory.setItemInOffHand(stones(2));
            holds(!inventory.isEmpty(), "wearing items");
            holds(!inventory.contains(Material.STONE), "nothing in storage");
            holds(!inventory.contains(stones(2)), "no matching stack in storage");
            holds(!inventory.containsAtLeast(stones(1), 1), "no matching items in storage");
            same(-1, inventory.first(Material.STONE));
            same(-1, inventory.first(stones(2)));
            same(Map.of(), inventory.all(Material.STONE));
            inventory.setItem(35, stones(2));
            same(35, inventory.first(Material.STONE));
            same(1, inventory.all(stones(2)).size());
            holds(!inventory.contains(Material.STONE, 3), "two stones in storage");
            holds(!inventory.contains(stones(2), 2), "one stack in storage");
            inventory.remove(stones(2));
            same(null, inventory.getItem(35));
            inventory.setItem(0, stones(1));
            inventory.remove(Material.STONE);
            same(null, inventory.getItem(0));
            same(stones(2), inventory.getHelmet());
            same(stones(2), inventory.getItemInOffHand());
        } finally {
            inventory.clear();
        }
    }

    public static void emptySlotsAreNotSearchResults() {
        Inventory chest = Bukkit.createInventory(null, 9);
        chest.setItem(3, stones(3));
        same(0, chest.firstEmpty());
        same(-1, chest.first(Material.AIR));
        same(3, chest.first(Material.STONE));
        ItemStack gone = stones(1);
        gone.setAmount(0);
        for (ItemStack empty : List.of(new ItemStack(Material.AIR), gone)) {
            same(-1, chest.first(empty));
            same(false, chest.contains(empty));
            same(true, chest.contains(empty, 0));
            same(false, chest.contains(empty, 1));
            same(Map.of(), chest.all(empty));
        }
        same(false, chest.contains((ItemStack) null, 0));
        same(true, chest.contains(Material.AIR, 0));
        fails(IllegalArgumentException.class, () -> chest.contains((Material) null, 0));
        chest.clear();
        same(-1, chest.first(Material.AIR));
        same(0, chest.firstEmpty());
    }

    public static void playersWearAndHold() {
        PlayerInventory inventory = player("Alice").getInventory();
        inventory.setHelmet(new ItemStack(Material.IRON_HELMET));
        inventory.setItemInOffHand(stones(2));
        inventory.setHeldItemSlot(3);
        inventory.setItemInMainHand(stones(1));
        same(3, inventory.getHeldItemSlot());
        same(1, inventory.getItem(3).getAmount());
        same(Material.IRON_HELMET, inventory.getItem(39).getType());
        same(2, inventory.getItem(40).getAmount());
        same(Material.IRON_HELMET, inventory.getItem(EquipmentSlot.HEAD).getType());
        same(4, inventory.getArmorContents().length);
        same(36, inventory.getStorageContents().length);
        same(43, inventory.getSize());
        same(InventoryType.PLAYER.getDefaultSize(), inventory.getSize());
        holds(inventory.getItem(EquipmentSlot.CHEST).isEmpty(), "never null for equipment");
        same(player("Alice"), inventory.getHolder());
        inventory.clear();
    }

    public static void bodyAndSaddleFollowTheOffHand() {
        Player alice = player("Alice");
        PlayerInventory inventory = alice.getInventory();
        inventory.clear();
        try {
            ItemStack body = new ItemStack(Material.IRON_HORSE_ARMOR);
            ItemStack saddle = new ItemStack(Material.SADDLE);
            inventory.setExtraContents(new ItemStack[] {stones(1), body, saddle});
            same(43, inventory.getContents().length);
            same(3, inventory.getExtraContents().length);
            same(stones(1), inventory.getItem(40));
            same(body, inventory.getItem(EquipmentSlot.BODY));
            same(saddle, inventory.getItem(EquipmentSlot.SADDLE));
            inventory.setItem(EquipmentSlot.BODY, stones(4));
            inventory.getExtraContents()[1].setAmount(2);
            same(stones(2), inventory.getItem(41));
            inventory.clear(42);
            same(null, inventory.getExtraContents()[2]);
            inventory.setItem(EquipmentSlot.SADDLE, saddle);
            same(saddle, inventory.getContents()[42]);
            inventory.setExtraContents(new ItemStack[] {stones(3)});
            same(stones(3), inventory.getItemInOffHand());
            same(null, inventory.getItem(41));
            same(null, inventory.getItem(42));
            fails(IllegalArgumentException.class, () -> inventory.setExtraContents(new ItemStack[4]));
        } finally {
            inventory.clear();
        }
    }

    public static void windowsOpenAndClose() {
        Player alice = player("Alice");
        InventoryHolder owner = new InventoryHolder() {
            private final Inventory menu = Bukkit.createInventory(this, 27, net.kyori.adventure.text.Component.text("Menu"));

            @Override
            public Inventory getInventory() {
                return menu;
            }
        };
        InventoryView view = alice.openInventory(owner.getInventory());
        same("Menu", view.getTitle());
        same(true, alice.getOpenInventory().getTopInventory().getHolder() == owner);
        same(java.util.List.of(alice), owner.getInventory().getViewers());
        same(27 + 43, view.countSlots());
        same(9, view.convertSlot(27));
        same(0, view.convertSlot(54));
        view.setItem(1, stones(3));
        same(3, owner.getInventory().getItem(1).getAmount());
        view.setCursor(stones(9));
        same(9, alice.getItemOnCursor().getAmount());
        alice.closeInventory();
        same(InventoryType.CRAFTING, alice.getOpenInventory().getType());
        same(null, alice.getOpenInventory().getMenuType());
        same(alice.getLocation(), alice.getOpenInventory().getTopInventory().getLocation());
        same(null, Bukkit.createInventory(alice, InventoryType.CHEST).getLocation());
        same(0, owner.getInventory().getViewers().size());
        alice.setItemOnCursor(null);
    }

    public static void playersWearWhatIsInTheirInventory() {
        Player player = player("Alice");
        PlayerInventory inventory = player.getInventory();
        var equipment = player.getEquipment();
        holds(equipment == inventory, "one player inventory");
        inventory.clear();
        try {
            holds(equipment.getHelmet().isEmpty(), "empty helmet");
            holds(inventory.getBoots().isEmpty(), "empty boots");
            same(null, inventory.getItem(39));
            same(null, equipment.getArmorContents()[3]);
            equipment.setHelmet(new ItemStack(Material.IRON_HELMET), true);
            same(Material.IRON_HELMET, inventory.getItem(39).getType());
            inventory.setItemInOffHand(stones(2));
            ItemStack held = equipment.getItemInOffHand();
            inventory.getItem(40).setAmount(3);
            same(stones(3), held);
            equipment.setItem(EquipmentSlot.OFF_HAND, stones(4), false);
            held.setAmount(5);
            same(stones(4), inventory.getItemInOffHand());
            same(1.0f, equipment.getHelmetDropChance());
            same(1.0f, equipment.getDropChance(EquipmentSlot.HAND));
            fails(UnsupportedOperationException.class, () -> equipment.setHelmetDropChance(0.5f));
            fails(UnsupportedOperationException.class, () -> equipment.setDropChance(EquipmentSlot.HAND, 0));
            inventory.setItem(8, stones(2));
            equipment.clear();
            holds(inventory.isEmpty(), "the whole inventory was cleared");
        } finally {
            inventory.clear();
        }
    }

    public static void blocksOpenTheirWindows() {
        Player alice = player("Alice");
        same(null, alice.openWorkbench(null, false));
        InventoryView bench = alice.openWorkbench(null, true);
        same(InventoryType.WORKBENCH, bench.getType());
        same(InventoryType.WORKBENCH.getMenuType(), bench.getMenuType());
        same(10, bench.getTopInventory().getSize());
        world().getBlockAt(0, 90, 0).setType(Material.ANVIL);
        same(InventoryType.ANVIL, alice.openAnvil(world().getBlockAt(0, 90, 0).getLocation(), false).getType());
        alice.closeInventory();
    }

    /** Plugins ask any inventory for its holder to find out whether it is a double chest. */
    public static void doubleChestsHoldBothHalves() {
        needsPack();
        Block block = world().getBlockAt(13, 80, -40);
        block.setBlockData(Material.CHEST.createBlockData("[type=right]"), false);
        Inventory both = ((Chest) block.getState()).getInventory();
        same(54, both.getSize());
        holds(both.getHolder() instanceof DoubleChest whole && whole.getInventory() == both, "a double chest");
        holds(both.getHolder(false) instanceof DoubleChest, "a double chest without a copy");
        Block beside = world().getBlockAt(14, 80, -40);
        beside.setType(Material.CHEST);
        holds(((Chest) beside.getState()).getInventory().getHolder() instanceof Chest, "a single one");
    }

    /** The core forgets the number of an inventory that nobody has used for a while, but not what is in it. */
    public static void inventoriesOfBlocksOutliveTheirNumbers() {
        Block chest = world().getBlockAt(0, 95, 0);
        chest.setType(Material.CHEST);
        HostInventory inventory = Live.inventories().of(chest, true);
        inventory.setItem(3, stones(5));
        int number = inventory.id();
        core.renumberInventories();
        same(5, inventory.getItem(3).getAmount());
        holds(inventory.id() != number, "another number");
        same(true, Live.inventories().of(chest, true) == inventory);
        core.renumberInventories();
        inventory.setItem(4, stones(6));
        same(6, Live.inventories().of(chest, true).getItem(4).getAmount());
        core.renumberInventories();
        chest.setType(Material.AIR);
        same(null, inventory.getItem(3));
        inventory.setItem(3, stones(1));
        holds(inventory.isEmpty(), "gone with its block");
    }

    public static void itemSlotsOfMenus() {
        Player alice = player("Alice");
        PlayerInventory inventory = alice.getInventory();
        inventory.clear();
        try {
            for (InventoryType type : List.of(InventoryType.HOPPER, InventoryType.FURNACE, InventoryType.DISPENSER,
                    InventoryType.BREWING)) {
                InventoryView view = alice.openInventory(Bukkit.createInventory(null, type));
                int top = view.getTopInventory().getSize();
                holds(view.getItem(0).isEmpty(), "an empty menu slot contains air");
                holds(view.getItem(top).isEmpty(), "an empty player slot contains air");
                view.setItem(top + 35, stones(2));
                same(stones(2), inventory.getItem(8));
                view.setItem(top + 35, null);
                fails(IndexOutOfBoundsException.class, () -> view.getItem(top + 36));
                fails(IndexOutOfBoundsException.class, () -> view.setItem(top + 36, stones(4)));
                same(null, inventory.getItem(9));
                alice.closeInventory();
                InventoryView owned = alice.openInventory(Bukkit.createInventory(alice, type));
                same(null, owned.getItem(0));
                same(null, owned.getItem(top + 36));
                fails(IllegalArgumentException.class, () -> owned.getItem(-2));
                alice.closeInventory();
            }
            InventoryView bench = alice.openWorkbench(null, true);
            holds(bench.getItem(10).isEmpty(), "a workbench has menu slots");
            fails(IndexOutOfBoundsException.class, () -> bench.getItem(46));
            alice.closeInventory();
            InventoryView custom = alice.openInventory(Bukkit.createInventory(null, InventoryType.WORKBENCH));
            same(null, custom.getItem(10));
            same(null, custom.getItem(46));
            fails(IllegalArgumentException.class, () -> custom.getItem(-2));
        } finally {
            alice.closeInventory();
            inventory.clear();
        }
    }

    public static void thePlayerWindowEndsAtTheOffHand() {
        Player alice = player("Alice");
        alice.closeInventory();
        InventoryView view = alice.getOpenInventory();
        PlayerInventory inventory = alice.getInventory();
        inventory.clear();
        try {
            same(5 + inventory.getSize(), view.countSlots());
            same(40, view.convertSlot(45));
            holds(view.getItem(9).isEmpty(), "an empty window slot contains air");
            same(null, inventory.getItem(9));
            same(null, view.getItem(InventoryView.OUTSIDE));
            same(null, view.getItem(-2));
            view.setItem(-2, null);
            fails(IllegalArgumentException.class, () -> view.getInventory(-2));
            view.setItem(45, stones(4));
            view.getItem(45).setAmount(3);
            same(stones(3), inventory.getItem(40));
            for (int raw : new int[] {46, 47}) {
                fails(IndexOutOfBoundsException.class, () -> view.getItem(raw));
                fails(IndexOutOfBoundsException.class, () -> view.setItem(raw, null));
            }
            for (int raw = 46; raw < view.countSlots(); raw++) {
                int slot = raw - 5;
                same(inventory, view.getInventory(raw));
                same(slot, view.convertSlot(raw));
                inventory.setItem(slot, stones(2));
                final int hidden = raw;
                fails(IndexOutOfBoundsException.class, () -> view.setItem(hidden, null));
                same(stones(2), inventory.getItem(slot));
            }
            fails(IndexOutOfBoundsException.class, () -> view.getItem(48));
            fails(IndexOutOfBoundsException.class, () -> view.setItem(Integer.MAX_VALUE, stones(3)));
            fails(IllegalArgumentException.class, () -> view.getInventory(48));
            InventoryView chest = alice.openInventory(Bukkit.createInventory(null, 9));
            same(null, chest.getItem(9));
            fails(IllegalArgumentException.class, () -> chest.getItem(chest.countSlots()));
        } finally {
            alice.closeInventory();
            inventory.clear();
        }
    }

    public static void pluginsAddRecipes() {
        NamespacedKey key = new NamespacedKey("rules", "sword");
        ShapedRecipe recipe = new ShapedRecipe(key, new ItemStack(Material.DIAMOND_SWORD));
        recipe.shape(" d ", " d ", " s ");
        recipe.setIngredient('d', Material.DIRT);
        recipe.setIngredient('s', new RecipeChoice.ExactChoice(new ItemStack(Material.STICK)));
        holds(Bukkit.addRecipe(recipe), "added");
        same(recipe, Bukkit.getRecipe(key));
        holds(Bukkit.getRecipesFor(new ItemStack(Material.DIAMOND_SWORD)).contains(recipe), "found");
        fails(IllegalStateException.class, () -> Bukkit.addRecipe(recipe));
        same(Snbt.parse("{type:'minecraft:crafting_shaped',group:'',category:'misc',pattern:['d','d','s'],"
                + "key:{d:['minecraft:dirt'],s:{items:[{id:'minecraft:stick',count:1}]}},"
                + "result:{id:'minecraft:diamond_sword',count:1}}"), core.recipes().get(key.toString()));
        holds(Bukkit.removeRecipe(key) && !Bukkit.removeRecipe(key) && Bukkit.getRecipe(key) == null, "removed");
        holds(Bukkit.addRecipe(new SmithingTransformRecipe(key, new ItemStack(Material.DIAMOND), RecipeChoice.empty(),
                RecipeChoice.itemType(ItemType.STONE, ItemType.DIRT), new RecipeChoice.MaterialChoice(Material.STICK))), "smithing");
        same(Snbt.parse("{type:'minecraft:smithing_transform',base:['minecraft:stone','minecraft:dirt'],"
                + "addition:['minecraft:stick'],result:{id:'minecraft:diamond',count:1}}"), core.recipes().get(key.toString()));
        holds(Bukkit.removeRecipe(key), "removed");
        holds(((LiveServer) Bukkit.getServer()).addRecipe(key, JsonParser.parseString("{type:'minecraft:smithing_transform',"
                + "base:'minecraft:stone',result:{id:'minecraft:diamond'}}").getAsJsonObject()), "smithing without a template");
        same(RecipeChoice.empty(), ((SmithingTransformRecipe) Bukkit.getRecipe(key)).getTemplate());
        holds(Bukkit.removeRecipe(key), "removed");
        ShapelessRecipe strange = new ShapelessRecipe(key, new ItemStack(Material.DIAMOND));
        holds(Bukkit.addRecipe(strange.addIngredient(new Heavy())), "the core asks");
        Compound asks = (Compound) core.recipes().get(key.toString()).list("ingredients").getFirst();
        holds(Choices.fits(asks.integer("test", -1), new ItemStack(Material.DIRT, 11))
                && !Choices.fits(asks.integer("test", -1), new ItemStack(Material.DIRT)), "about this ingredient");
        holds(Bukkit.removeRecipe(key), "removed");
        same(Map.of(), core.recipes());
    }

    public static void stationsKnowWhatGoesIn() {
        NamespacedKey key = new NamespacedKey("rules", "station");
        ItemStack bedrock = new ItemStack(Material.BEDROCK);
        FurnaceInventory blast = (FurnaceInventory) Bukkit.createInventory(null, InventoryType.BLAST_FURNACE);
        FurnaceInventory usual = (FurnaceInventory) Bukkit.createInventory(null, InventoryType.FURNACE);
        holds(!blast.canSmelt(bedrock), "nobody can");
        holds(Bukkit.addRecipe(new BlastingRecipe(key, new ItemStack(Material.SPONGE), Material.BEDROCK, 1, 100)), "added");
        holds(blast.canSmelt(bedrock) && !usual.canSmelt(bedrock), "only a blast furnace does it");
        holds(!blast.canSmelt(null) && !blast.canSmelt(new ItemStack(Material.SPONGE)), "nothing else");
        holds(Bukkit.removeRecipe(key) && !blast.canSmelt(bedrock), "removed");
        for (Material material : List.of(Material.COAL, Material.LAVA_BUCKET, Material.BEDROCK)) {
            same(material.isFuel(), usual.isFuel(new ItemStack(material)));
        }
        holds(!usual.isFuel(null) && !usual.isFuel(new ItemStack(Material.AIR)), "nothing does not burn");

        SmithingInventory table = (SmithingInventory) Bukkit.createInventory(null, InventoryType.SMITHING);
        SmithingTransformRecipe recipe = new SmithingTransformRecipe(key, new ItemStack(Material.DIAMOND), RecipeChoice.empty(),
                RecipeChoice.itemType(ItemType.STONE), new RecipeChoice.MaterialChoice(Material.STICK));
        holds(Bukkit.addRecipe(recipe), "added");
        core.crafts(null);
        same(null, table.getRecipe());
        core.crafts(new Crafted(key.toString(), Stacks.toWire(recipe.getResult())));
        same(recipe, table.getRecipe());
        fails(IllegalArgumentException.class, () -> Bukkit.getCraftingRecipe(new ItemStack[3], world()));
        core.crafts(null);
        holds(Bukkit.removeRecipe(key), "removed");
    }

    /** An ingredient that only the plugin itself can judge. */
    private record Heavy() implements RecipeChoice {
        @Override
        public ItemStack getItemStack() {
            return new ItemStack(Material.ANVIL);
        }

        @Override
        public RecipeChoice clone() {
            return this;
        }

        @Override
        public boolean test(ItemStack item) {
            return item.getAmount() > 10;
        }
    }

    /** The core gets back what a plugin has made and forgotten. */
    public static void forgottenInventoriesAreGivenBack() throws InterruptedException {
        int before = core.inventoryCount();
        for (int i = 0; i < 500; i++) {
            Bukkit.createInventory(null, 9);
        }
        for (int i = 0; i < 50 && core.inventoryCount() > before; i++) {
            System.gc();
            Thread.sleep(20);
            ticks(1);
        }
        holds(core.inventoryCount() <= before, core.inventoryCount() + " instead of " + before);
    }
}
