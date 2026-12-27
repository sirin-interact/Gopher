package gopher.boot;

import gopher.plugin.LifecycleManager;
import gopher.plugin.PluginHost;
import gopher.relink.LegacyMaterials;
import io.papermc.paper.plugin.lifecycle.event.LifecycleEventManager;
import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import java.util.Arrays;
import java.util.function.BooleanSupplier;
import net.kyori.adventure.text.flattener.ComponentFlattener;
import org.bukkit.Keyed;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.UnsafeValues;
import org.bukkit.material.MaterialData;
import org.bukkit.plugin.InvalidPluginException;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.PluginDescriptionFile;
import org.bukkit.plugin.java.JavaPlugin;

/** The part of UnsafeValues that plugin loading needs. */
@SuppressWarnings("deprecation")
public abstract class HostUnsafe implements UnsafeValues {
    @Override
    public byte[] processClass(PluginDescriptionFile description, String path, byte[] classFile) {
        return PluginHost.current().relink(description, path, classFile);
    }

    @Override
    public void checkSupported(PluginDescriptionFile description) throws InvalidPluginException {
        if (!isSupportedApiVersion(description.getAPIVersion())) {
            throw new InvalidPluginException("needs API version " + description.getAPIVersion()
                    + ", this server has " + HostContext.current().version().minecraft());
        }
    }

    @Override
    public boolean isSupportedApiVersion(String wanted) {
        return wanted == null || Arrays.compare(numbers(wanted), numbers(HostContext.current().version().minecraft())) <= 0;
    }

    private static int[] numbers(String version) {
        return PluginHost.versionNumbers(version);
    }

    @Override
    public <T extends Keyed> T get(RegistryKey<T> registry, NamespacedKey key) {
        return RegistryAccess.registryAccess().getRegistry(registry).get(key);
    }

    @Override
    public Material toLegacy(Material material) {
        return LegacyMaterials.legacy(material);
    }

    @Override
    public Material fromLegacy(Material material) {
        return LegacyMaterials.modern(material, 0);
    }

    @Override
    public Material fromLegacy(MaterialData material) {
        return fromLegacy(material, false);
    }

    @Override
    public Material fromLegacy(MaterialData material, boolean itemsFirst) {
        return LegacyMaterials.modern(material.getItemType(), material.getData());
    }

    /** Moved from here to InternalAPIBridge after 1.21.11. */
    public LifecycleEventManager<Plugin> createPluginLifecycleEventManager(JavaPlugin plugin, BooleanSupplier open) {
        return new LifecycleManager<>(plugin, open);
    }

    /** Moved from here to InternalAPIBridge after 1.21.11. */
    public ComponentFlattener componentFlattener() {
        return ComponentFlattener.basic();
    }
}
