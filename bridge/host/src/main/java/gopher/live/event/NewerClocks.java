package gopher.live.event;

import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import org.bukkit.NamespacedKey;
import org.bukkit.event.Event;
import org.bukkit.event.world.ClockTimeSkipEvent;

/** Only for versions that have clocks. */
final class NewerClocks {
    static final Class<? extends Event> SKIP = ClockTimeSkipEvent.class;

    private NewerClocks() {}

    static Object of(NamespacedKey name) {
        return RegistryAccess.registryAccess().getRegistry(RegistryKey.WORLD_CLOCK).get(name);
    }
}
