package gopher.plugin;

import com.destroystokyo.paper.utils.PaperPluginLogger;
import gopher.relink.Relinker;
import io.papermc.paper.plugin.configuration.PluginMeta;
import io.papermc.paper.plugin.provider.classloader.ConfiguredPluginClassLoader;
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
public final class PaperPluginLoader extends URLClassLoader implements ConfiguredPluginClassLoader {
    static {
        registerAsParallelCapable();
    }

    private final PaperPluginMeta meta;
    private final File dataFolder;
    private final Path file;
    private final JarFile jar;
    private final Manifest manifest;
    private final URL location;
    private final URLClassLoader libraries;
    private final Relinker relinker;
    private final PluginClassLoaderGroup group;
    private JavaPlugin plugin;

    PaperPluginLoader(PaperPluginMeta meta, Path file, File dataFolder, List<Path> libraryFiles, Relinker relinker,
            ClassLoader parent) throws IOException {
        super(meta.getName(), new URL[] {file.toUri().toURL()}, parent);
        this.meta = meta;
        this.file = file;
        this.dataFolder = dataFolder;
        this.relinker = relinker;
        location = file.toUri().toURL();
        jar = new JarFile(file.toFile(), true, ZipFile.OPEN_READ, Runtime.version());
        manifest = jar.getManifest();
        libraries = libraryFiles.isEmpty() ? null
                : new URLClassLoader(meta.getName() + "-libraries", urls(libraryFiles), parent);
        PaperClassLoaderStorage storage = PaperClassLoaderStorage.instance();
        group = meta.hasOpenClassLoader()
                ? storage.registerOpenGroup(this)
                : storage.registerAccessBackedGroup(this, this::mayUse);
    }

    private static URL[] urls(List<Path> files) throws MalformedURLException {
        List<URL> urls = new ArrayList<>();
        for (Path file : files) {
            urls.add(file.toUri().toURL());
        }
        return urls.toArray(URL[]::new);
    }

    private boolean mayUse(ConfiguredPluginClassLoader other) {
        PluginMeta target = other.getConfiguration();
        for (PaperPluginMeta.Dependency dependency : meta.serverDependencies()) {
            boolean named = target.getName().equals(dependency.name())
                    || target.getProvidedPlugins().contains(dependency.name());
            if (named && dependency.joinsClasspath()) {
                return true;
            }
        }
        return false;
    }

    @Override
    protected Class<?> loadClass(String name, boolean resolve) throws ClassNotFoundException {
        return loadClass(name, resolve, true, true);
    }

    @Override
    public Class<?> loadClass(String name, boolean resolve, boolean checkGlobal, boolean checkLibraries)
            throws ClassNotFoundException {
        try {
            return super.loadClass(name, resolve);
        } catch (ClassNotFoundException notHere) {
            if (checkLibraries && libraries != null) {
                try {
                    return libraries.loadClass(name);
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

    @Override
    protected Class<?> findClass(String name) throws ClassNotFoundException {
        if (name.startsWith("org.bukkit.") || name.startsWith("net.minecraft.")) {
            throw new ClassNotFoundException(name);
        }
        String path = name.replace('.', '/') + ".class";
        JarEntry entry = jar.getJarEntry(path);
        if (entry == null) {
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
        return own == null && libraries != null ? libraries.getResource(name) : own;
    }

    @Override
    public Enumeration<URL> getResources(String name) throws IOException {
        List<URL> all = Collections.list(findResources(name));
        if (libraries != null) {
            all.addAll(Collections.list(libraries.getResources(name)));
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

    /** Called by the constructor of JavaPlugin. */
    @Override
    public synchronized void init(JavaPlugin instance) {
        if (plugin != null) {
            throw new IllegalArgumentException("Plugin already initialized!");
        }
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
        try (jar; libraries) {
            super.close();
        }
    }

    @Override
    public String toString() {
        return "PaperPluginLoader{" + meta.getName() + "}";
    }
}
