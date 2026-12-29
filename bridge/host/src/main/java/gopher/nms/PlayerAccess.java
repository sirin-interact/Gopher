package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import gopher.live.player.HostPlayer;
import org.bukkit.Location;
import org.bukkit.block.Block;
import org.bukkit.inventory.ItemStack;

/** What plugins do to a hollow player happens to the one in the core. */
public final class PlayerAccess {
    private PlayerAccess() {}

    /** Those whom a plugin has made for somebody who is away have their own items. */
    private static HostPlayer of(Object official) {
        return EntityAccess.get(official, "bukkitEntity") instanceof HostPlayer player && player.official() == null ? player : null;
    }

    /** Plugins read much of it out of fields, so these follow the core once per tick while somebody asks. */
    static void refresh(Object official, HostPlayer player) {
        Location at = player.getLocation();
        call(official, "absSnapTo", at.getX(), at.getY(), at.getZ(), at.getYaw(), at.getPitch());
        call(official, "setShiftKeyDown", player.isSneaking());
        call(official, "setSprinting", player.isSprinting());
        call(official, "setPose", constant(type("world.entity.Pose"), player.isSneaking() ? "CROUCHING" : "STANDING"));
        call(official, "setOnGround", player.isOnGround());
        set(Official.get(official, "gameMode"), "gameModeForPlayer",
                constant(type("world.level.GameType"), player.getGameMode().name()));
        set(official, "level", Internals.hollow().levels().of(player.getWorld()));
    }

    /** Players and creatures that only a plugin knows keep their own items. */
    public static Object item(Object official, Object slot) {
        HostPlayer player = of(official);
        if (player == null || !PackAccess.isWorn(Bridges.fromOfficialSlot(slot))) {
            return call(official, Grafts.REPLACED + "getItemBySlot", slot);
        }
        return Bridges.handleOf(player.getInventory().getItem(Bridges.fromOfficialSlot(slot)));
    }

    public static void setItem(Object official, Object slot, Object stack) {
        HostPlayer player = of(official);
        if (player == null || !PackAccess.isWorn(Bridges.fromOfficialSlot(slot))) {
            call(official, Grafts.REPLACED + "setItemSlot", slot, stack);
            return;
        }
        ItemStack item = Bridges.fromOfficial(stack);
        player.getInventory().setItem(Bridges.fromOfficialSlot(slot), item);
    }

    /** The slots have the same numbers on both sides, except for those that only animals fill. */
    private static HostPlayer ownerOf(Object inventory, int slot) {
        HostPlayer player = of(Official.get(inventory, "player"));
        return player == null || slot >= player.getInventory().getSize() ? null : player;
    }

    public static Object itemIn(Object inventory, int slot) {
        HostPlayer player = ownerOf(inventory, slot);
        return player == null ? call(inventory, Grafts.REPLACED + "getItem", slot)
                : Bridges.handleOf(player.getInventory().getItem(slot));
    }

    public static void setItemIn(Object inventory, int slot, Object stack) {
        HostPlayer player = ownerOf(inventory, slot);
        if (player == null) {
            call(inventory, Grafts.REPLACED + "setItem", slot, stack);
        } else {
            player.getInventory().setItem(slot, Bridges.fromOfficial(stack));
        }
    }

    /** Puts a stack into a slot, or wherever there is room when the slot is negative. What finds no room stays in the stack. */
    public static boolean give(Object inventory, int slot, Object stack) {
        HostPlayer player = ownerOf(inventory, slot);
        if (player == null) {
            return (boolean) call(inventory, Grafts.REPLACED + "add", slot, stack);
        }
        ItemStack item = Bridges.fromOfficial(stack);
        if (item.isEmpty() || slot >= 0 && player.getInventory().getItem(slot) != null) {
            return false;
        }
        int left = 0;
        if (slot >= 0) {
            player.getInventory().setItem(slot, item);
        } else {
            left = player.getInventory().addItem(item.clone()).values().stream().mapToInt(ItemStack::getAmount).sum();
        }
        call(stack, "setCount", left);
        return left < item.getAmount();
    }

    public static boolean destroyBlock(Object gameMode, Object position) {
        HostPlayer player = of(Official.get(gameMode, "player"));
        Block block = LevelAccess.block(Internals.hollow().levels().of(player.getWorld()), position);
        return player.breakBlock(block);
    }

    public static void exhaust(Object official, float amount) {
        HostPlayer player = of(official);
        if (player == null) {
            return;
        }
        player.setExhaustion(player.getExhaustion() + amount);
    }
}
