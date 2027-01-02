package gopher.live.event;

import gopher.gen.Events;
import gopher.gen.Pos;
import gopher.live.world.HostWorld;
import gopher.live.world.WorldSearches;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import io.papermc.paper.event.world.StructuresLocateEvent;
import io.papermc.paper.math.Position;
import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import java.util.Collection;
import java.util.List;
import java.util.Objects;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.generator.structure.Structure;

/** Searches for structures, whether the core or a plugin begins them. */
public final class SearchEvents {
    private SearchEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.StructureSearch.NUMBER, SearchEvents::searched, StructuresLocateEvent.class);
    }

    private static Registry<Structure> structures() {
        return RegistryAccess.registryAccess().getRegistry(RegistryKey.STRUCTURE);
    }

    public static List<Structure> named(Collection<String> names) {
        return names.stream().map(NamespacedKey::fromString).filter(Objects::nonNull).map(structures()::get).filter(Objects::nonNull).toList();
    }

    public static List<String> names(Collection<Structure> structures) {
        return structures.stream().map(structure -> structures().getKeyOrThrow(structure).toString()).toList();
    }

    /** Whether somebody wants to know that a plugin searches now. */
    public static boolean heard() {
        return EventBridge.hasListener(StructuresLocateEvent.getHandlerList()) && Bukkit.isPrimaryThread();
    }

    public static StructuresLocateEvent ask(Location from, List<Structure> structures, int radius, boolean fresh) {
        StructuresLocateEvent event = new StructuresLocateEvent(from.getWorld(), from, structures, radius, fresh);
        Bukkit.getPluginManager().callEvent(event);
        return event;
    }

    private static void searched(Events.StructureSearch e) {
        HostWorld world = Wire.world(e.w());
        List<Structure> usual = named(e.names());
        StructuresLocateEvent event = new StructuresLocateEvent(
                world, new Location(world, e.from().x(), e.from().y(), e.from().z()), usual, e.radius(), e.fresh());
        if (!EventBridge.call(e, event)) {
            return;
        }
        if (event.getResult() != null) {
            Position at = event.getResult().pos();
            e.found(new Pos(at.blockX(), at.blockY(), at.blockZ()));
            e.what(names(List.of(event.getResult().structure())).getFirst());
            return;
        }
        if (!event.getStructures().equals(usual)) {
            e.names(names(event.getStructures()));
        }
        if (event.getRadius() != e.radius() || event.shouldFindUnexplored() != e.fresh()) {
            WorldSearches.find(world, event.getOrigin(), "bounds", Compound.builder()
                    .put("radius", event.getRadius()).put("fresh", Nbt.flag(event.shouldFindUnexplored())).build());
        }
    }
}
