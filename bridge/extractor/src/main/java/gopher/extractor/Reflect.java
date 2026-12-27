package gopher.extractor;

import java.lang.invoke.MethodType;
import java.lang.reflect.Array;
import java.lang.reflect.Constructor;
import java.lang.reflect.Field;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.lang.reflect.Proxy;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;

/** Access by name to classes that exist only at run time. */
final class Reflect {
    static final String GAME = "net.minecraft.";

    private static final Map<String, String> RENAMED = Map.ofEntries(
        Map.entry("DirtPathBlock", "PathBlock"),
        Map.entry("EnderMan", "Enderman"),
        Map.entry("FarmBlock", "FarmlandBlock"),
        Map.entry("FungusBlock", "NetherFungusBlock"),
        Map.entry("InstantenousMobEffect", "InstantaneousMobEffect"),
        Map.entry("PlaceOnWaterBlockItem", "PlaceOnFluidBlockItem"),
        Map.entry("RedStoneWireBlock", "RedstoneWireBlock"),
        Map.entry("RootsBlock", "NetherRootsBlock"),
        Map.entry("SnowyDirtBlock", "SnowyBlock"),
        Map.entry("SpreadingSnowyDirtBlock", "SpreadingSnowyBlock"),
        Map.entry("WaterlilyBlock", "LilyPadBlock"));

    /** The running version has no such class or member. */
    static final class Missing extends RuntimeException {
        Missing(String what) {
            super("missing " + what);
        }
    }

    private record MethodKey(Class<?> owner, String name, int arguments, boolean isStatic) {
    }

    private record FieldKey(Class<?> owner, String name) {
    }

    private static final Map<MethodKey, List<Method>> METHODS = new HashMap<>();
    private static final Map<FieldKey, Field> FIELDS = new HashMap<>();

    private Reflect() {
    }

    static Class<?> external(String name) {
        try {
            return Class.forName(name);
        } catch (ClassNotFoundException e) {
            throw new Missing("class " + name);
        }
    }

    static Class<?> game(String name) {
        return external(GAME + name);
    }

    static Class<?> gameOrNull(String name) {
        try {
            return game(name);
        } catch (Missing e) {
            return null;
        }
    }

    static List<Method> methods(Class<?> owner, String name, int arguments, boolean isStatic) {
        return METHODS.computeIfAbsent(new MethodKey(owner, name, arguments, isStatic), key -> {
            List<Method> found = new ArrayList<>();
            collect(owner, key, found, new HashSet<>());
            found.forEach(m -> m.setAccessible(true));
            return found;
        });
    }

    private static void collect(Class<?> type, MethodKey key, List<Method> found, Set<Class<?>> seen) {
        if (type == null || !seen.add(type)) {
            return;
        }
        for (Method m : type.getDeclaredMethods()) {
            if (m.getName().equals(key.name) && m.getParameterCount() == key.arguments && isStatic(m.getModifiers()) == key.isStatic && !m.isBridge()) {
                found.add(m);
            }
        }
        collect(type.getSuperclass(), key, found, seen);
        for (Class<?> parent : type.getInterfaces()) {
            collect(parent, key, found, seen);
        }
    }

    static boolean isStatic(int modifiers) {
        return Modifier.isStatic(modifiers);
    }

    static boolean hasMethod(Class<?> owner, String name, int arguments) {
        return !methods(owner, name, arguments, false).isEmpty();
    }

    private static boolean accepts(Class<?>[] parameters, Object[] arguments) {
        for (int i = 0; i < parameters.length; i++) {
            Class<?> parameter = parameters[i];
            if (arguments[i] == null) {
                if (parameter.isPrimitive()) {
                    return false;
                }
            } else if (!MethodType.methodType(parameter).wrap().returnType().isInstance(arguments[i])) {
                return false;
            }
        }
        return true;
    }

    static Object invoke(Method method, Object target, Object... arguments) {
        try {
            return method.invoke(target, arguments);
        } catch (InvocationTargetException e) {
            throw rethrow(e.getCause());
        } catch (IllegalAccessException e) {
            throw new IllegalStateException(e);
        }
    }

    @SuppressWarnings("unchecked")
    static <T extends Throwable> RuntimeException rethrow(Throwable cause) throws T {
        throw (T) cause;
    }

    static Object call(Object target, String name, Object... arguments) {
        return dispatch(target.getClass(), target, name, arguments);
    }

    static Object callStatic(Class<?> owner, String name, Object... arguments) {
        return dispatch(owner, null, name, arguments);
    }

    private static Object dispatch(Class<?> owner, Object target, String name, Object... arguments) {
        for (Method m : methods(owner, name, arguments.length, target == null)) {
            if (accepts(m.getParameterTypes(), arguments)) {
                return invoke(m, target, arguments);
            }
        }
        throw new Missing("method " + owner.getName() + "." + name + "/" + arguments.length);
    }

    /** Calls an accessor that was renamed between versions. */
    static Object callRenamed(Object target, List<String> names) {
        for (String name : names) {
            if (hasMethod(target.getClass(), name, 0)) {
                return call(target, name);
            }
        }
        throw new Missing("method " + target.getClass().getName() + "." + String.join("|", names));
    }

    static Field field(Class<?> owner, String name) {
        Field found = FIELDS.computeIfAbsent(new FieldKey(owner, name), key -> {
            for (Class<?> type = owner; type != null; type = type.getSuperclass()) {
                for (Field f : type.getDeclaredFields()) {
                    if (f.getName().equals(name)) {
                        f.setAccessible(true);
                        return f;
                    }
                }
            }
            return null;
        });
        if (found == null) {
            throw new Missing("field " + owner.getName() + "." + name);
        }
        return found;
    }

    static boolean hasField(Class<?> owner, String name) {
        try {
            field(owner, name);
            return true;
        } catch (Missing e) {
            return false;
        }
    }

    static Object read(Field field, Object target) {
        try {
            field.setAccessible(true);
            return field.get(target);
        } catch (IllegalAccessException e) {
            throw new IllegalStateException(e);
        }
    }

    static Object get(Object target, String field) {
        return read(field(target.getClass(), field), target);
    }

    static Object getStatic(Class<?> owner, String field) {
        return read(field(owner, field), null);
    }

    static void set(Object target, String field, Object value) {
        try {
            field(target.getClass(), field).set(target, value);
        } catch (IllegalAccessException e) {
            throw new IllegalStateException(e);
        }
    }

    static Object construct(Class<?> type, Object... arguments) {
        for (Constructor<?> c : type.getDeclaredConstructors()) {
            if (c.getParameterCount() != arguments.length || !accepts(c.getParameterTypes(), arguments)) {
                continue;
            }
            try {
                c.setAccessible(true);
                return c.newInstance(arguments);
            } catch (InvocationTargetException e) {
                throw rethrow(e.getCause());
            } catch (ReflectiveOperationException e) {
                throw new IllegalStateException(e);
            }
        }
        throw new Missing("constructor " + type.getName() + "/" + arguments.length);
    }

    /** Creates an object without running any of its constructors, the way deserialisation does. */
    static Object allocate(Class<?> type) {
        try {
            Object factory = callStatic(external("sun.reflect.ReflectionFactory"), "getReflectionFactory");
            Object constructor = call(factory, "newConstructorForSerialization", type, Object.class.getDeclaredConstructor());
            return ((Constructor<?>) constructor).newInstance();
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    /** Implements an interface with fixed answers by method name and zero values for everything else. */
    static Object stub(Class<?> type, Map<String, Object> answers) {
        return Proxy.newProxyInstance(type.getClassLoader(), new Class<?>[]{type}, (proxy, method, arguments) -> {
            if (answers.containsKey(method.getName())) {
                return answers.get(method.getName());
            }
            Class<?> result = method.getReturnType();
            return result.isPrimitive() && result != void.class ? Array.get(Array.newInstance(result, 1), 0) : null;
        });
    }

    static Object[] constants(Class<?> enumType) {
        return enumType.getEnumConstants();
    }

    static Object constant(Class<?> enumType, String name) {
        for (Object c : constants(enumType)) {
            if (((Enum<?>) c).name().equals(name)) {
                return c;
            }
        }
        throw new Missing("constant " + enumType.getName() + "." + name);
    }

    static int ordinal(Object constant) {
        return ((Enum<?>) constant).ordinal();
    }

    static String simpleName(Class<?> type) {
        String name = type.getName();
        return name.substring(name.lastIndexOf('.') + 1);
    }

    /** The name a class has in the newest supported version. */
    static String currentName(Class<?> type) {
        String name = simpleName(type);
        return RENAMED.getOrDefault(name, name);
    }

    /** Current names from the class up to and including {@code last}. */
    static List<String> hierarchy(Class<?> type, Class<?> last) {
        List<String> names = new ArrayList<>();
        for (Class<?> c = type; c != null && c != Object.class; c = c.getSuperclass()) {
            names.add(currentName(c));
            if (c == last) {
                break;
            }
        }
        return names;
    }

    static boolean asBool(Object value) {
        return (Boolean) value;
    }

    static int asInt(Object value) {
        return ((Number) value).intValue();
    }

    static float asFloat(Object value) {
        return ((Number) value).floatValue();
    }

    static double asDouble(Object value) {
        return ((Number) value).doubleValue();
    }
}
