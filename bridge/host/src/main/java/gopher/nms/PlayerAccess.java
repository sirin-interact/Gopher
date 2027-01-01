package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.get;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import gopher.gen.ViewInfo;
import gopher.live.Live;
import gopher.live.player.HostPlayer;
import java.lang.reflect.Field;
import org.bukkit.Location;
import org.bukkit.block.Block;
import org.bukkit.inventory.ItemStack;

/** What plugins do to a hollow player happens to the one in the core. */
public final class PlayerAccess {
    private static final Field GAME_MODE = Official.field(type("server.level.ServerPlayer"), "gameMode");
    private static final Field GAME_TICKS = Official.field(type("server.level.ServerPlayerGameMode"), "gameTicks");

    private PlayerAccess() {}

    /** Placement engines keep the game mode and read this field to reject duplicate clicks within one tick. */
    static void clock(Object official) {
        if (official != null) {
            try {
                Object mode = GAME_MODE.get(official);
                if (mode != null) {
                    GAME_TICKS.setInt(mode, Live.tick());
                }
            } catch (IllegalAccessException e) {
                throw Official.rethrow(e);
            }
        }
    }

    private static HostPlayer of(Object official) {
        return EntityAccess.get(official, "bukkitEntity") instanceof HostPlayer player && !player.isStandIn() ? player : null;
    }

    /** Plugins read much of it out of fields, so these follow the core once per tick while somebody asks. */
    static void refresh(Object official, HostPlayer player) {
        Location at = player.getLocation();
        Object level = Internals.hollow().levels().of(player.getWorld()); // the former one may be closed
        set(official, "level", level);
        set(get(official, "gameMode"), "level", level);
        call(official, "absSnapTo", at.getX(), at.getY(), at.getZ(), at.getYaw(), at.getPitch());
        call(official, "setShiftKeyDown", player.isSneaking());
        call(official, "setSprinting", player.isSprinting());
        call(official, "setPose", constant(type("world.entity.Pose"), player.isSneaking() ? "CROUCHING" : "STANDING"));
        call(official, "setOnGround", player.isOnGround());
        set(get(official, "gameMode"), "gameModeForPlayer",
                constant(type("world.level.GameType"), player.getGameMode().name()));
        ViewInfo view = player.ask(Live.core()::viewInfo);
        if (view != null) { // only who is in the world has one
            Menus.follow(official, player, view.view());
        }
    }

    /** Players and creatures that only a plugin knows keep their own items. */
    public static Object item(Object official, Object slot) {
        HostPlayer player = of(official);
        if (player == null || !PackAccess.isWorn(Bridges.fromOfficialSlot(slot))) {
            return call(official, Grafts.REPLACED + "getItemBySlot", slot);
        }
        return PackAccess.worn(get(get(official, "inventory"), "equipment"), slot);
    }

    public static void setItem(Object official, Object slot, Object stack) {
        HostPlayer player = of(official);
        if (player == null || !PackAccess.isWorn(Bridges.fromOfficialSlot(slot))) {
            call(official, Grafts.REPLACED + "setItemSlot", slot, stack);
            return;
        }
        PackAccess.wear(get(get(official, "inventory"), "equipment"), slot, stack);
    }

    public static void setItem(Object official, Object slot, Object stack, boolean silent) {
        setItem(official, slot, stack);
    }

    /** The slots have the same numbers on both sides, except for those that only animals fill. */
    private static HostPlayer ownerOf(Object inventory, int slot) {
        HostPlayer player = PackAccess.owner(inventory);
        return player == null || slot >= player.getInventory().getSize() ? null : player;
    }

    public static Object itemIn(Object inventory, int slot) {
        HostPlayer player = ownerOf(inventory, slot);
        return player == null ? call(inventory, Grafts.REPLACED + "getItem", slot)
                : PackAccess.item(inventory, slot);
    }

    public static void setItemIn(Object inventory, int slot, Object stack) {
        HostPlayer player = ownerOf(inventory, slot);
        if (player == null) {
            call(inventory, Grafts.REPLACED + "setItem", slot, stack);
        } else {
            PackAccess.setItem(inventory, slot, stack);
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
        HostPlayer player = of(get(gameMode, "player"));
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
