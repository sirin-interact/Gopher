package gopher.nms;

import static gopher.nms.Official.call;

import org.bukkit.event.inventory.ClickType;
import org.bukkit.event.inventory.InventoryAction;

/** What the API calls a click in a window of an official menu, and what it will do. */
record Clicked(ClickType type, InventoryAction action) {
    private static final int LEFT = 0;
    private static final int OFF_HAND = 40;

    /** The slot is null for a click outside of the window. */
    static Clicked of(String input, int button, Object slot, Object cursor, Object player) {
        boolean left = button == LEFT;
        boolean empty = slot == null || !(boolean) call(slot, "hasItem");
        return switch (input) {
            case "PICKUP" -> new Clicked(left ? ClickType.LEFT : ClickType.RIGHT, picked(left, slot, cursor, player));
            case "QUICK_MOVE" -> new Clicked(left ? ClickType.SHIFT_LEFT : ClickType.SHIFT_RIGHT,
                    empty ? InventoryAction.NOTHING : InventoryAction.MOVE_TO_OTHER_INVENTORY);
            case "SWAP" -> new Clicked(button == OFF_HAND ? ClickType.SWAP_OFFHAND : ClickType.NUMBER_KEY, InventoryAction.HOTBAR_SWAP);
            case "CLONE" -> new Clicked(ClickType.MIDDLE, empty ? InventoryAction.NOTHING : InventoryAction.CLONE_STACK);
            case "THROW" -> new Clicked(left ? ClickType.DROP : ClickType.CONTROL_DROP, empty ? InventoryAction.NOTHING
                    : left ? InventoryAction.DROP_ONE_SLOT : InventoryAction.DROP_ALL_SLOT);
            case "PICKUP_ALL" -> new Clicked(ClickType.DOUBLE_CLICK, isEmpty(cursor)
                    ? InventoryAction.NOTHING : InventoryAction.COLLECT_TO_CURSOR);
            default -> new Clicked(ClickType.UNKNOWN, InventoryAction.UNKNOWN);
        };
    }

    private static boolean isEmpty(Object stack) {
        return (boolean) call(stack, "isEmpty");
    }

    private static int count(Object stack) {
        return (int) call(stack, "getCount");
    }

    private static InventoryAction picked(boolean left, Object slot, Object cursor, Object player) {
        if (slot == null) {
            return isEmpty(cursor) ? InventoryAction.NOTHING : left ? InventoryAction.DROP_ALL_CURSOR : InventoryAction.DROP_ONE_CURSOR;
        }
        Object inside = call(slot, "getItem");
        if (isEmpty(cursor)) {
            return isEmpty(inside) || !(boolean) call(slot, "mayPickup", player) ? InventoryAction.NOTHING
                    : left ? InventoryAction.PICKUP_ALL : InventoryAction.PICKUP_HALF;
        }
        if (!(boolean) call(slot, "mayPlace", cursor)) {
            return InventoryAction.NOTHING;
        }
        boolean same = isEmpty(inside)
                || (boolean) Official.callStatic(Official.type("world.item.ItemStack"), "isSameItemSameComponents", inside, cursor);
        if (!same) {
            return InventoryAction.SWAP_WITH_CURSOR;
        }
        int room = (int) call(slot, "getMaxStackSize", cursor) - count(inside);
        int moved = Math.min(left ? count(cursor) : 1, room);
        return moved <= 0 ? InventoryAction.NOTHING : moved == count(cursor) ? InventoryAction.PLACE_ALL
                : moved == 1 ? InventoryAction.PLACE_ONE : InventoryAction.PLACE_SOME;
    }
}
