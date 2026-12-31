package gopher.live.core;

import gopher.gen.InvInfo;
import gopher.gen.Item;
import gopher.gen.Loc;
import java.util.LinkedHashSet;
import java.util.Set;

/** Slots in the memory of the fake core. */
final class CoreInventory {
    final int id;
    final InvInfo info;
    final Item[] items;
    final long[] revisions;
    final Set<Integer> viewers = new LinkedHashSet<>();

    CoreInventory(int id, String kind, int size, int menu, byte[] title, Loc at, int holder) {
        this.id = id;
        info = new InvInfo(kind, size, menu, title, at, holder);
        items = CoreEntity.empty(size);
        revisions = new long[size];
    }
}
