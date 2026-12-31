package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.get;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import com.destroystokyo.paper.event.inventory.PrepareResultEvent;
import gopher.live.Live;
import gopher.live.inventory.HostInventory;
import gopher.live.inventory.HostView;
import gopher.live.inventory.Inventories;
import gopher.live.inventory.PluginWindow;
import gopher.live.inventory.SlotSource;
import gopher.live.player.HostHuman;
import gopher.live.player.HostPlayer;
import gopher.live.trade.Merchants;
import gopher.value.item.HostStack;
import java.lang.ref.WeakReference;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Queue;
import java.util.Set;
import java.util.UUID;
import java.util.WeakHashMap;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ConcurrentLinkedQueue;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.Registry;
import org.bukkit.entity.HumanEntity;
import org.bukkit.entity.Player;
import org.bukkit.event.inventory.InventoryClickEvent;
import org.bukkit.event.inventory.InventoryCloseEvent;
import org.bukkit.event.inventory.InventoryDragEvent;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.event.inventory.PrepareAnvilEvent;
import org.bukkit.event.inventory.PrepareGrindstoneEvent;
import org.bukkit.event.inventory.PrepareSmithingEvent;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.Merchant;
import org.bukkit.inventory.MenuType;
import org.bukkit.inventory.view.AnvilView;

/**
 * Windows of official menus, often subclasses of plugins, which plugins open without the API. The core does not know them.
 * What clients do in them is carried out by the official code, on items that are those of the core.
 */
public final class Menus {
    private static final int ROW = 9;
    private static final List<MenuType> CHESTS = List.of(MenuType.GENERIC_9X1, MenuType.GENERIC_9X2, MenuType.GENERIC_9X3,
            MenuType.GENERIC_9X4, MenuType.GENERIC_9X5, MenuType.GENERIC_9X6);
    /** The core counts its own windows up to 100. */
    private static final int FIRST = 1000;
    private static final int LAST = 1999;
    private static final int OUTSIDE = -999;
    private static final int OFF_HAND = 40;
    private static final Class<?> MENU = type("world.inventory.AbstractContainerMenu");
    private static final Class<?> SLOT = type("world.inventory.Slot");
    private static final Class<?> CLICK = packet("ContainerClick");
    private static final Class<?> CLOSE = packet("ContainerClose");
    /** What else a client does in a window, and who carries it out. */
    private static final Map<Class<?>, String> OTHERS = Map.of(packet("ContainerButtonClick"), "handleContainerButtonClick",
            packet("RenameItem"), "handleRenameItem", packet("ContainerSlotStateChanged"), "handleContainerSlotStateChanged");
    private static final Set<UUID> OPEN = ConcurrentHashMap.newKeySet();
    /** What clients have done in such windows and the server thread has not carried out yet. */
    private static final Queue<Runnable> DONE = new ConcurrentLinkedQueue<>();
    /** Only for the server thread. */
    private static boolean catchingUp;
    /** The menus that stand in for windows of the core, with those who look at them. Those hold their menus. */
    private static final Map<Object, WeakReference<HostHuman>> STAND_INS = Collections.synchronizedMap(new WeakHashMap<>());

    private Menus() {}

    private static Class<?> packet(String name) {
        return type("network.protocol.game.Serverbound" + name + "Packet");
    }

    /** Subclasses of plugins may have fields of the same names. */
    private static Object ofMenu(Object menu, String field) {
        return Official.read(Official.field(MENU, field), menu);
    }

    private static Object ofSlot(Object slot, String field) {
        return Official.read(Official.field(SLOT, field), slot);
    }

    private static HostPlayer host(Object official) {
        return EntityAccess.get(official, "bukkitEntity") instanceof HostPlayer player && player.official() == official ? player : null;
    }

    // ---- opening and closing ----

    /** Whoever asks for a number is about to open a window, so the present one closes. */
    public static int nextNumber(Object player) {
        HostPlayer host = host(player);
        if (host != null && (host.window() != null || host.getOpenInventory().getTopInventory().getType() != InventoryType.CRAFTING)) {
            host.closeInventory(InventoryCloseEvent.Reason.OPEN_NEW);
        }
        int number = (int) get(player, "containerCounter") + 1;
        number = number < FIRST || number > LAST ? FIRST : number;
        set(player, "containerCounter", number);
        return number;
    }

    public static void count(Object player) {
        nextNumber(player);
    }

    /**
     * Plugins read the number of the open window out of its menu, to send packets of their own about it. So the official
     * player has a menu for windows of the core, too.
     */
    static void follow(Object official, HostHuman player, int window) {
        Object shown = get(official, "containerMenu");
        Object own = get(official, "inventoryMenu");
        boolean ours = shown == own || STAND_INS.containsKey(shown);
        if (player.window() == null && ours && (int) ofMenu(shown, "containerId") != window) {
            set(official, "containerMenu",
                    window == (int) ofMenu(own, "containerId") ? own : standIn(official, player, player.view(HostView.CURRENT)));
        }
    }

    /** The menu behind a window. One that nobody sees yet, or any more, gets a menu of its own. */
    public static Object of(Object view) {
        HostView window = (HostView) view;
        HostHuman player = (HostHuman) window.getPlayer();
        Object official = Handles.entity(player);
        for (String menu : List.of("inventoryMenu", "containerMenu")) {
            Object shown = get(official, menu);
            if ((int) ofMenu(shown, "containerId") == window.id()) {
                return shown;
            }
        }
        return standIn(official, player, window);
    }

    /** Asks plugins once more what a window makes out of what lies in it. */
    public static void prepare(Object menu, int slot) {
        InventoryView view = view(menu);
        ItemStack result = view.getTopInventory().getItem(slot);
        PrepareResultEvent event = switch (view.getType()) {
            case ANVIL -> new PrepareAnvilEvent((AnvilView) view, result);
            case GRINDSTONE -> new PrepareGrindstoneEvent(view, result);
            case SMITHING -> new PrepareSmithingEvent(view, result);
            default -> new PrepareResultEvent(view, result);
        };
        event.callEvent();
        view.getTopInventory().setItem(slot, event.getResult());
    }

    private static Object standIn(Object official, HostHuman player, HostView view) {
        MenuType kind = view.getMenuType();
        if (kind == MenuType.ENCHANTMENT) {
            set(official, "enchantmentSeed", ((Player) player).getEnchantmentSeed());
        }
        Object pack = call(official, "getInventory");
        int rows = CHESTS.indexOf(kind) + 1;
        Object menu = rows == 0 ? call(officialMenuType(kind), "create", view.id(), pack)
                : create(type("world.inventory.ChestMenu"), officialMenuType(kind), view.id(), pack, container(view.getTopInventory()), rows);
        title(menu, Bridges.toOfficial(view.title()));
        Stand.Reply resend = arguments -> {
            resend(player);
            return null;
        };
        Official.write(Official.field(MENU, "synchronizer"), menu,
                Stand.in(type("world.inventory.ContainerSynchronizer"), Map.of("sendInitialData", resend)));
        STAND_INS.put(menu, new WeakReference<>(player));
        return menu;
    }

    private static HostHuman viewerOf(Object menu) {
        WeakReference<HostHuman> viewer = STAND_INS.get(menu);
        return viewer == null ? null : viewer.get();
    }

    private static void resend(HostHuman player) {
        if (Bukkit.isPrimaryThread()) {
            ((Player) player).updateInventory();
        } else {
            Live.nextTick(((Player) player)::updateInventory);
        }
    }

    public static void begin(Object player, Object menu) {
        if (viewerOf(menu) instanceof HostHuman viewer) {
            resend(viewer);
            return;
        }
        call(player, Grafts.REPLACED + "initMenu", menu);
        HostPlayer host = host(player);
        if (host == null) {
            return;
        }
        set(player, "containerMenu", menu);
        OPEN.add(host.getUniqueId());
        host.window(new Window(host, player, menu));
        Internals.hollow().watch(host.getUniqueId());
    }

    private record Window(HostPlayer host, Object player, Object menu) implements PluginWindow {
        @Override
        public InventoryView view() {
            return (InventoryView) call(menu, "getBukkitView");
        }

        @Override
        public ItemStack cursor() {
            return Bridges.mirror(call(menu, "getCarried"));
        }

        @Override
        public void cursor(ItemStack item) {
            call(menu, "setCarried", Bridges.toOfficial(item));
            call(menu, "broadcastChanges");
        }

        @Override
        public void close(InventoryCloseEvent.Reason reason, boolean tellClient) {
            new InventoryCloseEvent(view(), reason).callEvent();
            if (tellClient) {
                send(create(type("network.protocol.game.ClientboundContainerClosePacket"), ofMenu(menu, "containerId")));
            }
            host.window(null);
            OPEN.remove(host.getUniqueId());
            call(menu, "removed", player);
            set(player, "containerMenu", get(player, "inventoryMenu"));
            LiveItems.collectAll();
            host.updateInventory();
        }

        private void send(Object packet) {
            Object connection = get(player, "connection");
            if (connection != null) {
                call(connection, "send", packet);
            }
        }
    }

    /** For a player who leaves, before the core saves what he has. */
    static void leave(HostPlayer player) {
        if (player.window() != null) {
            player.window().close(InventoryCloseEvent.Reason.DISCONNECT, false);
        }
    }

    public static void close(Object player) {
        HostPlayer host = host(player);
        if (host != null) {
            host.closeInventory();
        }
    }

    public static void close(Object player, InventoryCloseEvent.Reason reason) {
        close(player);
    }

    public static void closeFromPacket(Object listener, Object packet) {
        close(get(listener, "player"));
    }

    public static void closeFromPacket(Object listener, Object packet, InventoryCloseEvent.Reason reason) {
        close(get(listener, "player"));
    }

    // ---- clients ----

    /** Whether the packet of a client is about such a window. Then the core must not see it. Runs on the network thread. */
    static boolean takes(UUID player, Object packet) {
        if (player == null || !CLICK.isInstance(packet) && !CLOSE.isInstance(packet) && !OTHERS.containsKey(packet.getClass())) {
            return false;
        }
        boolean named = Official.hasField(packet.getClass(), "containerId");
        if (named ? (int) get(packet, "containerId") < FIRST : !OPEN.contains(player)) {
            return false;
        }
        DONE.add(() -> Hollow.attempt(() -> {
            HostPlayer host = Live.players().byUuid(player);
            if (host != null && host.window() instanceof Window window
                    && (!named || get(packet, "containerId").equals(ofMenu(window.menu, "containerId")))) {
                handle(window, packet);
                LiveItems.collectAll();
            }
        }));
        Live.nextTick(Menus::catchUp);
        return true;
    }

    /** Carries out what has come so far. A click may cause a command, which must not run the next click in the middle of this one. */
    static void catchUp() {
        if (catchingUp) {
            return;
        }
        catchingUp = true;
        try {
            for (Runnable next = DONE.poll(); next != null; next = DONE.poll()) {
                next.run();
            }
        } finally {
            catchingUp = false;
        }
    }

    private static void handle(Window window, Object packet) {
        if (CLOSE.isInstance(packet)) {
            window.close(InventoryCloseEvent.Reason.PLAYER, false);
            return;
        }
        Object listener = get(window.player, "connection");
        if (!CLICK.isInstance(packet)) {
            call(listener, OTHERS.get(packet.getClass()), packet);
            return;
        }
        int slot = (short) get(packet, "slotNum");
        int button = (byte) get(packet, "buttonNum");
        String input = get(packet, Official.hasField(packet.getClass(), "containerInput") ? "containerInput" : "clickType").toString();
        boolean known = slot == OUTSIDE || (boolean) call(window.menu, "isValidSlotIndex", slot);
        if (known && allows(window, slot, button, input) && host(window.player).window() == window) {
            call(listener, "handleContainerClick", packet);
        } else if (host(window.player).window() == window) {
            call(window.menu, "resetQuickCraft");
            call(window.menu, "sendAllDataToRemote");
        }
    }

    /** Asks the plugins like for windows of the core. A drag is over when the client lets go of the button. */
    private static boolean allows(Window window, int slot, int button, String input) {
        InventoryView view = window.view();
        if (input.equals("QUICK_CRAFT")) {
            return (button & 3) != 2 || dragAllowed(window, view, button >> 2 & 3);
        }
        Object clicked = slot < 0 ? null : call(window.menu, "getSlot", slot);
        Clicked click = Clicked.of(input, button, clicked, call(window.menu, "getCarried"), window.player);
        int hotbar = input.equals("SWAP") && button != OFF_HAND ? button : -1;
        InventoryClickEvent event = new InventoryClickEvent(
                view, view.getSlotType(slot), slot, click.type(), click.action(), hotbar);
        return event.callEvent();
    }

    private static boolean dragAllowed(Window window, InventoryView view, int kind) {
        ItemStack carried = Bridges.fromOfficial(call(window.menu, "getCarried"));
        Set<?> slots = (Set<?>) ofMenu(window.menu, "quickcraftSlots");
        if (carried.isEmpty() || slots.isEmpty()) {
            return true;
        }
        int each = kind == 0 ? carried.getAmount() / slots.size() : 1;
        Map<Integer, ItemStack> placed = new HashMap<>();
        for (Object slot : slots) {
            ItemStack item = carried.clone();
            item.setAmount(Math.min(item.getMaxStackSize(), (int) call(call(slot, "getItem"), "getCount") + each));
            placed.put((int) ofSlot(slot, "index"), item);
        }
        ItemStack left = carried.clone();
        left.setAmount(Math.max(0, carried.getAmount() - each * slots.size()));
        return new InventoryDragEvent(view, left, carried, kind == 1, placed).callEvent();
    }

    // ---- the side of the API ----

    /** Menus that do not bring a view of their own get one of ours. */
    public static InventoryView view(Object menu) {
        if (viewerOf(menu) instanceof HostHuman viewer) {
            return viewer.getOpenInventory();
        }
        List<Object> above = new ArrayList<>();
        Object pack = null;
        for (Object slot : (List<?>) ofMenu(menu, "slots")) {
            Object container = ofSlot(slot, "container");
            if (type("world.entity.player.Inventory").isInstance(container)) {
                pack = container;
            } else {
                above.add(slot);
            }
        }
        if (pack == null) {
            throw new IllegalStateException("this menu shows the items of nobody");
        }
        HostPlayer player = host(get(pack, "player"));
        MenuType kind = menuType(ofMenu(menu, "menuType"));
        Inventory top = Inventories.around(new Slots(above, typeOf(kind), player));
        Object title = ofMenu(menu, "title");
        return HostView.around(player, (int) ofMenu(menu, "containerId"), top, kind,
                title == null ? Component.empty() : Bridges.fromOfficialText(title));
    }

    public static MenuType menuType(Object official) {
        Object key = call(constant(type("core.registries.BuiltInRegistries"), "MENU"), "getKey", official);
        return Registry.MENU.get(Bridges.fromOfficialNamespacedKey(key));
    }

    public static Object officialMenuType(MenuType kind) {
        return call(constant(type("core.registries.BuiltInRegistries"), "MENU"), "getValue", Bridges.toOfficial(kind.getKey()));
    }

    /** Chests are as big as they are, whatever their kind says. */
    public static Object typeFor(Inventory inventory) {
        InventoryType kind = inventory.getType();
        MenuType menu = switch (kind) {
            case CHEST, ENDER_CHEST, BARREL, PLAYER, CREATIVE -> CHESTS.get(Math.clamp((inventory.getSize() - 1) / ROW, 0, CHESTS.size() - 1));
            default -> kind.getMenuType();
        };
        return menu == null ? null : officialMenuType(menu);
    }

    private static InventoryType typeOf(MenuType menu) {
        for (InventoryType kind : InventoryType.values()) {
            if (kind.getMenuType() == menu) {
                return kind;
            }
        }
        return InventoryType.CHEST;
    }

    /** The slots above those of the player. */
    private record Slots(List<Object> slots, InventoryType type, HumanEntity viewer) implements SlotSource {
        @Override
        public Object container() {
            return ofSlot(slots.getFirst(), "container");
        }

        @Override
        public int size() {
            return slots.size();
        }

        @Override
        public int largestStack() {
            return (int) call(container(), "getMaxStackSize");
        }

        @Override
        public HostStack read(int slot) {
            return Bridges.fromOfficial(call(slots.get(slot), "getItem"));
        }

        @Override
        public void write(int slot, ItemStack item) {
            call(slots.get(slot), "set", Bridges.toOfficial(item));
        }

        @Override
        public List<HumanEntity> viewers() {
            return new ArrayList<>(List.of(viewer));
        }

        @Override
        public InventoryHolder holder() {
            return null;
        }
    }

    /** Fills an inventory of the API that a plugin has made around a container. */
    public static void around(Object inventory, Object container) {
        ((HostInventory) inventory).describe(new Whole(container));
    }

    private record Whole(Object container) implements SlotSource {
        @Override
        public int size() {
            return (int) call(container, "getContainerSize");
        }

        @Override
        public int largestStack() {
            return (int) call(container, "getMaxStackSize");
        }

        @Override
        public HostStack read(int slot) {
            return Bridges.fromOfficial(call(container, "getItem", slot));
        }

        @Override
        public void write(int slot, ItemStack item) {
            call(container, "setItem", slot, Bridges.toOfficial(item));
            call(container, "setChanged");
        }

        /** Those who look at it right now. */
        @Override
        public List<HumanEntity> viewers() {
            List<HumanEntity> viewers = new ArrayList<>();
            for (UUID id : OPEN) {
                HostPlayer player = Live.players().byUuid(id);
                if (player != null && player.window() instanceof Window window && ((List<?>) ofMenu(window.menu, "slots")).stream()
                        .anyMatch(slot -> ofSlot(slot, "container") == container)) {
                    viewers.add(player);
                }
            }
            return viewers;
        }

        @Override
        public InventoryHolder holder() {
            return null;
        }

        @Override
        public InventoryType type() {
            return InventoryType.CHEST;
        }
    }

    /** What is behind an inventory of the API. The one of the core gets a container that follows it. */
    public static Object container(Object inventory) {
        HostInventory host = (HostInventory) inventory;
        if (host.source() != null) {
            return host.source().container();
        }
        if (host.getHolder() instanceof HostPlayer player && host.getType() == InventoryType.CRAFTING) {
            return call(get(Handles.player(player), "inventoryMenu"), "getCraftSlots");
        }
        Object container = create(type("world.SimpleContainer"), host.getSize());
        set(container, "items", LiveItems.of(() -> host, host.getSize()));
        return container;
    }

    /** The core knows what the grid beside the inventory makes. */
    public static void craft(Object menu, Object grid) {}

    public static Object merchant(Object inventory) {
        Object container = Official.allocate(type("world.inventory.MerchantContainer"));
        set(container, "itemStacks", get(container(inventory), "items"));
        return container;
    }

    /** Plugins send the offers of a merchant to its customer themselves after they have changed them. */
    public static Object trader(Object merchant) {
        int id = Merchants.idOf((Merchant) merchant);
        Stand.Reply offers = arguments -> Bridges.parse(constant(type("world.item.trading.MerchantOffers"), "CODEC"),
                Bridges.toTag(Merchants.saved(id)));
        return Stand.in(type("world.item.trading.Merchant"), Map.of("getOffers", offers));
    }

    public static void retitle(InventoryView view, String title) {
        if (view.getPlayer() instanceof HostPlayer player && player.window() instanceof Window window) {
            window.send(create(type("network.protocol.game.ClientboundOpenScreenPacket"), ofMenu(window.menu, "containerId"),
                    call(window.menu, "getType"), ChatTexts.orNull(title)));
            call(window.menu, "sendAllDataToRemote");
        }
    }

    public static Object title(Object menu) {
        return ofMenu(menu, "title");
    }

    public static void title(Object menu, Object title) {
        Official.write(Official.field(MENU, "title"), menu, title);
    }

    public static void transfer(Object menu, Object other, Object player) {}
}
