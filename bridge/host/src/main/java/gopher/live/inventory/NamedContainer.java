package gopher.live.inventory;

import gopher.boot.HostContext;
import gopher.gen.SlotContent;
import gopher.live.Lent;
import gopher.live.Live;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import gopher.value.text.Texts;
import java.util.Arrays;
import java.util.List;
import net.kyori.adventure.text.Component;

/** What plugins find inside an inventory that one of them has made. Some change the title in there before they open the window. */
public abstract class NamedContainer {
    private static final String CLASS = "org.bukkit.craftbukkit.inventory.CraftInventoryCustom$MinecraftInventory";

    private String given;
    private View[] slots;
    private int shelf;
    private volatile Reading reading;

    static final class Reading {
        long revision;
        final HostStack[] slots;
        List<HostStack> all;

        Reading(long revision, int size) {
            this.revision = revision;
            slots = new HostStack[size];
        }
    }

    public abstract String field$title();

    public abstract void field$title(String title);

    static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(CLASS).extending(NamedContainer.class.getName()).field("title", String.class.getName()));
    }

    static NamedContainer of(Component title, int size) {
        NamedContainer container = HostContext.current().synthesizer().create(CLASS);
        container.slots = new View[size];
        container.given = Texts.toLegacy(title);
        container.field$title(container.given);
        return container;
    }

    void track(int id) {
        shelf = id;
    }

    // Called only on the server thread. An intervening write makes the previous reading unusable,
    // even when a nested call returns after a newer read.
    Reading current() {
        if (shelf <= 0) {
            return null;
        }
        Lent.hurry();
        long revision = Live.region().shelfRevision(shelf);
        if (revision == 0) {
            return reading = null;
        }
        Reading known = reading;
        if (known == null || known.revision != revision) {
            reading = known = new Reading(revision, slots.length);
        }
        return known;
    }

    void replaced(int slot) {
        reading = null;
        slots[slot] = null;
    }

    void replacedAll() {
        reading = null;
        Arrays.fill(slots, null);
    }

    private static final class View {
        volatile long revision;
        HostStack item;
    }

    // The named container belongs to the inventory, even when a window adds another wrapper.
    HostStack observed(HostInventory inventory, int slot, SlotContent row) {
        View prior = slots[slot];
        if (prior != null && row.revision() > 0 && prior.revision == row.revision()) {
            return prior.item;
        }
        if (row.stack().id() < 0 || row.revision() <= 0) {
            slots[slot] = null;
            return Stacks.fromWire(row.stack());
        }
        View view = new View();
        view.revision = row.revision();
        view.item = Stacks.mirror(row.stack(), changed -> {
            if (!Live.onServerThread()) {
                view.revision = 0;
                reading = null;
            } else if (slots[slot] == view && view.revision > 0) {
                Reading before = reading;
                long expected = before == null ? 0 : before.revision + 1;
                view.revision = inventory.writeBack(slot, view.revision, changed);
                if (view.revision == 0) {
                    reading = null;
                } else if (before != null && reading == before && before.slots[slot] == changed
                        && expected != 0 && Live.region().shelfRevision(shelf) == expected) {
                    // The core accepted our edit and no other write intervened.
                    before.revision = expected;
                }
            }
        });
        slots[slot] = view;
        return view.item;
    }

    /** The title that a plugin has put here, or the usual one. */
    Component titleOr(Component usual) {
        String now = field$title();
        return now == null || now.equals(given) ? usual : Texts.fromPlainLegacy(now);
    }
}
