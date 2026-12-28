package gopher.live.inventory;

import gopher.live.Live;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import org.bukkit.inventory.ItemStack;

/** Stacks that write their changes back into the slot they came from. */
final class Mirrors {
    private Mirrors() {}

    /**
     * Plugins keep such stacks for a while. When the slot has got another content in the meantime, writing would make
     * items out of nothing, so the stack then lives on by itself. Other threads always get such a stack.
     */
    static ItemStack of(SlotInventory inventory, int slot, HostStack content) {
        if (content.isEmpty()) {
            return null;
        }
        if (!Live.onServerThread()) {
            return content;
        }
        HostStack[] seen = {content.clone()};
        return Stacks.mirror(Stacks.toWire(content), changed -> {
            if (seen[0] == null) {
                return;
            }
            if (!inventory.read(slot).equals(seen[0])) {
                seen[0] = null;
                return;
            }
            inventory.write(slot, changed);
            seen[0] = changed.clone();
        });
    }
}
