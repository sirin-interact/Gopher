package gopher.plugin;

import com.destroystokyo.paper.utils.PaperPluginLogger;
import gopher.relink.Relinker;
import io.papermc.paper.plugin.configuration.PluginMeta;
import io.papermc.paper.plugin.entrypoint.classloader.PaperPluginClassLoader;
import io.papermc.paper.plugin.provider.classloader.PaperClassLoaderStorage;
import io.papermc.paper.plugin.provider.classloader.PluginClassLoaderGroup;
import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.net.MalformedURLException;
import java.net.URL;
import java.net.URLClassLoader;
import java.nio.file.Path;
import java.security.CodeSource;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Enumeration;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.jar.Manifest;
import java.util.zip.ZipFile;
import org.bukkit.Bukkit;
import org.bukkit.plugin.PluginDescriptionFile;
import org.bukkit.plugin.java.JavaPlugin;

/** Class loader of a plugin with a paper-plugin.yml. The one in the API only takes a plugin.yml. */
public final class PaperPluginLoader extends PaperPluginClassLoader {
    static {
        registerAsParallelCapable();
    }

    private final PaperPluginMeta meta;
    private final File dataFolder;
    private final Path file;
    private final JarFile jar;
    private final Manifest manifest;
    private final URL location;
    private final Relinker relinker;
    private final PluginClassLoaderGroup group;
    /** The same as above. Plugins that fetch libraries themselves look for it in the class that they see. */
    private final URLClassLoader libraryLoader = super.libraryLoader;
    private JavaPlugin plugin;

    PaperPluginLoader(PaperPluginMeta meta, Path file, File dataFolder, List<Path> libraryFiles, Relinker relinker,
            ClassLoader parent) throws IOException {
        super(meta.getName(), file.toUri().toURL(), urls(libraryFiles), parent);
        this.meta = meta;
        this.file = file;
        this.dataFolder = dataFolder;
        this.relinker = relinker;
        location = file.toUri().toURL();
        jar = new JarFile(file.toFile(), true, ZipFile.OPEN_READ, Runtime.version());
        manifest = jar.getManifest();
        PaperClassLoaderStorage storage = PaperClassLoaderStorage.instance();
        group = meta.hasOpenClassLoader()
                ? storage.registerOpenGroup(this)
                : storage.registerAccessBackedGroup(this, new ClassLoaders.Named(usedBy(meta)));
    }

    private static URL[] urls(List<Path> files) throws MalformedURLException {
        List<URL> urls = new ArrayList<>();
        for (Path file : files) {
            urls.add(file.toUri().toURL());
        }
        return urls.toArray(URL[]::new);
    }

    /** Plugins may add some at any time. */
    private boolean hasLibraries() {
        return libraryLoader.getURLs().length > 0;
    }

    private static List<String> usedBy(PaperPluginMeta meta) {
        return meta.serverDependencies().stream().filter(PaperPluginMeta.Dependency::joinsClasspath)
                .map(PaperPluginMeta.Dependency::name).toList();
    }

    @Override
    protected Class<?> loadClass(String name, boolean resolve) throws ClassNotFoundException {
        return loadClass(name, resolve, true, true);
    }

    /** Other plugins ask without the global classes. They get only what is in the jar, because the server may hide something from them. */
    @Override
    public Class<?> loadClass(String name, boolean resolve, boolean checkGlobal, boolean checkLibraries)
            throws ClassNotFoundException {
        try {
            return own(super.loadClass(name, resolve), checkGlobal, this);
        } catch (ClassNotFoundException notHere) {
            if (checkLibraries && hasLibraries()) {
                try {
                    return own(libraryLoader.loadClass(name), checkGlobal, libraryLoader);
                } catch (ClassNotFoundException notThereEither) {
                    notHere.addSuppressed(notThereEither);
                }
            }
            Class<?> shared = checkGlobal ? group.getClassByName(name, resolve, this) : null;
            if (shared == null) {
                throw notHere;
            }
            return shared;
        }
    }

    private static Class<?> own(Class<?> found, boolean all, ClassLoader loader) throws ClassNotFoundException {
        if (!all && found.getClassLoader() != loader) {
            throw new ClassNotFoundException(found.getName());
        }
        return found;
    }

    @Override
    protected Class<?> findClass(String name) throws ClassNotFoundException {
        if (name.startsWith("org.bukkit.") || name.startsWith("net.minecraft.")) {
            throw new ClassNotFoundException(name);
        }
        String path = name.replace('.', '/') + ".class";
        JarEntry entry = jar.getJarEntry(path);
        if (entry == null) {
            if (getURLs().length > 1) { // some plugins add jars to it
                return super.findClass(name);
            }
            throw new ClassNotFoundException(name);
        }
        byte[] classFile;
        try (InputStream in = jar.getInputStream(entry)) {
            classFile = relinker.process(path, in.readAllBytes());
        } catch (IOException e) {
            throw new ClassNotFoundException(name, e);
        }
        definePackageOf(name);
        return defineClass(name, classFile, 0, classFile.length, new CodeSource(location, entry.getCodeSigners()));
    }

    private void definePackageOf(String className) {
        int dot = className.lastIndexOf('.');
        if (dot < 0 || getDefinedPackage(className.substring(0, dot)) != null) {
            return;
        }
        String name = className.substring(0, dot);
        try {
            if (manifest == null) {
                definePackage(name, null, null, null, null, null, null, null);
            } else {
                definePackage(name, manifest, location);
            }
        } catch (IllegalArgumentException definedMeanwhile) {
            assert getDefinedPackage(name) != null;
        }
    }

    @Override
    public URL getResource(String name) {
        URL own = findResource(name);
        return own == null && hasLibraries() ? libraryLoader.getResource(name) : own;
    }

    @Override
    public Enumeration<URL> getResources(String name) throws IOException {
        List<URL> all = Collections.list(findResources(name));
        if (hasLibraries()) {
            all.addAll(Collections.list(libraryLoader.getResources(name)));
        }
        return Collections.enumeration(all);
    }

    @Override
    public PluginMeta getConfiguration() {
        return meta;
    }

    @Override
    public JavaPlugin getPlugin() {
        return plugin;
    }

    @Override
    public PluginClassLoaderGroup getGroup() {
        return group;
    }

    /** Called by the constructor of JavaPlugin. Unlike older ones, plugins of this kind may make another object of their class. */
    @Override
    public synchronized void init(JavaPlugin instance) {
        plugin = instance;
        instance.init(Bukkit.getServer(), description(), dataFolder, file.toFile(), this, meta,
                PaperPluginLogger.getLogger(meta));
    }

    /** The older form, for plugins that still ask for it. */
    private PluginDescriptionFile description() {
        return new PluginDescriptionFile(meta.getName(), meta.getName(), meta.getProvidedPlugins(), meta.getMainClass(),
                null, meta.getPluginDependencies(), meta.getPluginSoftDependencies(), meta.getLoadBeforePlugins(),
                meta.getVersion(), Map.of(), meta.getDescription(), meta.getAuthors(), meta.getContributors(),
                meta.getWebsite(), meta.getLoggerPrefix(), meta.getLoadOrder(), meta.getPermissions(),
                meta.getPermissionDefault(), Set.of(), meta.getAPIVersion(), List.of());
    }

    @Override
    public void close() throws IOException {
        PaperClassLoaderStorage.instance().unregisterClassloader(this);
        try (jar; libraryLoader) {
            super.close();
        }
    }

    @Override
    public String toString() {
        return "PaperPluginLoader{" + meta.getName() + "}";
    }
}
