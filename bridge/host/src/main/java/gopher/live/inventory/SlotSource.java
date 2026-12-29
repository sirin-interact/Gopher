package gopher.live.inventory;

import gopher.value.item.HostStack;
import java.util.List;
import org.bukkit.entity.HumanEntity;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;

/** Slots that are not in the core, but in an object of the official server. */
public interface SlotSource {
    /** The container behind it. */
    Object container();

    int size();

    int largestStack();

    HostStack read(int slot);

    void write(int slot, ItemStack item);

    List<HumanEntity> viewers();

    InventoryHolder holder();

    InventoryType type();
}
