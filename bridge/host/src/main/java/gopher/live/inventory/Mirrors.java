package gopher.live.inventory;

import gopher.live.Live;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import java.lang.ref.WeakReference;
import java.util.HashMap;
import java.util.Map;
import java.util.function.Consumer;
import java.util.function.Supplier;
import org.bukkit.inventory.ItemStack;

/** Stacks that write their changes back to where they came from. */
public final class Mirrors {
    private Mirrors() {}

    /**
     * Plugins keep such stacks for a while. When something else has taken the place in the meantime, writing would make
     * items out of nothing, so the stack then lives on by itself. Other threads always get such a stack.
     */
    public static HostStack of(HostStack content, Supplier<HostStack> now, Consumer<ItemStack> write) {
        if (content.isEmpty() || !Live.onServerThread()) {
            return content;
        }
        return new Place(content, now, write).stack.view();
    }

    /** What lies in one place. All its views share the stack, which writes to the place as long as that has the same. */
    private static final class Place {
        // Keep the backing stack separate from the wrapper that a plugin can detach.
        final HostStack stack;
        /** Null as soon as something else has taken the place. */
        HostStack seen;

        Place(HostStack content, Supplier<HostStack> now, Consumer<ItemStack> write) {
            seen = content.clone();
            stack = Stacks.mirror(content, changed -> {
                if (seen == null) {
                    return;
                }
                if (!now.get().equals(seen)) {
                    seen = null;
                    return;
                }
                write.accept(changed);
                seen = changed.clone();
            });
        }
    }

    /**
     * The stacks that plugins hold of the places of one inventory or entity. Whoever asks for a place gets the same stack
     * as those before, unless something else is there. When two plugins take one item each, both are gone.
     */
    public static final class Handles {
        // A view keeps the stack alive, and that its place.
        private final Map<Integer, WeakReference<Place>> places = new HashMap<>();

        public HostStack of(int place, HostStack content, Supplier<HostStack> now, Consumer<ItemStack> write) {
            if (content.isEmpty() || !Live.onServerThread()) {
                return content;
            }
            WeakReference<Place> known = places.get(place);
            Place shared = known == null ? null : known.get();
            if (shared == null || !content.equals(shared.seen) || !content.equals(shared.stack)) {
                shared = new Place(content, now, write);
                places.put(place, new WeakReference<>(shared));
            }
            return shared.stack.view();
        }

        ItemStack of(SlotInventory inventory, int slot, HostStack content) {
            return content.isEmpty() ? null
                    : of(slot, content, () -> inventory.read(slot), item -> inventory.write(slot, item));
        }
    }
}
