package gopher.conformance;

import java.lang.invoke.MethodType;
import java.lang.reflect.AccessibleObject;
import java.lang.reflect.Constructor;
import java.lang.reflect.Executable;
import java.lang.reflect.Field;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

/** Access by name to the game, whose classes exist only at run time. */
final class Reflect {
    private record Key(Class<?> owner, String name, int arguments) {
    }

    private static final Map<Key, List<Method>> METHODS = new ConcurrentHashMap<>();

    private Reflect() {
    }

    static Class<?> game(String name) {
        return external("net.minecraft." + name);
    }

    /** A class of the game or of its libraries. */
    static Class<?> external(String name) {
        try {
            return Class.forName(name);
        } catch (ClassNotFoundException e) {
            throw new IllegalStateException("the jars have no class " + name, e);
        }
    }

    static Object call(Object target, String name, Object... arguments) {
        return dispatch(target.getClass(), target, name, arguments);
    }

    static Object callStatic(Class<?> owner, String name, Object... arguments) {
        return dispatch(owner, null, name, arguments);
    }

    private static Object dispatch(Class<?> owner, Object target, String name, Object[] arguments) {
        for (Method method : METHODS.computeIfAbsent(new Key(owner, name, arguments.length), Reflect::find)) {
            if (Modifier.isStatic(method.getModifiers()) == (target == null) && accepts(method, arguments)) {
                return run(() -> method.invoke(target, arguments));
            }
        }
        throw new IllegalStateException("no method " + owner.getName() + "." + name + "/" + arguments.length);
    }

    static boolean has(Object target, String name) {
        return !METHODS.computeIfAbsent(new Key(target.getClass(), name, 0), Reflect::find).isEmpty();
    }

    private static List<Method> find(Key key) {
        List<Method> found = new ArrayList<>();
        collect(key.owner, key, found);
        return found;
    }

    private static void collect(Class<?> type, Key key, List<Method> found) {
        if (type == null) {
            return;
        }
        for (Method method : type.getDeclaredMethods()) {
            if (method.getName().equals(key.name) && method.getParameterCount() == key.arguments && !method.isBridge()) {
                open(method);
                found.add(method);
            }
        }
        collect(type.getSuperclass(), key, found);
        for (Class<?> parent : type.getInterfaces()) {
            collect(parent, key, found);
        }
    }

    static Object construct(Class<?> type, Object... arguments) {
        for (Constructor<?> constructor : type.getDeclaredConstructors()) {
            if (constructor.getParameterCount() == arguments.length && accepts(constructor, arguments)) {
                open(constructor);
                return run(() -> constructor.newInstance(arguments));
            }
        }
        throw new IllegalStateException("no constructor " + type.getName() + "/" + arguments.length);
    }

    static Object constant(Class<?> owner, String name) {
        return run(() -> {
            Field field = owner.getDeclaredField(name);
            open(field);
            return field.get(null);
        });
    }

    /** Null when the class has no such field. */
    static Object get(Object target, String name) {
        for (Class<?> type = target.getClass(); type != null; type = type.getSuperclass()) {
            for (Field field : type.getDeclaredFields()) {
                if (field.getName().equals(name)) {
                    return read(field, target);
                }
            }
        }
        return null;
    }

    static Object read(Field field, Object target) {
        open(field);
        return run(() -> field.get(target));
    }

    private static void open(AccessibleObject member) {
        member.setAccessible(true);
    }

    private static boolean accepts(Executable member, Object[] arguments) {
        Class<?>[] parameters = member.getParameterTypes();
        for (int i = 0; i < parameters.length; i++) {
            if (!MethodType.methodType(parameters[i]).wrap().returnType().isInstance(arguments[i])) {
                return false;
            }
        }
        return true;
    }

    private interface Action {
        Object run() throws ReflectiveOperationException;
    }

    private static Object run(Action action) {
        try {
            return action.run();
        } catch (InvocationTargetException e) {
            throw sneak(e.getCause());
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    @SuppressWarnings("unchecked")
    private static <T extends Throwable> RuntimeException sneak(Throwable cause) throws T {
        throw (T) cause;
    }
}
