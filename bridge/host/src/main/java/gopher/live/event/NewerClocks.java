package gopher.live.event;

import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import org.bukkit.NamespacedKey;

/** Only for versions that have clocks. */
final class NewerClocks {
    private NewerClocks() {}

    static Object of(NamespacedKey name) {
        return RegistryAccess.registryAccess().getRegistry(RegistryKey.WORLD_CLOCK).get(name);
    }
}
