package gopher.plugin;

import java.lang.classfile.ClassFile;
import java.lang.constant.ClassDesc;

/**
 * The loader of the API for a plugin that does well without server internals. It does not see those that other plugins have
 * asked for, because it would take another way with them that nobody has tried.
 */
final class Blinkers extends ClassLoader {
    private static final String INTERNALS = "net.minecraft.";
    private static final String SERVER = "net.minecraft.server.MinecraftServer";

    private final boolean trace;

    /** With a trace, the plugin finds the class of the server, which is empty. */
    Blinkers(ClassLoader parent, boolean trace) {
        super(parent);
        this.trace = trace;
    }

    @Override
    protected Class<?> loadClass(String name, boolean resolve) throws ClassNotFoundException {
        if (trace && name.equals(SERVER)) {
            return server();
        }
        if (name.startsWith(INTERNALS)) {
            throw new ClassNotFoundException(name);
        }
        return super.loadClass(name, resolve);
    }

    private synchronized Class<?> server() {
        Class<?> known = findLoadedClass(SERVER);
        if (known != null) {
            return known;
        }
        byte[] empty = ClassFile.of().build(ClassDesc.of(SERVER), builder -> builder.withFlags(ClassFile.ACC_PUBLIC | ClassFile.ACC_ABSTRACT));
        return defineClass(SERVER, empty, 0, empty.length);
    }
}
