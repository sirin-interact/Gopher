package io.papermc.paper.plugin.entrypoint.classloader;

import gopher.relink.LibraryClasses;
import io.papermc.paper.plugin.provider.classloader.ConfiguredPluginClassLoader;
import java.net.URL;
import java.net.URLClassLoader;

/** Plugins that fetch their libraries themselves look for this class by its name, and add them to the loader in its field. */
public abstract class PaperPluginClassLoader extends URLClassLoader implements ConfiguredPluginClassLoader {
    static {
        registerAsParallelCapable();
    }

    protected final URLClassLoader libraryLoader;

    protected PaperPluginClassLoader(String name, URL file, URL[] libraries, ClassLoader parent) {
        super(name, new URL[] {file}, parent);
        libraryLoader = new LibraryClasses(name + "-libraries", libraries, parent);
    }
}
