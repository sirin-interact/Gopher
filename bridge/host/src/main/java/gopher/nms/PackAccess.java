package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.get;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import gopher.live.inventory.HostView;
import gopher.live.inventory.LocalInventory;
import gopher.live.player.HostPlayer;
import java.util.AbstractList;
import java.util.List;
import org.bukkit.Bukkit;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.Inventory;

/** What the official player of somebody in the game carries is what he has in the core. */
public final class PackAccess {
    private static final int STORAGE = 36;
    private static final int CHEST = 27;
    private static final int GRID = 4;
    private static final int FEET = 36;
    private static final int WORN = 5;
    /** The slots behind the storage have the same order on both sides. */
    private static final List<EquipmentSlot> SLOTS = List.of(EquipmentSlot.FEET, EquipmentSlot.LEGS, EquipmentSlot.CHEST,
            EquipmentSlot.HEAD, EquipmentSlot.OFF_HAND);
    private static final List<String> ARMOR = List.of("FEET", "LEGS", "CHEST", "HEAD");

    private PackAccess() {}

    static void connect(Object official, HostPlayer player) {
        Object pack = get(official, "inventory");
        set(pack, "items", LiveItems.of(() -> player.isGone() ? null : player.getInventory(), STORAGE));
        set(get(pack, "equipment"), "lentWorn", LiveItems.of(() -> player.isGone() ? null : player.getInventory(), FEET, WORN));
        set(get(official, "enderChestInventory"), "items", LiveItems.of(() -> player.isGone() ? null : player.getEnderChest(), CHEST));
        set(call(get(official, "inventoryMenu"), "getCraftSlots"), "items", LiveItems.of(() -> grid(player), 1, GRID));
    }

    /** The core only shows it while no other window is open. */
    private static Inventory grid(HostPlayer player) {
        Inventory top = player.isGone() ? null : player.view(HostView.CURRENT).getTopInventory();
        return top != null && top.getType() == InventoryType.CRAFTING ? top
                : LocalInventory.of(InventoryType.CRAFTING, 1 + GRID, null, List.of(), saved -> { });
    }

    static HostPlayer owner(Object pack) {
        return EntityAccess.get(get(pack, "player"), "bukkitEntity") instanceof HostPlayer player && player.official() != null
                && !player.isStandIn() ? player : null;
    }

    /** Whether the slot is one that players have on the side of the API. */
    static boolean isWorn(EquipmentSlot slot) {
        return switch (slot) {
            case HAND, OFF_HAND, FEET, LEGS, CHEST, HEAD -> true;
            default -> false;
        };
    }

    public static Object worn(Object equipment, Object slot) {
        HostPlayer owner = owner(equipment);
        EquipmentSlot api = Bridges.fromOfficialSlot(slot);
        if (owner == null || !isWorn(api)) {
            return call(equipment, Grafts.REPLACED + "get", slot);
        }
        Object pack = get(get(equipment, "player"), "inventory");
        return item(pack, api == EquipmentSlot.HAND ? owner.getInventory().getHeldItemSlot() : FEET + SLOTS.indexOf(api));
    }

    /** The stack in a slot of somebody in the game. It is the same one until something else changes the slot. */
    @SuppressWarnings("unchecked")
    static Object item(Object pack, int slot) {
        if (!Bukkit.isPrimaryThread()) {
            return Bridges.handleOf(owner(pack).getInventory().getItem(slot));
        }
        return slot < STORAGE ? ((List<Object>) get(pack, "items")).get(slot)
                : ((List<Object>) get(get(pack, "equipment"), "lentWorn")).get(slot - FEET);
    }

    @SuppressWarnings("unchecked")
    static void setItem(Object pack, int slot, Object stack) {
        if (!Bukkit.isPrimaryThread()) {
            owner(pack).getInventory().setItem(slot, Bridges.fromOfficial(stack));
        } else if (slot < STORAGE) {
            ((List<Object>) get(pack, "items")).set(slot, stack);
        } else {
            ((List<Object>) get(get(pack, "equipment"), "lentWorn")).set(slot - FEET, stack);
        }
    }

    public static Object wear(Object equipment, Object slot, Object stack) {
        HostPlayer owner = owner(equipment);
        EquipmentSlot api = Bridges.fromOfficialSlot(slot);
        if (owner == null || !isWorn(api)) {
            return call(equipment, Grafts.REPLACED + "set", slot, stack);
        }
        Object former = worn(equipment, slot);
        Object pack = get(get(equipment, "player"), "inventory");
        setItem(pack, api == EquipmentSlot.HAND ? owner.getInventory().getHeldItemSlot() : FEET + SLOTS.indexOf(api), stack);
        return former;
    }

    public static int selected(Object pack) {
        HostPlayer owner = owner(pack);
        return owner == null ? (int) get(pack, "selected") : owner.getInventory().getHeldItemSlot();
    }

    public static void select(Object pack, int slot) {
        HostPlayer owner = owner(pack);
        if (owner == null) {
            call(pack, Grafts.REPLACED + "setSelectedSlot", slot);
        } else {
            owner.getInventory().setHeldItemSlot(slot);
        }
    }

    /** A list that reads and writes the slots of any container. */
    public static List<Object> contents(Object container) {
        return new AbstractList<>() {
            @Override
            public int size() {
                return (int) call(container, "getContainerSize");
            }

            @Override
            public Object get(int slot) {
                return call(container, "getItem", slot);
            }

            @Override
            public Object set(int slot, Object stack) {
                Object former = get(slot);
                call(container, "setItem", slot, stack);
                return former;
            }
        };
    }

    public static List<Object> armor(Object pack) {
        return new AbstractList<>() {
            @Override
            public int size() {
                return ARMOR.size();
            }

            private Object slot(int index) {
                return constant(type("world.entity.EquipmentSlot"), ARMOR.get(index));
            }

            @Override
            public Object get(int index) {
                return call(Official.get(pack, "equipment"), "get", slot(index));
            }

            @Override
            public Object set(int index, Object stack) {
                return call(Official.get(pack, "equipment"), "set", slot(index), stack);
            }
        };
    }
}
