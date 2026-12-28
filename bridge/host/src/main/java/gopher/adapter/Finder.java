package gopher.adapter;

import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.reflect.InvocationTargetException;

/** Finds what a plugin has under a name. In the handles its own types are Object, so that our code can call them exactly. */
final class Finder {
    private final ClassLoader loader;
    private final String root;

    Finder(ClassLoader loader, String root) {
        this.loader = loader;
        this.root = root;
    }

    Class<?> type(String name) {
        try {
            return Class.forName(name.startsWith("org.") ? name : root + name, false, loader);
        } catch (ClassNotFoundException e) {
            throw new IllegalStateException("there is no class " + e.getMessage(), e);
        }
    }

    MethodHandle method(String owner, String name, Class<?>... parameters) {
        try {
            return open(MethodHandles.publicLookup().unreflect(type(owner).getMethod(name, parameters)));
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException("there is no method " + owner + "." + name, e);
        }
    }

    MethodHandle constructor(String owner, Class<?>... parameters) {
        try {
            return open(MethodHandles.publicLookup().unreflectConstructor(type(owner).getConstructor(parameters)));
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException("there is no constructor of " + owner, e);
        }
    }

    Object constant(String owner, String name) {
        try {
            return type(owner).getField(name).get(null);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException("there is no field " + owner + "." + name, e);
        }
    }

    private MethodHandle open(MethodHandle handle) {
        MethodType type = handle.type();
        MethodType opened = type.changeReturnType(opened(type.returnType()));
        for (int i = 0; i < type.parameterCount(); i++) {
            opened = opened.changeParameterType(i, opened(type.parameterType(i)));
        }
        return handle.asType(opened);
    }

    private static Class<?> opened(Class<?> type) {
        return type.isPrimitive() || type.getName().startsWith("java.") || type.getName().startsWith("org.bukkit.") ? type : Object.class;
    }

    /** Passes on what a method of the plugin has thrown. */
    static RuntimeException failure(Throwable thrown) {
        Throwable cause = thrown instanceof InvocationTargetException wrapped ? wrapped.getCause() : thrown;
        if (cause instanceof Error error) {
            throw error;
        }
        return cause instanceof RuntimeException e ? e : new IllegalStateException(cause);
    }
}
