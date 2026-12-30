package gopher.relink;

import java.io.IOException;
import java.io.InputStream;
import java.lang.classfile.ClassHierarchyResolver;
import java.lang.constant.ConstantDescs;
import java.net.URL;
import java.net.URLClassLoader;
import java.net.URLConnection;
import java.net.URLStreamHandlerFactory;
import java.security.CodeSigner;
import java.security.CodeSource;

/** Takes the place of the class loaders that plugins make for the part of them that fits this version. */
public class ModuleLoader extends URLClassLoader {
    static {
        registerAsParallelCapable();
    }

    /** Class loaders of plugins may hide these, and without Java's own the search for what two types share never ends. */
    private static final ClassHierarchyResolver KNOWN = ClassHierarchyResolver.defaultResolver()
            .orElse(ClassHierarchyResolver.ofResourceParsing(ModuleLoader.class.getClassLoader()));

    /** Whether its classes could call what stands in for a part of the server. Some plugins keep libraries away from everything else. */
    private volatile Boolean seesBridge;

    public ModuleLoader(URL[] files) {
        super(files);
    }

    public ModuleLoader(URL[] files, ClassLoader parent) {
        super(files, parent);
    }

    public ModuleLoader(URL[] files, ClassLoader parent, URLStreamHandlerFactory handlers) {
        super(files, parent, handlers);
    }

    public ModuleLoader(String name, URL[] files, ClassLoader parent) {
        super(name, files, parent);
    }

    public ModuleLoader(String name, URL[] files, ClassLoader parent, URLStreamHandlerFactory handlers) {
        super(name, files, parent, handlers);
    }

    private boolean seesBridge() {
        Boolean known = seesBridge;
        if (known == null) {
            ClassLoader parent = getParent();
            try {
                known = parent != null && parent.loadClass(Reflections.class.getName()) == Reflections.class;
            } catch (ClassNotFoundException e) {
                known = false;
            }
            seesBridge = known;
        }
        return known;
    }

    /** Whether anything may have to change in the class. */
    protected boolean concerns(String name) {
        return true;
    }

    protected InputStream read(URL file) throws IOException {
        URLConnection connection = file.openConnection();
        connection.setUseCaches(false); // the plugin may want to delete the jar
        return connection.getInputStream();
    }

    protected byte[] adapt(byte[] classFile, ClassHierarchyResolver hierarchy) {
        return Relinker.withHandles(classFile, hierarchy);
    }

    @Override
    protected Class<?> findClass(String name) throws ClassNotFoundException {
        if (!seesBridge() || !concerns(name)) {
            return super.findClass(name);
        }
        URL file = findResource(name.replace('.', '/') + ".class");
        if (file == null) {
            throw new ClassNotFoundException(name);
        }
        byte[] classFile;
        try (InputStream in = read(file)) {
            classFile = in.readAllBytes();
        } catch (IOException e) {
            return super.findClass(name); // the plugin has deleted the jar, which Java still has open
        }
        byte[] changed = adapt(classFile, KNOWN.orElse(ClassHierarchyResolver.ofResourceParsing(this))
                .orElse(type -> ClassHierarchyResolver.ClassHierarchyInfo.ofClass(ConstantDescs.CD_Object)));
        if (changed == classFile) {
            return super.findClass(name);
        }
        String place = name.substring(0, Math.max(name.lastIndexOf('.'), 0));
        if (getDefinedPackage(place) == null) {
            try {
                definePackage(place, null, null, null, null, null, null, null);
            } catch (IllegalArgumentException definedMeanwhile) {
                assert getDefinedPackage(place) != null;
            }
        }
        return defineClass(name, changed, 0, changed.length, new CodeSource(file, (CodeSigner[]) null));
    }
}
