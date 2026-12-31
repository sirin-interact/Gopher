package gopher.live.inventory;

import gopher.boot.HostContext;
import gopher.gen.ViewInfo;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import gopher.value.text.Texts;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.stream.Stream;
import net.kyori.adventure.text.Component;
import org.bukkit.GameMode;
import org.bukkit.entity.HumanEntity;
import org.bukkit.event.inventory.InventoryCloseEvent;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.event.inventory.InventoryType.SlotType;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.MenuType;

/** A window of a player: something at the top and the inventory of the player below. */
public abstract class HostView implements InventoryView {
    /** The number that asks for the window that is open now. */
    public static final int CURRENT = -1;
    /** The window that is always there. */
    private static final int OWN = 0;
    private static final int PLANNED = -2;
    private static final int REFUSED = -1;
    private static final List<String> VIEWS = Stream.concat(Stream.of("InventoryView"), Stream.of("Anvil", "Beacon", "BrewingStand",
            "Crafter", "Enchantment", "Furnace", "Jukebox", "Lectern", "Loom", "Merchant", "Stonecutter")
            .map(kind -> "view." + kind + "View"))
            .map(name -> "org.bukkit.inventory." + name).toList();
    private static final int HOTBAR = 9;
    private static final int UPPER_ROWS = 27;
    private static final int CRAFTER_RESULT = 9 + HostPlayerInventory.STORAGE;
    private static final int OWN_ARMOR = 5;
    private static final int OWN_HOTBAR = 36;
    private static final int OWN_OFF_HAND = 45;
    /** In a regular view the quickbar is counted back from countSlots(), independently of convertSlot(). */
    private static final int QUICKBAR_TAIL = 14;
    private static final Map<String, Class<?>> CLASSES = new ConcurrentHashMap<>();

    private HumanEntity player;
    private ViewInfo info;
    private Inventory top;
    private HostInventory menuTop;
    private Component title;
    /** How a plugin has made it. */
    private MenuBuilder<?> plan;
    private boolean shown;

    static void install(Synthesizer synthesizer) {
        String any = className(VIEWS.getFirst());
        synthesizer.register(ClassSpec.named(any).extending(HostView.class.getName()).implementing(VIEWS.getFirst()).open());
        for (String view : VIEWS.subList(1, VIEWS.size())) {
            if (synthesizer.exists(view)) {
                synthesizer.register(ClassSpec.named(className(view)).extending(any).implementing(view)
                        .traits(ViewTraits.of(view.substring(view.lastIndexOf('.') + 1))));
            }
        }
    }

    private static String className(String view) {
        int name = view.lastIndexOf('.') + 1;
        return "org.bukkit.craftbukkit.inventory." + (view.contains(".view.") ? "view.Craft" : "Craft") + view.substring(name);
    }

    static void prepare() {
        implementation(InventoryView.class);
    }

    private static Class<?> implementation(Class<?> api) {
        return CLASSES.computeIfAbsent(api.getName(), name -> {
            Synthesizer synthesizer = HostContext.current().synthesizer();
            return synthesizer.load(className(name));
        });
    }

    private static HostView create(HumanEntity player, ViewInfo info, Inventory top, MenuType menu) {
        Class<?> type = implementation(menu == null ? InventoryView.class : menu.getInventoryViewClass());
        HostView view = HostContext.current().synthesizer().instantiate(type, AnvilTraits.costsOf(top));
        view.player = player;
        view.info = info;
        view.top = top;
        view.title = info.view() == OWN ? Component.translatable("container.crafting") : Texts.fromBytes(info.title());
        return view;
    }

    /** The upper inventory of the window that a player has open. */
    public static HostInventory topOf(HumanEntity player, ViewInfo info) {
        HostInventory top = Live.inventories().byId(info.top());
        if (info.view() == OWN && top != null) {
            top.belongsTo(player);
        } else if (top != null) {
            top.openedBy(player);
        }
        return top;
    }

    /** The window that the player has open. It is his own inventory when there is no other. */
    public static HostView open(HumanEntity player, ViewInfo info, HostInventory top) {
        return create(player, info, top, Registries.MENUS.get(info.menu()));
    }

    /** A window that the core does not have. */
    public static HostView around(HumanEntity player, int number, Inventory top, MenuType menu, Component title) {
        return create(player, new ViewInfo(number, CURRENT, Registries.MENUS.of(menu), Texts.toBytes(title)), top, menu);
    }

    /** A window that the player does not see yet. */
    static HostView planned(HumanEntity player, Inventory top, MenuType menu, Component title, MenuBuilder<?> plan) {
        HostView view = around(player, PLANNED, top, menu, title);
        view.plan = plan;
        return view;
    }

    public boolean isPlanned() {
        return plan != null && !shown;
    }

    /** Whether it is this one that has been opened. Then it has the number of that window from now on. */
    public boolean becomes(HostView open) {
        if (open.top != top) {
            return false;
        }
        info = open.info;
        title = open.title;
        shown = true;
        return true;
    }

    /** Opens a window of a plugin. Answers whether nobody refused. */
    public boolean show() {
        byte[] text = Texts.toBytes(title, player);
        int number = plan.isTable() ? Live.core().viewShow(player.getEntityId(), ((HostInventory) top).id(), text)
                : Live.core().viewOpen(player.getEntityId(), ((HostInventory) top).id(), text);
        if (number != REFUSED && plan.hasConditions()) {
            Live.nextTick(this::check);
        }
        return number != REFUSED;
    }

    private void check() {
        if (!shown || !player.isValid() || player.getOpenInventory() != this) {
            return;
        }
        if (plan.allows(player)) {
            Live.nextTick(this::check);
        } else {
            player.closeInventory(InventoryCloseEvent.Reason.CANT_USE);
        }
    }

    /** A plugin can open it again. A table begins empty then. */
    public void over() {
        if (plan != null) {
            shown = false;
            menuTop = null;
            info = new ViewInfo(PLANNED, CURRENT, info.menu(), info.title());
            if (plan.isTable()) {
                top = null;
            }
        }
    }

    /** For a player who has left. */
    public static HostView closed(HumanEntity player) {
        ViewInfo nothing = new ViewInfo(0, CURRENT, CURRENT, Texts.toBytes(Component.empty()));
        return create(player, nothing, LocalInventory.of(InventoryType.CRAFTING, OWN_ARMOR, null, List.of(),
                saved -> { }), null);
    }

    public int id() {
        return info.view();
    }

    @Override
    public Inventory getTopInventory() {
        if (top == null) {
            top = plan.top(player);
        }
        if (info.top() != CURRENT && info.view() > OWN && top instanceof HostInventory host && host.hasMenuSlots()) {
            if (menuTop == null) {
                menuTop = host.menuTop();
            }
            return menuTop;
        }
        return top;
    }

    @Override
    public Inventory getBottomInventory() {
        return player.getInventory();
    }

    @Override
    public HumanEntity getPlayer() {
        return player;
    }

    private boolean isOwn() {
        return getTopInventory().getType() == InventoryType.CRAFTING;
    }

    @Override
    public InventoryType getType() {
        return isOwn() && player.getGameMode() == GameMode.CREATIVE ? InventoryType.CREATIVE : getTopInventory().getType();
    }

    @Override
    public MenuType getMenuType() {
        if (info.view() == OWN) {
            return null;
        }
        MenuType menu = Registries.MENUS.get(info.menu());
        if (menu == null) {
            throw new UnsupportedOperationException("the inventory of a player has no menu type");
        }
        return menu;
    }

    @Override
    public Component title() {
        return title;
    }

    @Override
    public String getTitle() {
        return Texts.toLegacy(title);
    }

    /** Only the window that is open can get another title. */
    @Override
    public void setTitle(String title) {
        if (isOwn() || player.getOpenInventory() != this) {
            throw new IllegalArgumentException("this window has no title that could change");
        }
        this.title = Texts.fromPlainLegacy(title);
        Live.core().viewSetTitle(player.getEntityId(), Texts.toBytes(this.title));
    }

    @Override
    @SuppressWarnings("deprecation")
    public boolean setProperty(Property property, int value) {
        if (isOwn() || property.getType() != getType()) {
            return false;
        }
        Live.core().viewSetNumber(player.getEntityId(), (short) property.getId(), (short) value);
        return true;
    }

    @Override
    public String getOriginalTitle() {
        return getTitle();
    }

    @Override
    public int countSlots() {
        return getTopInventory().getSize() + getBottomInventory().getSize();
    }

    @Override
    public Inventory getInventory(int raw) {
        if (raw == OUTSIDE || raw == CURRENT) {
            return null;
        }
        if (raw < 0) {
            throw new IllegalArgumentException("no slot has the number " + raw);
        }
        if (raw >= countSlots()) {
            throw new IllegalArgumentException("the window has only " + countSlots() + " slots, not " + raw);
        }
        return side(raw);
    }

    private Inventory side(int raw) {
        Inventory upper = getTopInventory();
        if (upper instanceof HostInventory host && host.hasCrafterResult()) {
            return raw < host.storageSize() || raw == CRAFTER_RESULT ? upper : getBottomInventory();
        }
        return raw < upper.getSize() ? upper : getBottomInventory();
    }

    @Override
    public int convertSlot(int raw) {
        Inventory upper = getTopInventory();
        int slots = upper instanceof HostInventory host && host.hasCrafterResult() ? host.storageSize() : upper.getSize();
        if (raw < slots) {
            return raw;
        }
        if (isOwn()) {
            if (raw < HOTBAR) {
                return HostPlayerInventory.STORAGE + HOTBAR - 1 - raw;
            }
            if (raw >= OWN_OFF_HAND) {
                return HostPlayerInventory.OFF_HAND + raw - OWN_OFF_HAND;
            }
            return raw < OWN_HOTBAR ? raw : raw - OWN_HOTBAR;
        }
        int below = raw - slots;
        return below >= UPPER_ROWS ? below - UPPER_ROWS : below + HOTBAR;
    }

    /** A menu exposes actual item slots. A plugin window delegates to its two inventories. */
    private int menuSlots() {
        Inventory upper = getTopInventory();
        if (upper.getType() == InventoryType.CRAFTING) {
            return OWN_OFF_HAND + 1;
        }
        return upper instanceof HostInventory host && host.hasMenuSlots()
                ? upper.getSize() + HostPlayerInventory.STORAGE : 0;
    }

    private Inventory itemsAt(int raw, int slots) {
        if (slots == 0) {
            return getInventory(raw);
        }
        if (raw < 0) {
            return null;
        }
        if (raw >= slots) {
            throw new IndexOutOfBoundsException(raw);
        }
        return side(raw);
    }

    @Override
    public ItemStack getItem(int raw) {
        int slots = menuSlots();
        Inventory inventory = itemsAt(raw, slots);
        if (inventory == null) {
            return null;
        }
        ItemStack item = inventory.getItem(convertSlot(raw));
        return item == null && slots != 0 ? ItemStack.empty() : item;
    }

    @Override
    public void setItem(int raw, ItemStack item) {
        Inventory inventory = itemsAt(raw, menuSlots());
        if (inventory != null) {
            inventory.setItem(convertSlot(raw), item);
        } else if (item != null && !item.isEmpty()) {
            player.getWorld().dropItemNaturally(player.getLocation(), item);
        }
    }

    @Override
    public SlotType getSlotType(int raw) {
        if (raw >= 0 && getType() == InventoryType.CRAFTER) {
            if (raw == CRAFTER_RESULT) {
                return SlotType.RESULT;
            }
            return raw < CRAFTER_RESULT - HOTBAR ? SlotType.CONTAINER : SlotType.QUICKBAR;
        }
        if (raw < 0) {
            return SlotType.OUTSIDE;
        }
        InventoryType type = getType();
        if (raw >= getTopInventory().getSize()) {
            if (type == InventoryType.CRAFTING) {
                return raw < HOTBAR ? SlotType.ARMOR : raw < OWN_HOTBAR ? SlotType.CONTAINER : SlotType.QUICKBAR;
            }
            return raw >= countSlots() - QUICKBAR_TAIL ? SlotType.QUICKBAR : SlotType.CONTAINER;
        }
        return switch (type) {
            case FURNACE, BLAST_FURNACE, SMOKER ->
                    raw == 2 ? SlotType.RESULT : raw == 1 ? SlotType.FUEL : SlotType.CRAFTING;
            case BREWING -> raw == 3 ? SlotType.FUEL : SlotType.CRAFTING;
            case WORKBENCH, CRAFTING -> raw == 0 ? SlotType.RESULT : SlotType.CRAFTING;
            case ANVIL, SMITHING, GRINDSTONE, CARTOGRAPHY, STONECUTTER, MERCHANT, LOOM ->
                    raw == getTopInventory().getSize() - 1 ? SlotType.RESULT : SlotType.CRAFTING;
            case ENCHANTING, BEACON -> SlotType.CRAFTING;
            default -> SlotType.CONTAINER;
        };
    }

    @Override
    public ItemStack getCursor() {
        return player.getItemOnCursor();
    }

    @Override
    public void setCursor(ItemStack item) {
        player.setItemOnCursor(item);
    }

    @Override
    public void open() {
        player.openInventory(this);
    }

    @Override
    public void close() {
        player.closeInventory();
    }

    @Override
    public boolean equals(Object other) {
        return this == other || id() != PLANNED && other instanceof HostView view && view.id() == id() && view.player.equals(player);
    }

    @Override
    public int hashCode() {
        return player.hashCode() * 31 + id();
    }

    @Override
    public String toString() {
        return "CraftInventoryView{player=" + player.getName() + ", top=" + top + "}";
    }
}
