package gopher.plugin;

import java.util.ArrayList;
import java.util.Collection;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.function.Consumer;

/**
 * Sorts plugins so that dependencies come first. Unrelated plugins keep the order they came in. In a circle the
 * dependencies that are optional give way.
 */
final class LoadOrder {
    /** What a plugin wants, by the names of others, and the names that it answers to itself. */
    private record Wishes(Set<String> required, Set<String> before, Set<String> after, List<String> own) {
        /** Whether this plugin is meant by one of the names. */
        boolean isAmong(Set<String> names) {
            for (String name : own) {
                if (names.contains(name)) {
                    return true;
                }
            }
            return false;
        }
    }

    private final List<PluginEntry> plugins;
    /** Every plugin is compared with every other one, so nothing is looked up in the descriptions meanwhile. */
    private final Map<PluginEntry, Wishes> wishes = new HashMap<>();
    private final Consumer<String> onCycle;
    private final Set<PluginEntry> sorted = new LinkedHashSet<>();
    private final List<PluginEntry> path = new ArrayList<>();

    private LoadOrder(Collection<PluginEntry> plugins, boolean forBootstrap, Consumer<String> onCycle) {
        this.plugins = List.copyOf(plugins);
        this.onCycle = onCycle;
        plugins.forEach(plugin -> wishes.put(plugin, wishesOf(plugin, forBootstrap)));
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
            if (other != plugin && comesFirst(other, plugin)
                    && (requires(plugin, other) || !leadsBack(other, new HashSet<>()))) {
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
        return wishes.get(other).isAmong(wishes.get(plugin).required);
    }

    private boolean comesFirst(PluginEntry other, PluginEntry plugin) {
        Wishes one = wishes.get(other);
        Wishes two = wishes.get(plugin);
        return one.isAmong(two.before) || two.isAmong(one.after);
    }

    private static Wishes wishesOf(PluginEntry plugin, boolean forBootstrap) {
        List<String> own = new ArrayList<>(plugin.meta.getProvidedPlugins());
        own.add(plugin.name());
        PaperPluginMeta paper = plugin.paper();
        if (paper == null) {
            Set<String> required = new HashSet<>(plugin.meta.getPluginDependencies());
            Set<String> before = new HashSet<>(required);
            before.addAll(plugin.meta.getPluginSoftDependencies());
            return new Wishes(required, before, new HashSet<>(plugin.meta.getLoadBeforePlugins()), own);
        }
        Wishes wishes = new Wishes(new HashSet<>(), new HashSet<>(), new HashSet<>(), own);
        for (PaperPluginMeta.Dependency dependency : forBootstrap ? paper.bootstrapDependencies() : paper.serverDependencies()) {
            switch (dependency.order()) {
                case BEFORE -> {
                    wishes.before.add(dependency.name());
                    if (dependency.required()) {
                        wishes.required.add(dependency.name());
                    }
                }
                case AFTER -> wishes.after.add(dependency.name());
                case OMIT -> { }
            }
        }
        return wishes;
    }
}
