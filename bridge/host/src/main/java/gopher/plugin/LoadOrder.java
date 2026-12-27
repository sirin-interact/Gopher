package gopher.plugin;

import java.util.ArrayList;
import java.util.Collection;
import java.util.HashSet;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.function.Consumer;

/**
 * Sorts plugins so that dependencies come first. Unrelated plugins keep the order they came in. In a circle the
 * dependencies that are optional give way.
 */
final class LoadOrder {
    private final List<PluginEntry> plugins;
    private final boolean forBootstrap;
    private final Consumer<String> onCycle;
    private final Set<PluginEntry> sorted = new LinkedHashSet<>();
    private final List<PluginEntry> path = new ArrayList<>();

    private LoadOrder(Collection<PluginEntry> plugins, boolean forBootstrap, Consumer<String> onCycle) {
        this.plugins = List.copyOf(plugins);
        this.forBootstrap = forBootstrap;
        this.onCycle = onCycle;
    }

    static List<PluginEntry> of(Collection<PluginEntry> plugins, Consumer<String> onCycle) {
        return new LoadOrder(plugins, false, onCycle).sort();
    }

    static List<PluginEntry> forBootstrap(Collection<PluginEntry> plugins, Consumer<String> onCycle) {
        return new LoadOrder(plugins, true, onCycle).sort();
    }

    private List<PluginEntry> sort() {
        plugins.forEach(this::visit);
        return List.copyOf(sorted);
    }

    private void visit(PluginEntry plugin) {
        if (sorted.contains(plugin)) {
            return;
        }
        int seen = path.indexOf(plugin);
        if (seen >= 0) {
            onCycle.accept(String.join(" -> ", path.subList(seen, path.size()).stream().map(PluginEntry::name).toList())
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

    /** Whether a plugin cannot do without one of those whose turn is not over yet. */
    private boolean leadsBack(PluginEntry plugin, Set<PluginEntry> seen) {
        for (PluginEntry other : plugins) {
            if (requires(plugin, other) && (path.contains(other) || seen.add(other) && leadsBack(other, seen))) {
                return true;
            }
        }
        return false;
    }

    private boolean requires(PluginEntry plugin, PluginEntry other) {
        PaperPluginMeta paper = plugin.paper();
        if (paper == null) {
            return plugin.meta.getPluginDependencies().stream().anyMatch(other::answersTo);
        }
        return dependencies(paper).stream().anyMatch(dependency -> dependency.required()
                && dependency.order() == PaperPluginMeta.Order.BEFORE && other.answersTo(dependency.name()));
    }

    private List<PaperPluginMeta.Dependency> dependencies(PaperPluginMeta paper) {
        return forBootstrap ? paper.bootstrapDependencies() : paper.serverDependencies();
    }

    private boolean comesFirst(PluginEntry other, PluginEntry plugin) {
        return names(plugin, PaperPluginMeta.Order.BEFORE).stream().anyMatch(other::answersTo)
                || names(other, PaperPluginMeta.Order.AFTER).stream().anyMatch(plugin::answersTo);
    }

    /** Names of the plugins that have to load before or after this one. */
    private Set<String> names(PluginEntry plugin, PaperPluginMeta.Order order) {
        Set<String> names = new HashSet<>();
        PaperPluginMeta paper = plugin.paper();
        if (paper != null) {
            for (PaperPluginMeta.Dependency dependency : dependencies(paper)) {
                if (dependency.order() == order) {
                    names.add(dependency.name());
                }
            }
        } else if (order == PaperPluginMeta.Order.AFTER) {
            names.addAll(plugin.meta.getLoadBeforePlugins());
        } else {
            names.addAll(plugin.meta.getPluginDependencies());
            names.addAll(plugin.meta.getPluginSoftDependencies());
        }
        return names;
    }
}
