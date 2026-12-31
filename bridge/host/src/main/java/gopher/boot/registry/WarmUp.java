package gopher.boot.registry;

import gopher.boot.HostContext;
import gopher.synth.Synthesizer;
import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import java.util.List;
import org.bukkit.Registry;

/**
 * Initialises every API class whose initialiser needs the server. Two threads that race into these classes deadlock, so
 * this runs on the server thread before any other thread exists.
 */
public final class WarmUp {
    private static final List<String> CONSTANTS = List.of(
            "org.bukkit.Tag",
            "org.bukkit.GameRule",
            "org.bukkit.GameRules",
            "org.bukkit.Instrument",
            "org.bukkit.StructureType",
            "org.bukkit.damage.DamageEffect",
            "org.bukkit.event.inventory.InventoryType",
            "org.bukkit.inventory.InventoryView$Property",
            "org.bukkit.tag.DamageTypeTags",
            "com.destroystokyo.paper.MaterialTags",
            "io.papermc.paper.block.bed.BedEnterProblem",
            "io.papermc.paper.block.pot.PotPatternTypes",
            "io.papermc.paper.datacomponent.DataComponentTypes",
            "io.papermc.paper.entity.poi.PoiType$Occupancy",
            "io.papermc.paper.entity.poi.PoiTypes",
            "io.papermc.paper.plugin.lifecycle.event.types.LifecycleEvents",
            "io.papermc.paper.tag.EntityTags",
            "io.papermc.paper.world.Timelines",
            "io.papermc.paper.world.WorldClocks");

    /** What the API calls the class that looks a service up. */
    private static final String HOLDER = "$1Holder";

    private WarmUp() {}

    /** Returns the number of registry elements created. */
    public static int run(HostContext context) {
        Synthesizer.initialise(Registry.class);
        RegistryCatalog catalog = (RegistryCatalog) RegistryAccess.registryAccess();
        int elements = 0;
        for (RegistryKey<?> key : RegistryTypes.all().keySet()) {
            Synthesizer.initialise(RegistryTypes.typeOf(key));
            for (Object ignored : catalog.registry(key)) {
                elements++;
            }
        }
        CONSTANTS.forEach(name -> initialise(name, context));
        // Some are looked up through the context loader, which is a different one on threads of plugins.
        for (String service : context.services()) {
            initialise(service, context);
            initialise(service + HOLDER, context);
        }
        catalog.reportPlaceholders();
        return elements;
    }

    private static void initialise(String name, HostContext context) {
        if (!context.synthesizer().exists(name)) {
            return;
        }
        try {
            Class.forName(name, true, context.loader());
        } catch (ClassNotFoundException | LinkageError e) {
            Throwable reason = e.getCause() == null ? e : e.getCause();
            context.logger().warning(name + " cannot be used by plugins: " + reason);
        }
    }
}
