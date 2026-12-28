package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.type;

import gopher.live.Live;
import java.util.AbstractList;
import java.util.Arrays;
import java.util.Queue;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.function.Supplier;
import org.bukkit.Bukkit;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;

/**
 * The items of an inventory of the core in the form that the official classes want: a list whose stacks may be changed in
 * place. It looks once per tick what is there now, and tells the core at the end of the tick what has become different.
 */
final class LiveItems extends AbstractList<Object> {
    private static final Queue<LiveItems> USED = new ConcurrentLinkedQueue<>();
    private static final Object EMPTY = Official.constant(type("world.item.ItemStack"), "EMPTY");

    private final Supplier<? extends Inventory> source;
    private final Object[] lent;
    /** What the core had, as each side sees it. */
    private final ItemStack[] known;
    private final Object[] before;
    private int tick = -1;

    private LiveItems(Supplier<? extends Inventory> source, int size) {
        this.source = source;
        lent = new Object[size];
        known = new ItemStack[size];
        before = new Object[size];
        Arrays.fill(lent, EMPTY);
        Arrays.fill(before, EMPTY);
    }

    /** As the list class of the game. */
    static Object of(Supplier<? extends Inventory> source, int size) {
        return Official.create(type("core.NonNullList"), new LiveItems(source, size), EMPTY);
    }

    @Override
    public int size() {
        return lent.length;
    }

    @Override
    public Object get(int slot) {
        look();
        return lent[slot];
    }

    @Override
    public Object set(int slot, Object stack) {
        look();
        Object former = lent[slot];
        lent[slot] = stack;
        return former;
    }

    private void look() {
        if (tick == Live.tick() || !Bukkit.isPrimaryThread()) {
            return;
        }
        settle();
        tick = Live.tick();
        USED.add(this);
        ItemStack[] now = source.get().getContents();
        for (int i = 0; i < lent.length; i++) {
            if (now[i] == null ? known[i] != null : !now[i].equals(known[i])) {
                known[i] = now[i] == null ? null : now[i].clone();
                lent[i] = Bridges.toOfficial(now[i]);
                before[i] = copy(lent[i]);
            }
        }
    }

    private static Object copy(Object stack) {
        return call(stack, "copy");
    }

    static boolean isSame(Object one, Object other) {
        return one == other || (boolean) Official.callStatic(type("world.item.ItemStack"), "matches", one, other);
    }

    private void settle() {
        if (tick < 0) {
            return;
        }
        tick = -1;
        for (int i = 0; i < lent.length; i++) {
            if (!isSame(lent[i], before[i])) {
                ItemStack item = Bridges.fromOfficial(lent[i]);
                source.get().setItem(i, item);
                known[i] = item.isEmpty() ? null : item;
                before[i] = copy(lent[i]);
            }
        }
    }

    /** From now on every list looks again. */
    static void settleAll() {
        for (int left = USED.size(); left > 0; left--) {
            LiveItems items = USED.remove();
            Hollow.attempt(items::settle);
        }
    }
}
