package gopher.nms;

import static gopher.nms.Official.type;

import gopher.live.Live;
import gopher.value.nbt.Compound;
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
 * place. It looks what is there when somebody asks and something may have changed since the last time, and
 * tells the core what has become different before that goes on. Only the server thread keeps it up to date.
 */
final class LiveItems extends AbstractList<Object> {
    /** Those that somebody has used in the present call, the latest at the end. */
    private static final List<LiveItems> USED = new ArrayList<>();
    /** Those of earlier calls since the last tick. */
    private static final Set<LiveItems> EARLIER = Collections.newSetFromMap(new IdentityHashMap<>());
    /** The ones that somebody has used last, the latest at the start. */
    private static final LiveItems[] NEWEST = new LiveItems[4];
    private static final Object EMPTY = Official.constant(type("world.item.ItemStack"), "EMPTY");
    private static int changes;
    private static boolean busy;

    private final Supplier<? extends Inventory> source;
    private final int first;
    private final Object[] lent;
    private final Footprint[] prints;
    /** What the core has. */
    private final ItemStack[] known;
    /** What the game cannot read of it. */
    private final Compound[] hidden;
    private int seen = -1;
    private long moment;
    private boolean used;

    private LiveItems(Supplier<? extends Inventory> source, int first, int size) {
        this.source = source;
        this.first = first;
        lent = new Object[size];
        prints = new Footprint[size];
        known = new ItemStack[size];
        hidden = new Compound[size];
        Arrays.fill(hidden, Compound.EMPTY);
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
        if (stack != former) {
            hidden[slot] = Compound.EMPTY;
        }
        return former;
    }

    private void look() {
        if (!Bukkit.isPrimaryThread()) {
            return;
        }
        if (seen == changes && moment == Live.core().lastMoment()) {
            comeFirst();
            return;
        }
        Inventory inventory = source.get();
        if (inventory == null) {
            return;
        }
        ItemStack[] all = inventory.getContents();
        seen = changes;
        moment = Live.core().lastMoment();
        if (!used) {
            used = true;
            USED.add(this);
        }
        comeFirst();
        for (int i = 0; i < lent.length; i++) {
            if (!isKnown(i, all[first + i])) {
                adopt(i, all[first + i]);
            }
        }
    }

    private void comeFirst() {
        if (NEWEST[0] == this) {
            return;
        }
        int at = 1;
        while (at < NEWEST.length - 1 && NEWEST[at] != this) {
            at++;
        }
        System.arraycopy(NEWEST, 0, NEWEST, 1, at);
        NEWEST[0] = this;
    }

    private boolean isKnown(int slot, ItemStack item) {
        return item == null ? known[slot] == null : item.equals(known[slot]);
    }

    private void know(int slot, ItemStack item) {
        known[slot] = item == null ? null : item.clone();
    }

    private void adopt(int slot, ItemStack item) {
        know(slot, item);
        Bridges.Reading reading = Bridges.read(item);
        lent[slot] = reading.official();
        hidden[slot] = reading.hidden();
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
                ItemStack item = Bridges.fromOfficial(lent[i], hidden[i]);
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

    /** Some places may be empty. */
    private static void collect(LiveItems[] those) {
        if (busy) {
            return;
        }
        busy = true;
        for (LiveItems items : those) {
            if (items != null) {
                Hollow.attempt(items::collect);
            }
        }
        busy = false;
    }

    /** Many plugins go through all players, so this does not look at everybody. */
    static void collectNewest() {
        if (!busy && NEWEST[0] != null) {
            collect(NEWEST.clone());
        }
    }

    static void collectAll() {
        if (!busy && !USED.isEmpty()) {
            collect(USED.toArray(LiveItems[]::new));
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
        Arrays.fill(NEWEST, null);
    }

    static void tick() {
        if (!EARLIER.isEmpty()) {
            LiveItems[] those = EARLIER.toArray(LiveItems[]::new);
            EARLIER.clear();
            collect(those);
        }
    }
}
