package gopher.live.inventory;

import gopher.boot.HostContext;
import gopher.gen.SlotContent;
import gopher.live.Live;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import gopher.value.text.Texts;
import java.util.Arrays;
import net.kyori.adventure.text.Component;

/** What plugins find inside an inventory that one of them has made. Some change the title in there before they open the window. */
public abstract class NamedContainer {
    private static final String CLASS = "org.bukkit.craftbukkit.inventory.CraftInventoryCustom$MinecraftInventory";

    private String given;
    private View[] slots;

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

    void replaced(int slot) {
        slots[slot] = null;
    }

    void replacedAll() {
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
            Runnable write = () -> {
                if (slots[slot] == view && view.revision > 0) {
                    view.revision = inventory.writeBack(slot, view.revision, changed);
                }
            };
            if (Live.onServerThread()) {
                write.run();
            } else { // the slot gets it as soon as the server has time, unless something else is there by then
                Live.nextTick(write);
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
