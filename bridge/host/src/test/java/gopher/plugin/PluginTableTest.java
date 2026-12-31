package gopher.plugin;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertSame;

import io.papermc.paper.plugin.configuration.PluginMeta;
import java.util.HashSet;
import java.util.List;
import java.util.Random;
import java.util.Set;
import java.util.function.Predicate;
import org.junit.jupiter.api.Test;

class PluginTableTest {
    private static final int GRAPHS = 3000;

    /** The search that looked at every plugin for each name. */
    private record Reference(List<PluginEntry> plugins, Predicate<PluginEntry> shown) {
        private static boolean answers(PluginEntry entry, String name) {
            return entry.meta.getName().equals(name) || entry.meta.getProvidedPlugins().contains(name);
        }

        PluginEntry find(String name) {
            PluginEntry provider = null;
            for (PluginEntry entry : plugins) {
                if (!answers(entry, name) || !shown.test(entry)) {
                    continue;
                }
                if (entry.name().equals(name)) {
                    return entry;
                }
                provider = provider == null ? entry : provider;
            }
            return provider;
        }

        boolean dependsOn(PluginMeta plugin, PluginMeta dependency, Set<String> seen) {
            return anyLeadsTo(plugin.getPluginDependencies(), dependency, seen)
                    || anyLeadsTo(plugin.getPluginSoftDependencies(), dependency, seen);
        }

        boolean anyLeadsTo(List<String> names, PluginMeta dependency, Set<String> seen) {
            for (String name : names) {
                if (name.equals(dependency.getName()) || dependency.getProvidedPlugins().contains(name)) {
                    return true;
                }
                PluginEntry entry = find(name);
                if (entry != null && seen.add(name) && dependsOn(entry.meta, dependency, seen)) {
                    return true;
                }
            }
            return false;
        }
    }

    @Test
    void answersLikeASearchThroughAllPlugins() {
        Random random = new Random(1);
        for (int graph = 0; graph < GRAPHS; graph++) {
            int count = 1 + random.nextInt(12);
            List<PluginEntry> plugins = RandomPlugins.of(random, count);
            Set<PluginEntry> gone = new HashSet<>();
            plugins.stream().filter(plugin -> random.nextInt(5) == 0).forEach(gone::add);
            Predicate<PluginEntry> shown = plugin -> !gone.contains(plugin);
            Reference reference = new Reference(plugins, shown);
            PluginTable table = new PluginTable(plugins);
            for (int i = 0; i < count + 5; i++) {
                assertSame(reference.find("P" + i), table.find("P" + i, shown), "graph " + graph + ", name " + i);
            }
            for (PluginEntry one : plugins) {
                Set<String> hard = table.namesFrom(one.meta.getPluginDependencies(), shown);
                Set<String> all = new HashSet<>(hard);
                all.addAll(table.namesFrom(one.meta.getPluginSoftDependencies(), shown));
                for (PluginEntry other : plugins) {
                    String about = "graph " + graph + ", " + one.name() + " and " + other.name();
                    assertEquals(reference.anyLeadsTo(one.meta.getPluginDependencies(), other.meta, new HashSet<>()),
                            PluginTable.isNamed(hard, other.meta), about);
                    assertEquals(reference.dependsOn(one.meta, other.meta, new HashSet<>()),
                            PluginTable.isNamed(all, other.meta), about);
                }
            }
        }
    }
}
