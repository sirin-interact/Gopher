package gopher.plugin;

import io.papermc.paper.plugin.configuration.PluginMeta;
import io.papermc.paper.plugin.provider.classloader.ClassLoaderAccess;
import io.papermc.paper.plugin.provider.classloader.ConfiguredPluginClassLoader;
import io.papermc.paper.plugin.provider.classloader.PaperClassLoaderStorage;
import io.papermc.paper.plugin.provider.classloader.PluginClassLoaderGroup;
import java.io.IOException;
import java.util.List;
import java.util.Set;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.function.Predicate;
import org.bukkit.plugin.java.PluginClassLoader;

/** Lets plugins see each other's classes, as far as their descriptors allow it. */
public final class ClassLoaders implements PaperClassLoaderStorage {
    public static final String SERVICE = "io.papermc.paper.plugin.provider.classloader.PaperClassLoaderStorage";
    private static final ClassLoaderAccess EVERYTHING = other -> true;

    private final List<ConfiguredPluginClassLoader> members = new CopyOnWriteArrayList<>();

    /** Shows a plugin those that it wants to use, and what they depend on, because their methods take and return classes of it. */
    public record Named(List<String> used) implements ClassLoaderAccess {
        @Override
        public boolean canAccess(ConfiguredPluginClassLoader other) {
            return now().test(other);
        }

        /** For many at once, because it takes a while to find out who depends on whom. */
        Predicate<ConfiguredPluginClassLoader> now() {
            Set<String> names = PluginHost.current().namesFrom(used);
            return other -> PluginTable.isNamed(names, other.getConfiguration());
        }
    }

    /** All groups share one list of members, each with its own rule. */
    public record Group(ClassLoaderAccess access, List<ConfiguredPluginClassLoader> members)
            implements PluginClassLoaderGroup {
        @Override
        public ClassLoaderAccess getAccess() {
            return access;
        }

        @Override
        public Class<?> getClassByName(String name, boolean resolve, ConfiguredPluginClassLoader requester) {
            Set<String> needed = PluginHost.current().neededBy(requester.getConfiguration());
            Predicate<ConfiguredPluginClassLoader> visible = access instanceof Named named ? named.now() : access::canAccess;
            Class<?> found = search(name, resolve, requester, visible, needed, true);
            return found == null ? search(name, resolve, requester, visible, needed, false) : found;
        }

        /** Declared dependencies come first, and only their libraries can be seen. Members never ask their groups. */
        private Class<?> search(String name, boolean resolve, ConfiguredPluginClassLoader requester,
                Predicate<ConfiguredPluginClassLoader> visible, Set<String> needed, boolean dependencies) {
            for (ConfiguredPluginClassLoader member : members) {
                if (member == requester || !visible.test(member)
                        || dependencies != PluginTable.isNamed(needed, member.getConfiguration())) {
                    continue;
                }
                try {
                    return member.loadClass(name, resolve, false, dependencies);
                } catch (ClassNotFoundException e) {
                    continue;
                }
            }
            return null;
        }

        @Override
        public void add(ConfiguredPluginClassLoader loader) {
            members.add(loader);
        }

        @Override
        public void remove(ConfiguredPluginClassLoader loader) {
            members.remove(loader);
        }
    }

    /** Forgets the loader of a plugin and releases its files. A constructor that fails leaves its loader behind. */
    static void close(PluginMeta plugin) throws IOException {
        List<ConfiguredPluginClassLoader> members = ((ClassLoaders) PaperClassLoaderStorage.instance()).members;
        for (ConfiguredPluginClassLoader member : members) {
            if (member.getConfiguration() == plugin) {
                members.remove(member);
                member.close();
            }
        }
    }

    /** Not in the API, but plugins look for it by this name to load the classes of all others. */
    public PluginClassLoaderGroup getGlobalGroup() {
        return new Group(EVERYTHING, members);
    }

    @Override
    public PluginClassLoaderGroup registerSpigotGroup(PluginClassLoader loader) {
        return registerOpenGroup(loader);
    }

    @Override
    public PluginClassLoaderGroup registerOpenGroup(ConfiguredPluginClassLoader loader) {
        return registerAccessBackedGroup(loader, EVERYTHING);
    }

    @Override
    public PluginClassLoaderGroup registerAccessBackedGroup(
            ConfiguredPluginClassLoader loader, ClassLoaderAccess access) {
        members.add(loader);
        return new Group(access, members);
    }

    @Override
    public void unregisterClassloader(ConfiguredPluginClassLoader loader) {
        members.remove(loader);
    }

    @Override
    public boolean registerUnsafePlugin(ConfiguredPluginClassLoader loader) {
        return !members.contains(loader) && members.add(loader);
    }
}
