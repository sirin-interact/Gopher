package gopher.live.inventory;

import gopher.live.Live;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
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
        HostStack[] seen = {content.clone()};
        // Keep the backing stack separate from the wrapper that a plugin can detach.
        return Stacks.mirror(content, changed -> {
            if (seen[0] == null) {
                return;
            }
            if (!now.get().equals(seen[0])) {
                seen[0] = null;
                return;
            }
            write.accept(changed);
            seen[0] = changed.clone();
        }).view();
    }

    static ItemStack of(SlotInventory inventory, int slot, HostStack content) {
        return content.isEmpty() ? null
                : of(content, () -> inventory.read(slot), item -> inventory.write(slot, item));
    }
}
