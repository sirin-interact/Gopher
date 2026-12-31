package gopher.relink;

import java.io.IOException;
import java.io.InputStream;
import java.lang.classfile.ClassHierarchyResolver;
import java.net.JarURLConnection;
import java.net.URL;
import java.net.URLClassLoader;
import java.net.URLConnection;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.jar.JarFile;

/**
 * Loads the libraries that plugins only name, or fetch themselves and add to their own class loader. Those that look for something of
 * the game find it like the plugins themselves.
 */
public class LibraryClasses extends ModuleLoader {
    static {
        registerAsParallelCapable();
    }

    private final boolean hasInternals;
    /** Those that stay open, because there may be thousands of classes in one of them. */
    private final Set<JarFile> open = ConcurrentHashMap.newKeySet();

    public LibraryClasses(String name, URL[] files, ClassLoader parent) {
        super(name, files, parent);
        hasInternals = Relinker.hasInternals(parent);
    }

    /** What the API makes its own such loaders with. */
    public static URLClassLoader of(URL[] files, ClassLoader parent) {
        return new LibraryClasses(null, files, parent);
    }

    @Override
    protected boolean concerns(String name) {
        return hasInternals || Relinker.hasArguments(name);
    }

    @Override
    protected byte[] adapt(byte[] classFile, ClassHierarchyResolver hierarchy) {
        return Relinker.ofLibrary(hasInternals ? super.adapt(classFile, hierarchy) : classFile, hasInternals, hierarchy);
    }

    @Override
    protected InputStream read(URL file) throws IOException {
        URLConnection connection = file.openConnection();
        InputStream in = connection.getInputStream();
        if (connection instanceof JarURLConnection jar) {
            open.add(jar.getJarFile());
        }
        return in;
    }

    @Override
    public void close() throws IOException {
        super.close();
        for (JarFile jar : open) {
            jar.close();
        }
    }
}
