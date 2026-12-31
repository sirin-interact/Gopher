package gopher.plugin;

import io.papermc.paper.plugin.configuration.PluginMeta;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Collections;
import java.util.Deque;
import java.util.HashMap;
import java.util.HashSet;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.function.Predicate;
import org.bukkit.plugin.Plugin;

/** All plugins, found without a look at each of them. A new table is made whenever a plugin comes or gets its object. */
final class PluginTable {
    private final List<PluginEntry> entries;
    private final Map<String, PluginEntry> byName = new HashMap<>();
    /** Those that stand in for a name, in their order. */
    private final Map<String, List<PluginEntry>> providers = new HashMap<>();
    /** By identity, because a plugin equals the one with its name that it has replaced. */
    private final Map<Plugin, PluginEntry> byObject = new IdentityHashMap<>();

    /** No two of them have the same name. */
    PluginTable(List<PluginEntry> plugins) {
        entries = List.copyOf(plugins);
        for (PluginEntry entry : entries) {
            byName.put(entry.name(), entry);
            for (String name : entry.meta.getProvidedPlugins()) {
                providers.computeIfAbsent(name, ignored -> new ArrayList<>()).add(entry);
            }
            if (entry.plugin != null) {
                byObject.put(entry.plugin, entry);
            }
        }
    }

    List<PluginEntry> entries() {
        return entries;
    }

    PluginEntry of(Plugin plugin) {
        return byObject.get(plugin);
    }

    /** The plugin with this name, else the first that stands in for it, else null. Those that do not fit are passed over. */
    PluginEntry find(String name, Predicate<PluginEntry> fits) {
        PluginEntry own = byName.get(name);
        if (own != null && fits.test(own)) {
            return own;
        }
        for (PluginEntry provider : providers.getOrDefault(name, List.of())) {
            if (fits.test(provider)) {
                return provider;
            }
        }
        return null;
    }

    /** These names and all that the plugins behind them name as hard or soft dependencies, directly or through others. */
    Set<String> namesFrom(Collection<String> names, Predicate<PluginEntry> fits) {
        Set<String> found = new HashSet<>();
        Deque<String> open = new ArrayDeque<>(names);
        while (!open.isEmpty()) {
            String name = open.pop();
            if (found.add(name) && find(name, fits) instanceof PluginEntry entry) {
                open.addAll(entry.meta.getPluginDependencies());
                open.addAll(entry.meta.getPluginSoftDependencies());
            }
        }
        return found;
    }

    /** Whether a plugin answers to one of the names. */
    static boolean isNamed(Set<String> names, PluginMeta plugin) {
        return names.contains(plugin.getName()) || !Collections.disjoint(names, plugin.getProvidedPlugins());
    }
}
