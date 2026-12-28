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
    private final int first;
    private final Object[] lent;
    /** What the core had, as each side sees it. */
    private final ItemStack[] known;
    private final Object[] before;
    private int tick = -1;

    private LiveItems(Supplier<? extends Inventory> source, int first, int size) {
        this.source = source;
        this.first = first;
        lent = new Object[size];
        known = new ItemStack[size];
        before = new Object[size];
        Arrays.fill(lent, EMPTY);
        Arrays.fill(before, EMPTY);
    }

    /** As the list class of the game. */
    static Object of(Supplier<? extends Inventory> source, int size) {
        return of(source, 0, size);
    }

    /** When the source answers null, its owner has left, and the list goes on alone with what it had. */
    static Object of(Supplier<? extends Inventory> source, int first, int size) {
        return Official.create(type("core.NonNullList"), new LiveItems(source, first, size), EMPTY);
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
        Inventory inventory = source.get();
        if (inventory == null) {
            return;
        }
        ItemStack[] all = inventory.getContents();
        for (int i = 0; i < lent.length; i++) {
            ItemStack now = all[first + i];
            if (now == null ? known[i] != null : !now.equals(known[i])) {
                known[i] = now == null ? null : now.clone();
                lent[i] = Bridges.toOfficial(now);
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
        Inventory inventory = source.get();
        for (int i = 0; i < lent.length && inventory != null; i++) {
            if (!isSame(lent[i], before[i])) {
                ItemStack item = Bridges.fromOfficial(lent[i]);
                inventory.setItem(first + i, item);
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
