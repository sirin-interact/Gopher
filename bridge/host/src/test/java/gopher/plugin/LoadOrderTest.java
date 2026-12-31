package gopher.plugin;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.io.StringReader;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Random;
import java.util.Set;
import org.bukkit.plugin.InvalidDescriptionException;
import org.bukkit.plugin.PluginDescriptionFile;
import org.junit.jupiter.api.Test;

class LoadOrderTest {
    private final List<PluginEntry> plugins = new ArrayList<>();
    private final List<String> cycles = new ArrayList<>();

    private void plugin(String name, String... lines) throws InvalidDescriptionException {
        String descriptor = "name: " + name + "\nversion: 1\nmain: some.Main\n" + String.join("\n", lines);
        plugins.add(new PluginEntry(Path.of(name + ".jar"), new PluginDescriptionFile(new StringReader(descriptor))));
    }

    private String order() {
        return String.join(" ", LoadOrder.of(plugins, cycles::add).stream().map(PluginEntry::name).toList());
    }

    @Test
    void dependenciesComeFirst() throws InvalidDescriptionException {
        plugin("A", "depend: [C]");
        plugin("B", "softdepend: [D, Absent]");
        plugin("C");
        plugin("D", "loadbefore: [A]");
        assertEquals("C D A B", order());
        assertEquals(List.of(), cycles);
    }

    @Test
    void unrelatedPluginsKeepTheirOrder() throws InvalidDescriptionException {
        plugin("Z");
        plugin("A");
        plugin("M");
        assertEquals("Z A M", order());
    }

    @Test
    void anotherPluginCanStandInForADependency() throws InvalidDescriptionException {
        plugin("Shop", "depend: [Economy]");
        plugin("Modern", "provides: [Economy]");
        assertEquals("Modern Shop", order());
    }

    @Test
    void optionalDependenciesGiveWayInACircle() throws InvalidDescriptionException {
        plugin("Core", "softdepend: [Addon]");
        plugin("Addon", "depend: [Core]");
        plugin("Bridge", "softdepend: [Main]");
        plugin("Extension", "depend: [Library]");
        plugin("Library", "depend: [Main]");
        plugin("Main", "softdepend: [Extension]");
        assertEquals("Core Addon Main Bridge Library Extension", order());
        assertEquals(List.of(), cycles);
    }

    @Test
    void circlesAreNamedAndDoNotDropAnybody() throws InvalidDescriptionException {
        plugin("A", "softdepend: [B]");
        plugin("B", "softdepend: [C]");
        plugin("C", "softdepend: [A]");
        assertEquals("C B A", order());
        assertEquals(List.of("A -> B -> C -> A"), cycles);
    }

    /** The sorting that looked everything up again for each pair of plugins. */
    private record Reference(List<PluginEntry> plugins, boolean forBootstrap, List<String> cycles,
            Set<PluginEntry> sorted, List<PluginEntry> path) {
        List<PluginEntry> sort() {
            plugins.forEach(this::visit);
            return List.copyOf(sorted);
        }

        private static boolean answers(PluginEntry entry, String name) {
            return entry.meta.getName().equals(name) || entry.meta.getProvidedPlugins().contains(name);
        }

        private void visit(PluginEntry plugin) {
            if (sorted.contains(plugin)) {
                return;
            }
            int seen = path.indexOf(plugin);
            if (seen >= 0) {
                cycles.add(String.join(" -> ", path.subList(seen, path.size()).stream().map(PluginEntry::name).toList())
                        + " -> " + plugin.name());
                return;
            }
            path.add(plugin);
            for (PluginEntry other : plugins) {
                boolean optional = !requires(plugin, other);
                if (other != plugin && comesFirst(other, plugin) && !(optional && leadsBack(other, new HashSet<>()))) {
                    visit(other);
                }
            }
            path.removeLast();
            sorted.add(plugin);
        }

        private boolean leadsBack(PluginEntry plugin, Set<PluginEntry> seen) {
            for (PluginEntry other : plugins) {
                if (requires(plugin, other) && (path.contains(other) || seen.add(other) && leadsBack(other, seen))) {
                    return true;
                }
            }
            return false;
        }

        private List<PaperPluginMeta.Dependency> dependencies(PaperPluginMeta paper) {
            return forBootstrap ? paper.bootstrapDependencies() : paper.serverDependencies();
        }

        private boolean requires(PluginEntry plugin, PluginEntry other) {
            PaperPluginMeta paper = plugin.paper();
            if (paper == null) {
                return plugin.meta.getPluginDependencies().stream().anyMatch(name -> answers(other, name));
            }
            return dependencies(paper).stream().anyMatch(dependency -> dependency.required()
                    && dependency.order() == PaperPluginMeta.Order.BEFORE && answers(other, dependency.name()));
        }

        private boolean comesFirst(PluginEntry other, PluginEntry plugin) {
            return names(plugin, PaperPluginMeta.Order.BEFORE).stream().anyMatch(name -> answers(other, name))
                    || names(other, PaperPluginMeta.Order.AFTER).stream().anyMatch(name -> answers(plugin, name));
        }

        private Set<String> names(PluginEntry plugin, PaperPluginMeta.Order order) {
            Set<String> names = new HashSet<>();
            PaperPluginMeta paper = plugin.paper();
            if (paper != null) {
                dependencies(paper).stream().filter(dependency -> dependency.order() == order)
                        .forEach(dependency -> names.add(dependency.name()));
            } else if (order == PaperPluginMeta.Order.AFTER) {
                names.addAll(plugin.meta.getLoadBeforePlugins());
            } else {
                names.addAll(plugin.meta.getPluginDependencies());
                names.addAll(plugin.meta.getPluginSoftDependencies());
            }
            return names;
        }
    }

    @Test
    void sortsLikeAComparisonOfAllPairs() {
        Random random = new Random(1);
        int circles = 0;
        for (int graph = 0; graph < 5000; graph++) {
            List<PluginEntry> all = RandomPlugins.of(random, 1 + random.nextInt(12));
            for (boolean forBootstrap : new boolean[] {false, true}) {
                List<String> expected = new ArrayList<>();
                List<String> found = new ArrayList<>();
                List<PluginEntry> reference = new Reference(all, forBootstrap, expected, new LinkedHashSet<>(), new ArrayList<>()).sort();
                assertEquals(reference, forBootstrap ? LoadOrder.forBootstrap(all, found::add) : LoadOrder.of(all, found::add));
                assertEquals(expected, found);
                circles += found.size();
            }
        }
        assertTrue(circles > 100, "only " + circles + " circles");
    }
}
