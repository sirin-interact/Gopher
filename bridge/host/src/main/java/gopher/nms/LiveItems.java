package gopher.nms;

import static gopher.nms.Official.type;

import java.util.AbstractList;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Set;
import java.util.function.Supplier;
import org.bukkit.Bukkit;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;

/**
 * The items of an inventory of the core in the form that the official classes want: a list whose stacks may be changed in
 * place. It looks what is there when somebody asks for the first time in a call of the core, or after another change, and
 * tells the core what has become different before that goes on. Only the server thread keeps it up to date.
 */
final class LiveItems extends AbstractList<Object> {
    /** Those that somebody has used in the present call, the latest at the end. */
    private static final List<LiveItems> USED = new ArrayList<>();
    /** Those of earlier calls since the last tick. */
    private static final Set<LiveItems> EARLIER = Collections.newSetFromMap(new IdentityHashMap<>());
    private static final int NEWEST = 4;
    private static final Object EMPTY = Official.constant(type("world.item.ItemStack"), "EMPTY");
    private static int changes;
    private static boolean busy;

    private final Supplier<? extends Inventory> source;
    private final int first;
    private final Object[] lent;
    private final Footprint[] prints;
    /** What the core has. */
    private final ItemStack[] known;
    private int seen = -1;
    private boolean used;

    private LiveItems(Supplier<? extends Inventory> source, int first, int size) {
        this.source = source;
        this.first = first;
        lent = new Object[size];
        prints = new Footprint[size];
        known = new ItemStack[size];
        Arrays.fill(lent, EMPTY);
        for (int i = 0; i < size; i++) {
            prints[i] = new Footprint();
            prints[i].follow(EMPTY);
        }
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
        if (seen == changes || !Bukkit.isPrimaryThread()) {
            return;
        }
        Inventory inventory = source.get();
        if (inventory == null) {
            return;
        }
        ItemStack[] all = inventory.getContents();
        seen = changes;
        if (!used) {
            used = true;
            USED.add(this);
        }
        for (int i = 0; i < lent.length; i++) {
            if (!isKnown(i, all[first + i])) {
                adopt(i, all[first + i]);
            }
        }
    }

    private boolean isKnown(int slot, ItemStack item) {
        return item == null ? known[slot] == null : item.equals(known[slot]);
    }

    private void know(int slot, ItemStack item) {
        known[slot] = item == null ? null : item.clone();
    }

    private void adopt(int slot, ItemStack item) {
        know(slot, item);
        lent[slot] = Bridges.toOfficial(item);
        prints[slot].follow(lent[slot]);
    }

    /** A stack whose slot has got something else in the meantime belongs to nobody any more. */
    private void collect() {
        Inventory inventory = null;
        ItemStack[] all = null;
        for (int i = 0; i < lent.length; i++) {
            if (!prints[i].follow(lent[i])) {
                continue;
            }
            if (all == null) {
                inventory = source.get();
                if (inventory == null) {
                    return;
                }
                all = inventory.getContents();
            }
            if (isKnown(i, all[first + i])) {
                ItemStack item = Bridges.fromOfficial(lent[i]);
                inventory.setItem(first + i, item);
                ItemStack now = inventory.getItem(first + i);
                if (now == null ? item.isEmpty() : now.getType() == item.getType() && now.getAmount() == item.getAmount()) {
                    know(i, now); // the core may have put its components into another form
                    continue;
                }
                all[first + i] = now;
            }
            adopt(i, all[first + i]);
        }
    }

    private static void collect(Iterable<LiveItems> those) {
        if (busy) {
            return;
        }
        busy = true;
        for (LiveItems items : those) {
            Hollow.attempt(items::collect);
        }
        busy = false;
    }

    /** Many plugins go through all players, so this does not look at everybody. */
    static void collectNewest() {
        if (!busy && !USED.isEmpty()) {
            collect(List.copyOf(USED.subList(Math.max(USED.size() - NEWEST, 0), USED.size())));
        }
    }

    static void collectAll() {
        if (!busy && !USED.isEmpty()) {
            collect(List.copyOf(USED));
        }
    }

    /** From now on every list looks again. */
    static void changed() {
        changes++;
    }

    /** The core goes on. */
    static void handOver() {
        if (USED.isEmpty() || busy) {
            return;
        }
        for (LiveItems items : USED) {
            items.used = false;
            EARLIER.add(items);
        }
        USED.clear();
    }

    static void tick() {
        if (!EARLIER.isEmpty()) {
            List<LiveItems> those = List.copyOf(EARLIER);
            EARLIER.clear();
            collect(those);
        }
    }
}
