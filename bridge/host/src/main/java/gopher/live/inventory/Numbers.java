package gopher.live.inventory;

import gopher.gen.Err;
import gopher.gen.OpException;
import gopher.live.Live;
import java.util.List;

/** What the core knows of a window besides its items. A window that is gone knows nothing. */
final class Numbers {
    private static final int NOBODY = -1;
    private static final int[] NOTHING = {};

    private Numbers() {}

    private static int player(Object self) {
        return self instanceof HostView view ? view.getPlayer().getEntityId() : NOBODY;
    }

    /** The number of the inventory at the top, by which the core finds the window. */
    private static int top(Object self) {
        Object top = self instanceof HostView view ? view.getTopInventory() : self;
        return top instanceof HostInventory inventory && inventory.source() == null ? inventory.id() : NOBODY;
    }

    static int[] of(Object self) {
        try {
            return top(self) == NOBODY ? NOTHING : Live.core().viewNumbers(player(self), top(self));
        } catch (OpException e) {
            return gone(e, NOTHING);
        }
    }

    static int at(Object self, int index) {
        int[] all = of(self);
        return index < all.length ? all[index] : 0;
    }

    static void set(Object self, int index, int value) {
        try {
            if (top(self) != NOBODY) {
                Live.core().viewTune(player(self), top(self), index, value);
            }
        } catch (OpException e) {
            gone(e, null);
        }
    }

    static List<String> choices(HostView self) {
        try {
            return top(self) == NOBODY ? List.of() : Live.core().viewChoices(player(self), top(self));
        } catch (OpException e) {
            return gone(e, List.of());
        }
    }

    private static <T> T gone(OpException e, T instead) {
        if (e.code != Err.GONE) {
            throw e;
        }
        return instead;
    }
}
