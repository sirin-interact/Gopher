package gopher.helper;

import java.lang.invoke.MethodType;
import java.lang.reflect.Constructor;
import java.lang.reflect.Executable;
import java.lang.reflect.Field;
import java.lang.reflect.InvocationHandler;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.lang.reflect.Proxy;
import java.lang.reflect.RecordComponent;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;

/** Access by name to classes that exist only at run time. */
final class Reflect {
    /** The running version has no such class or member. */
    static final class Missing extends RuntimeException {
        Missing(String what) {
            super("missing " + what);
        }
    }

    /** Answers the abstract methods of an interface. */
    interface Answer {
        Object to(Object[] arguments);
    }

    private record MethodKey(Class<?> owner, String name, int arguments, boolean isStatic) {
    }

    private record FieldKey(Class<?> owner, String name) {
    }

    /** A method or a constructor with the types that its arguments have to be of. */
    private static final class Candidate<T extends Executable> {
        private final T member;
        private final Class<?>[] parameters;
        private final Class<?>[] boxed;

        Candidate(T member) {
            this.member = member;
            parameters = member.getParameterTypes();
            boxed = MethodType.methodType(void.class, parameters).wrap().parameterArray();
        }

        /** Whether it takes these arguments, of which there are as many as it has parameters. */
        boolean accepts(Object[] arguments) {
            for (int i = 0; i < parameters.length; i++) {
                if (arguments[i] == null ? parameters[i].isPrimitive() : !boxed[i].isInstance(arguments[i])) {
                    return false;
                }
            }
            return true;
        }
    }

    private static final Map<String, Optional<Class<?>>> TYPES = new ConcurrentHashMap<>();
    private static final Map<Class<?>, List<Candidate<Constructor<?>>>> CONSTRUCTORS = new ConcurrentHashMap<>();
    private static final Map<MethodKey, List<Candidate<Method>>> METHODS = new ConcurrentHashMap<>();
    private static final Map<FieldKey, Optional<Field>> FIELDS = new ConcurrentHashMap<>();

    private Reflect() {
    }

    private static Optional<Class<?>> find(String name) {
        Optional<Class<?>> known = TYPES.get(name);
        if (known == null) {
            try {
                known = Optional.of(Class.forName(name));
            } catch (ClassNotFoundException e) {
                known = Optional.empty();
            }
            TYPES.put(name, known);
        }
        return known;
    }

    static Class<?> type(String name) {
        return find(name).orElseThrow(() -> new Missing("class " + name));
    }

    static Class<?> game(String name) {
        return type("net.minecraft." + name);
    }

    static boolean hasGame(String name) {
        return find("net.minecraft." + name).isPresent();
    }

    private static List<Candidate<Method>> methods(Class<?> owner, String name, int arguments, boolean isStatic) {
        MethodKey key = new MethodKey(owner, name, arguments, isStatic);
        List<Candidate<Method>> known = METHODS.get(key);
        if (known == null) {
            known = new ArrayList<>();
            collect(owner, key, known, new HashSet<>());
            known.forEach(m -> m.member.setAccessible(true));
            METHODS.put(key, known);
        }
        return known;
    }

    private static List<Candidate<Constructor<?>>> constructors(Class<?> type) {
        List<Candidate<Constructor<?>>> known = CONSTRUCTORS.get(type);
        if (known == null) {
            known = new ArrayList<>();
            for (Constructor<?> c : type.getDeclaredConstructors()) {
                known.add(new Candidate<>(c));
            }
            CONSTRUCTORS.put(type, known);
        }
        return known;
    }

    private static void collect(Class<?> type, MethodKey key, List<Candidate<Method>> found, Set<Class<?>> seen) {
        if (type == null || !seen.add(type)) {
            return;
        }
        for (Method m : type.getDeclaredMethods()) {
            boolean fits = m.getName().equals(key.name) && m.getParameterCount() == key.arguments && Modifier.isStatic(m.getModifiers()) == key.isStatic;
            if (fits && !m.isBridge()) {
                found.add(new Candidate<>(m));
            }
        }
        collect(type.getSuperclass(), key, found, seen);
        for (Class<?> parent : type.getInterfaces()) {
            collect(parent, key, found, seen);
        }
    }

    static boolean accepts(Class<?> type, int arguments) {
        for (Candidate<Constructor<?>> c : constructors(type)) {
            if (c.parameters.length == arguments) {
                return true;
            }
        }
        return false;
    }

    static boolean has(Class<?> owner, String name, int arguments) {
        return !methods(owner, name, arguments, false).isEmpty();
    }

    static Object call(Object target, String name, Object... arguments) {
        return dispatch(target.getClass(), target, name, arguments);
    }

    static Object callStatic(Class<?> owner, String name, Object... arguments) {
        return dispatch(owner, null, name, arguments);
    }

    private static Object dispatch(Class<?> owner, Object target, String name, Object[] arguments) {
        for (Candidate<Method> m : methods(owner, name, arguments.length, target == null)) {
            if (!m.accepts(arguments)) {
                continue;
            }
            try {
                return m.member.invoke(target, arguments);
            } catch (InvocationTargetException e) {
                throw rethrow(e.getCause());
            } catch (IllegalAccessException e) {
                throw new IllegalStateException(e);
            }
        }
        throw new Missing("method " + owner.getName() + "." + name + "/" + arguments.length);
    }

    @SuppressWarnings("unchecked")
    static <T extends Throwable> RuntimeException rethrow(Throwable cause) throws T {
        throw (T) cause;
    }

    static Object construct(Class<?> type, Object... arguments) {
        for (Candidate<Constructor<?>> c : constructors(type)) {
            if (c.parameters.length != arguments.length || !c.accepts(arguments)) {
                continue;
            }
            try {
                c.member.setAccessible(true);
                return c.member.newInstance(arguments);
            } catch (InvocationTargetException e) {
                throw rethrow(e.getCause());
            } catch (ReflectiveOperationException e) {
                throw new IllegalStateException(e);
            }
        }
        throw new Missing("constructor " + type.getName() + "/" + arguments.length);
    }

    /** Copies a record with other values for some of its components. */
    static Object copy(Object original, Map<String, Object> changes) {
        RecordComponent[] components = original.getClass().getRecordComponents();
        Object[] values = new Object[components.length];
        for (int i = 0; i < components.length; i++) {
            String name = components[i].getName();
            values[i] = changes.containsKey(name) ? changes.get(name) : get(original, name);
        }
        return construct(original.getClass(), values);
    }

    /** Creates an object without running any of its constructors, the way deserialisation does. */
    static Object allocate(Class<?> type) {
        try {
            Object factory = callStatic(type("sun.reflect.ReflectionFactory"), "getReflectionFactory");
            Object constructor = call(factory, "newConstructorForSerialization", type, Object.class.getDeclaredConstructor());
            return ((Constructor<?>) constructor).newInstance();
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    /** Copies an object field by field, without running a constructor. */
    static Object twin(Object original) {
        Object copy = allocate(original.getClass());
        for (Class<?> type = original.getClass(); type != Object.class && type != Enum.class; type = type.getSuperclass()) {
            for (Field f : type.getDeclaredFields()) {
                if (!Modifier.isStatic(f.getModifiers())) {
                    set(type, copy, f.getName(), get(type, original, f.getName()));
                }
            }
        }
        return copy;
    }

    private static Field field(Class<?> owner, String name) {
        FieldKey key = new FieldKey(owner, name);
        Optional<Field> known = FIELDS.get(key);
        if (known == null) {
            known = find(owner, name);
            FIELDS.put(key, known);
        }
        return known.orElseThrow(() -> new Missing("field " + owner.getName() + "." + name));
    }

    private static Optional<Field> find(Class<?> owner, String name) {
        for (Class<?> type = owner; type != null; type = type.getSuperclass()) {
            for (Field f : type.getDeclaredFields()) {
                if (f.getName().equals(name)) {
                    f.setAccessible(true);
                    return Optional.of(f);
                }
            }
        }
        return Optional.empty();
    }

    static boolean hasField(Class<?> owner, String name) {
        try {
            field(owner, name);
            return true;
        } catch (Missing e) {
            return false;
        }
    }

    static Object get(Object target, String name) {
        return read(field(target.getClass(), name), target);
    }

    /** Reads a field that a subclass hides. */
    static Object get(Class<?> owner, Object target, String name) {
        return read(field(owner, name), target);
    }

    /** Returns the constants of a type that a class and what it extends have. */
    static List<Object> constants(Class<?> owner, Class<?> type) {
        List<Object> found = new ArrayList<>();
        Set<Class<?>> seen = new HashSet<>();
        for (Class<?> c = owner; c != null; c = c.getSuperclass()) {
            constants(c, type, found, seen);
        }
        return found;
    }

    private static void constants(Class<?> owner, Class<?> type, List<Object> found, Set<Class<?>> seen) {
        if (!seen.add(owner)) {
            return;
        }
        for (Field f : owner.getDeclaredFields()) {
            if (Modifier.isStatic(f.getModifiers()) && type.isAssignableFrom(f.getType())) {
                f.setAccessible(true);
                found.add(read(f, null));
            }
        }
        for (Class<?> parent : owner.getInterfaces()) {
            constants(parent, type, found, seen);
        }
    }

    static Object getStatic(Class<?> owner, String name) {
        return read(field(owner, name), null);
    }

    private static Object read(Field field, Object target) {
        try {
            return field.get(target);
        } catch (IllegalAccessException e) {
            throw new IllegalStateException(e);
        }
    }

    static void set(Object target, String name, Object value) {
        set(target.getClass(), target, name, value);
    }

    private static void set(Class<?> owner, Object target, String name, Object value) {
        try {
            field(owner, name).set(target, value);
        } catch (IllegalAccessException e) {
            throw new IllegalStateException(e);
        }
    }

    static Object implement(Class<?> type, Answer answer) {
        InvocationHandler handler = (proxy, method, arguments) -> {
            if (method.isDefault()) {
                return InvocationHandler.invokeDefault(proxy, method, arguments);
            }
            if (method.getDeclaringClass() == Object.class) {
                return switch (method.getName()) {
                    case "equals" -> proxy == arguments[0];
                    case "hashCode" -> System.identityHashCode(proxy);
                    default -> type.getSimpleName();
                };
            }
            return answer.to(arguments);
        };
        return Proxy.newProxyInstance(type.getClassLoader(), new Class<?>[]{type}, handler);
    }
}
