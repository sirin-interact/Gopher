package gopher.live;

import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.WeakHashMap;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.metadata.MetadataValue;
import org.bukkit.plugin.Plugin;

/**
 * What plugins attach to objects while the server runs. It hangs on the identity of the object, such as the UUID of an
 * entity, because the object itself may be a new one at every look. A plugin that is gone takes its values along.
 */
public final class Metadata {
    private final Map<Object, Map<String, Map<Plugin, MetadataValue>>> values = new ConcurrentHashMap<>();

    public void set(Object owner, String name, MetadataValue value) {
        Plugin plugin = Objects.requireNonNull(value.getOwningPlugin(), "the value belongs to no plugin");
        values.compute(owner, (ignored, own) -> {
            Map<String, Map<Plugin, MetadataValue>> all = own == null ? new ConcurrentHashMap<>() : own;
            Map<Plugin, MetadataValue> found = all.computeIfAbsent(name, k -> new WeakHashMap<>(1));
            synchronized (found) {
                found.remove(plugin); // after a reload the former object equals the new one and would stay the key
                found.put(plugin, value);
            }
            return all;
        });
    }

    public List<MetadataValue> get(Object owner, String name) {
        Map<String, Map<Plugin, MetadataValue>> own = values.get(owner);
        Map<Plugin, MetadataValue> found = own == null ? null : own.get(name);
        if (found == null) {
            return List.of();
        }
        synchronized (found) {
            return List.copyOf(found.values());
        }
    }

    public boolean has(Object owner, String name) {
        return !get(owner, name).isEmpty();
    }

    public void remove(Object owner, String name, Plugin plugin) {
        Objects.requireNonNull(plugin, "plugin");
        values.computeIfPresent(owner, (ignored, own) -> {
            own.computeIfPresent(name, (key, found) -> {
                synchronized (found) {
                    found.remove(plugin);
                    return found.isEmpty() ? null : found;
                }
            });
            return own.isEmpty() ? null : own;
        });
    }

    /** The object is gone for good. */
    public void forget(Object owner) {
        values.remove(owner);
    }
}
