package gopher.plugin;

import java.lang.reflect.Field;
import java.util.List;
import java.util.Map;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.SimplePluginManager;

/**
 * The two collections in which SimplePluginManager used to keep its plugins. Plugin managers unload a plugin by taking it
 * out of both.
 */
record ShownPlugins(List<Plugin> plugins, Map<String, Plugin> names) {
    @SuppressWarnings("unchecked")
    static ShownPlugins of(SimplePluginManager manager) {
        return new ShownPlugins((List<Plugin>) read(manager, "plugins"), (Map<String, Plugin>) read(manager, "lookupNames"));
    }

    private static Object read(SimplePluginManager manager, String name) {
        try {
            Field field = SimplePluginManager.class.getDeclaredField(name);
            field.setAccessible(true);
            return field.get(manager);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException("SimplePluginManager has no field " + name, e);
        }
    }

    void add(Plugin plugin) {
        plugins.add(plugin);
        names.put(plugin.getName(), plugin);
    }

    void remove(Plugin plugin) {
        plugins.remove(plugin);
        names.remove(plugin.getName(), plugin);
    }

    /** The names are asked first, because the list is as long as there are plugins. */
    boolean contains(Plugin plugin) {
        return names.get(plugin.getName()) == plugin || plugins.contains(plugin);
    }
}
