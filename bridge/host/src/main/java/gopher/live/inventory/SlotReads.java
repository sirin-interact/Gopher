package gopher.live.inventory;

import gopher.live.Live;
import java.util.List;
import java.util.function.Supplier;

/**
 * The slots of the inventory at which the server thread is looking. Many plugins go over an inventory slot by slot. After a few
 * questions about the same one everything in it is fetched, and that lasts until something can have changed.
 */
final class SlotReads<T> {
    /** As many as the pieces of armor. Whoever wants no more than those is better off without the rest. */
    static final int SINGLY = 4;

    private int inventory;
    private long moment;
    private int reads;
    private List<T> all;

    /** What the slot has in it, or null when the caller has to ask for it alone. */
    T read(int inventory, int slot, Supplier<List<T>> question) {
        long now = Live.core().moment();
        if (now == 0 || now != moment || inventory != this.inventory) {
            this.inventory = inventory;
            moment = now;
            reads = 0;
            all = null;
        }
        if (all == null) {
            if (now == 0 || reads++ < SINGLY) {
                return null;
            }
            List<T> answer = question.get();
            if (now != Live.core().lastMoment() || now != moment || inventory != this.inventory) {
                return in(answer, slot); // handlers have run meanwhile
            }
            all = answer;
        }
        return in(all, slot);
    }

    private static <T> T in(List<T> all, int slot) {
        return slot < all.size() ? all.get(slot) : null;
    }
}
