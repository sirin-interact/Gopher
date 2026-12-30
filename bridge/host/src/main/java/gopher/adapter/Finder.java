package gopher.adapter;

import java.io.InputStream;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;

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
            return Class.forName(name.startsWith("org.") || name.startsWith("com.") ? name : root + name, false, loader);
        } catch (ClassNotFoundException e) {
            throw new IllegalStateException("there is no class " + e.getMessage(), e);
        }
    }

    boolean has(String name) {
        return loader.getResource((root + name).replace('.', '/') + ".class") != null;
    }

    /** Null if there is no such file. */
    InputStream file(String name) {
        return loader.getResourceAsStream(root.replace('.', '/') + name);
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

    /** Also what is meant for classes below only. */
    MethodHandle hidden(Class<?> owner, String name, Class<?>... parameters) {
        for (Class<?> type = owner; type != null; type = type.getSuperclass()) {
            try {
                Method method = type.isInterface() ? type.getMethod(name, parameters) : type.getDeclaredMethod(name, parameters);
                return open(MethodHandles.privateLookupIn(method.getDeclaringClass(), MethodHandles.lookup()).unreflect(method));
            } catch (NoSuchMethodException e) {
                continue;
            } catch (IllegalAccessException e) {
                throw new IllegalStateException(e);
            }
        }
        throw new IllegalStateException("there is no method " + owner.getName() + "." + name);
    }

    MethodHandle field(Class<?> owner, String name) {
        for (Class<?> type = owner; type != null; type = type.getSuperclass()) {
            try {
                return open(MethodHandles.privateLookupIn(type, MethodHandles.lookup()).unreflectGetter(type.getDeclaredField(name)));
            } catch (NoSuchFieldException e) {
                continue;
            } catch (IllegalAccessException e) {
                throw new IllegalStateException(e);
            }
        }
        throw new IllegalStateException("there is no field " + owner.getName() + "." + name);
    }

    static MethodHandle open(MethodHandle handle) {
        MethodType type = handle.type();
        MethodType opened = type.changeReturnType(opened(type.returnType()));
        for (int i = 0; i < type.parameterCount(); i++) {
            opened = opened.changeParameterType(i, opened(type.parameterType(i)));
        }
        return handle.asType(opened);
    }

    private static Class<?> opened(Class<?> type) {
        if (type.isArray()) {
            return opened(type.getComponentType()) == type.getComponentType() ? type : Object.class;
        }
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
