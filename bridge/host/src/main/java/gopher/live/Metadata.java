package gopher.live;

import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.metadata.MetadataValue;
import org.bukkit.plugin.Plugin;

/**
 * What plugins attach to objects while the server runs. It hangs on the identity of the object, such as the UUID of an
 * entity, because the object itself may be a new one at every look.
 */
public final class Metadata {
    private final Map<Object, Map<String, Map<Plugin, MetadataValue>>> values = new ConcurrentHashMap<>();

    public void set(Object owner, String name, MetadataValue value) {
        Plugin plugin = Objects.requireNonNull(value.getOwningPlugin(), "the value belongs to no plugin");
        values.compute(owner, (ignored, own) -> {
            Map<String, Map<Plugin, MetadataValue>> all = own == null ? new ConcurrentHashMap<>() : own;
            all.computeIfAbsent(name, k -> new ConcurrentHashMap<>()).put(plugin, value);
            return all;
        });
    }

    public List<MetadataValue> get(Object owner, String name) {
        Map<String, Map<Plugin, MetadataValue>> own = values.get(owner);
        Map<Plugin, MetadataValue> found = own == null ? null : own.get(name);
        return found == null ? List.of() : List.copyOf(found.values());
    }

    public boolean has(Object owner, String name) {
        Map<String, Map<Plugin, MetadataValue>> own = values.get(owner);
        return own != null && own.containsKey(name);
    }

    public void remove(Object owner, String name, Plugin plugin) {
        Objects.requireNonNull(plugin, "plugin");
        values.computeIfPresent(owner, (ignored, own) -> {
            own.computeIfPresent(name, (key, found) -> {
                found.remove(plugin);
                return found.isEmpty() ? null : found;
            });
            return own.isEmpty() ? null : own;
        });
    }

    /** The object is gone for good. */
    public void forget(Object owner) {
        values.remove(owner);
    }
}
