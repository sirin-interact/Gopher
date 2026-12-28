package gopher.live.loot;

import java.util.Collection;
import java.util.Set;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.loot.LootContext;

/** Methods of loot tables that older versions of the API do not have. */
public final class NewerLoot {
    private NewerLoot() {}

    public static Collection<ItemStack> populateLoot(Object self, LootContext context) {
        return LootTraits.populateLoot(self, context.getRandom(), context);
    }

    public static void fillInventory(Object self, Inventory inventory, LootContext context) {
        LootTraits.fillInventory(self, inventory, context.getRandom(), context);
    }

    /** The core leaves out what depends on something that the context does not have. */
    public static boolean isValidContext(Object self, LootContext context) {
        return true;
    }

    public static Set<?> requiredContextKeys(Object self) {
        return Set.of();
    }

    public static Set<?> allowedContextKeys(Object self) {
        return Set.of();
    }
}
