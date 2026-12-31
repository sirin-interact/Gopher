package gopher.plugin;

import java.io.StringReader;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.Random;
import org.bukkit.plugin.InvalidDescriptionException;
import org.bukkit.plugin.PluginDescriptionFile;

/** Plugins that name each other at random, in circles too, by names that somebody else may stand in for or that nobody has. */
final class RandomPlugins {
    private static final int STRANGERS = 4;

    private RandomPlugins() {}

    static List<PluginEntry> of(Random random, int count) {
        List<PluginEntry> plugins = new ArrayList<>();
        for (int i = 0; i < count; i++) {
            plugins.add(random.nextInt(3) == 0 ? paper(random, count, i) : plain(random, count, i));
        }
        return plugins;
    }

    /** Also names of others that do not exist, or only because a plugin provides them. */
    static String name(Random random, int count) {
        return "P" + random.nextInt(count + STRANGERS);
    }

    private static List<String> names(Random random, int count) {
        List<String> names = new ArrayList<>();
        for (int left = random.nextInt(4) * random.nextInt(2); left > 0; left--) {
            names.add(name(random, count));
        }
        return names;
    }

    private static PluginEntry plain(Random random, int count, int i) {
        String text = "name: P" + i + "\nversion: 1\nmain: some.Main\ndepend: " + names(random, count)
                + "\nsoftdepend: " + names(random, count) + "\nloadbefore: " + names(random, count)
                + "\nprovides: " + names(random, count);
        try {
            return new PluginEntry(Path.of(i + ".jar"), new PluginDescriptionFile(new StringReader(text)));
        } catch (InvalidDescriptionException e) {
            throw new IllegalStateException(e);
        }
    }

    private static List<PaperPluginMeta.Dependency> dependencies(Random random, int count) {
        List<PaperPluginMeta.Dependency> dependencies = new ArrayList<>();
        for (String name : names(random, count)) {
            PaperPluginMeta.Order[] orders = PaperPluginMeta.Order.values();
            dependencies.add(new PaperPluginMeta.Dependency(name, orders[random.nextInt(orders.length)],
                    random.nextBoolean(), random.nextBoolean()));
        }
        return dependencies;
    }

    private static PluginEntry paper(Random random, int count, int i) {
        List<PaperPluginMeta.Dependency> server = dependencies(random, count);
        List<PaperPluginMeta.Dependency> bootstrap = dependencies(random, count);
        List<String> provided = names(random, count);
        return new PluginEntry(Path.of(i + ".jar"), new PaperPluginMeta() {
            @Override
            List<Dependency> serverDependencies() {
                return server;
            }

            @Override
            List<Dependency> bootstrapDependencies() {
                return bootstrap;
            }

            @Override
            public List<String> getPluginDependencies() {
                return server.stream().filter(Dependency::required).map(Dependency::name).toList();
            }

            @Override
            public List<String> getPluginSoftDependencies() {
                return server.stream().filter(dependency -> !dependency.required()).map(Dependency::name).toList();
            }

            @Override
            public String getName() {
                return "P" + i;
            }

            @Override
            public List<String> getProvidedPlugins() {
                return provided;
            }
        });
    }
}
