package gopher.adapter;

import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.net.URLClassLoader;
import java.util.function.Supplier;
import java.util.logging.Level;
import java.util.logging.Logger;

/**
 * Some plugins reach the inside of a server through an interface of their own and look for a class that implements it.
 * They get one of ours.
 */
public final class Adapters {
    private static final String EDITOR = "com.sk89q.worldedit.";
    private static final String EDITOR_SHAPE = "bukkit.adapter.BukkitImplAdapter";
    private static final String EDITOR_CHOICE = "worldedit.bukkit.adapter";
    private static final String EDITOR_ADAPTER = "GopherAdapter";

    private Adapters() {}

    /** Has to run after the loader of a plugin was made and before the plugin looks for its adapter. */
    public static void install(ClassLoader plugin, Logger logger) {
        String file = (EDITOR + EDITOR_SHAPE).replace('.', '/') + ".class";
        if (!(plugin instanceof URLClassLoader files) || files.findResource(file) == null) {
            return;
        }
        String chosen = System.getProperty(EDITOR_CHOICE);
        if (chosen == null) {
            try {
                installEditor(new Finder(plugin, EDITOR));
            } catch (ReflectiveOperationException | RuntimeException | LinkageError e) {
                logger.log(Level.WARNING, "This release of a world editor differs from those the server knows. It cannot change blocks", e);
            }
        } else if (chosen.endsWith('.' + EDITOR_ADAPTER)) { // the handles in Editor are constants, so it serves only one
            logger.warning("A world editor was loaded before this one, perhaps the same. This one cannot change blocks as it should until the server is restarted");
        }
    }

    private static void installEditor(Finder finder) throws ReflectiveOperationException {
        Editor.find(finder);
        Class<?> shape = finder.type(EDITOR_SHAPE);
        EditorAdapter.parts(
                maker(Shapes.implement(finder.type("internal.wna.WorldNativeAccess"), EditorAccess.class, "GopherAccess")),
                maker(Shapes.implement(finder.type("world.registry.BlockMaterial"), EditorMaterial.class, "GopherMaterial")),
                maker(Shapes.implement(finder.type("world.DataFixer"), EditorFixer.class, "GopherFixer")).get());
        System.setProperty(EDITOR_CHOICE, Shapes.implement(shape, EditorAdapter.class, EDITOR_ADAPTER).getName());
    }

    private static <T> Supplier<T> maker(Class<T> type) throws ReflectiveOperationException {
        MethodHandle constructor = MethodHandles.publicLookup().findConstructor(type, MethodType.methodType(void.class));
        return () -> {
            try {
                return type.cast(constructor.invoke());
            } catch (Throwable e) {
                throw Finder.failure(e);
            }
        };
    }
}
