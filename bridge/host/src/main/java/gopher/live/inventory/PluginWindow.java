package gopher.live.inventory;

import org.bukkit.event.inventory.InventoryCloseEvent;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.ItemStack;

/** A window that a plugin shows to a player around the core, which knows nothing of it. */
public interface PluginWindow {
    InventoryView view();

    ItemStack cursor();

    void cursor(ItemStack item);

    /** The client closes it by itself when it gets another window. */
    void close(InventoryCloseEvent.Reason reason, boolean tellClient);
}
