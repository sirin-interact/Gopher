package gopher.plugin;

/**
 * The loader of the API for a plugin that does well without server internals. It does not see those that other plugins have
 * asked for, because it would take another way with them that nobody has tried.
 */
final class Blinkers extends ClassLoader {
    private static final String INTERNALS = "net.minecraft.";

    Blinkers(ClassLoader parent) {
        super(parent);
    }

    @Override
    protected Class<?> loadClass(String name, boolean resolve) throws ClassNotFoundException {
        if (name.startsWith(INTERNALS)) {
            throw new ClassNotFoundException(name);
        }
        return super.loadClass(name, resolve);
    }
}
