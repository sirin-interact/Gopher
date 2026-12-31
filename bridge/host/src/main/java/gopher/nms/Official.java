package gopher.nms;

import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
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
import sun.reflect.ReflectionFactory;

/**
 * Reaches into the classes of the official server. They exist only at run time, so everything goes by name. What is
 * called often keeps a method handle instead.
 */
final class Official {
    private static final String ROOT = "net.minecraft.";
    // A class name may recur in another loader. Keep the lookups with the class itself.
    private static final ClassValue<Members> MEMBERS = new ClassValue<>() {
        @Override
        protected Members computeValue(Class<?> type) {
            return new Members();
        }
    };
    private static final ClassValue<List<Candidate<Constructor<?>>>> CONSTRUCTORS = new ClassValue<>() {
        @Override
        protected List<Candidate<Constructor<?>>> computeValue(Class<?> type) {
            List<Candidate<Constructor<?>>> found = new ArrayList<>();
            for (Constructor<?> constructor : type.getDeclaredConstructors()) {
                found.add(new Candidate<>(constructor));
            }
            return found;
        }
    };
    private static final MethodHandles.Lookup LOOKUP = MethodHandles.lookup();

    private static final class Members {
        final Map<String, List<Candidate<Method>>> methods = new ConcurrentHashMap<>();
        final Map<String, Field> fields = new ConcurrentHashMap<>();
        final Map<String, Boolean> known = new ConcurrentHashMap<>();
    }

    /** By the short names. They all come from the loader of this class and stay as long as it does. */
    private static final Map<String, Class<?>> TYPES = new ConcurrentHashMap<>();

    private Official() {}

    /** A class of the game, without the common start of its name. */
    static Class<?> type(String name) {
        Class<?> known = TYPES.get(name);
        if (known == null) {
            known = named(Differences.here().type(ROOT + name));
            TYPES.put(name, known);
        }
        return known;
    }

    static Class<?> named(String name) {
        try {
            return Class.forName(name, true, Official.class.getClassLoader());
        } catch (ClassNotFoundException e) {
            throw new IllegalStateException("this version has no class " + name, e);
        }
    }

    static boolean exists(String name) {
        return Official.class.getClassLoader().getResource((ROOT + name).replace('.', '/') + ".class") != null;
    }

    static Object call(Object target, String method, Object... arguments) {
        return invoke(target.getClass(), target, method, arguments);
    }

    static Object callStatic(Class<?> type, String method, Object... arguments) {
        return invoke(type, null, method, arguments);
    }

    private static Object invoke(Class<?> type, Object target, String name, Object[] arguments) {
        for (Candidate<Method> candidate : methods(type, name)) {
            Method method = candidate.member;
            if (Modifier.isStatic(method.getModifiers()) == (target == null) && candidate.fits(arguments)) {
                try {
                    return method.invoke(target, arguments);
                } catch (IllegalAccessException e) {
                    throw new IllegalStateException(e);
                } catch (InvocationTargetException e) {
                    throw rethrow(e.getCause());
                }
            }
        }
        throw new IllegalStateException(type.getName() + " has no fitting method " + name);
    }

    @SuppressWarnings("unchecked")
    static <E extends Throwable> RuntimeException rethrow(Throwable failure) throws E {
        throw (E) failure;
    }

    /** Overriding methods come first. */
    private static List<Candidate<Method>> methods(Class<?> type, String name) {
        Map<String, List<Candidate<Method>>> methods = MEMBERS.get(type).methods;
        List<Candidate<Method>> known = methods.get(name);
        if (known != null) {
            return known;
        }
        return methods.computeIfAbsent(name, ignored -> {
            List<Candidate<Method>> found = new ArrayList<>();
            for (Class<?> current = type; current != null; current = current.getSuperclass()) {
                addMethods(found, current, name);
            }
            addInterfaceMethods(found, type, name);
            return found;
        });
    }

    private static void addMethods(List<Candidate<Method>> found, Class<?> type, String name) {
        for (Method method : type.getDeclaredMethods()) {
            if (method.getName().equals(name) && !method.isBridge()) {
                method.setAccessible(true);
                found.add(new Candidate<>(method));
            }
        }
    }

    private static void addInterfaceMethods(List<Candidate<Method>> found, Class<?> type, String name) {
        for (Class<?> current = type; current != null; current = current.getSuperclass()) {
            for (Class<?> parent : current.getInterfaces()) {
                addMethods(found, parent, name);
                addInterfaceMethods(found, parent, name);
            }
        }
    }

    // Keep the declared and boxed types together. Null is legal only for a reference parameter.
    private static final class Candidate<T extends Executable> {
        final T member;
        private final Class<?>[] declared;
        private final Class<?>[] boxed;

        Candidate(T member) {
            this.member = member;
            declared = member.getParameterTypes();
            boxed = MethodType.methodType(void.class, declared).wrap().parameterArray();
        }

        boolean fits(Object[] arguments) {
            if (declared.length != arguments.length) {
                return false;
            }
            for (int i = 0; i < declared.length; i++) {
                if (arguments[i] == null ? declared[i].isPrimitive() : !boxed[i].isInstance(arguments[i])) {
                    return false;
                }
            }
            return true;
        }
    }

    static Object create(Class<?> type, Object... arguments) {
        for (Candidate<Constructor<?>> candidate : CONSTRUCTORS.get(type)) {
            if (candidate.fits(arguments)) {
                Constructor<?> constructor = candidate.member;
                try {
                    if (!constructor.canAccess(null)) {
                        constructor.setAccessible(true);
                    }
                    return constructor.newInstance(arguments);
                } catch (InvocationTargetException e) {
                    throw rethrow(e.getCause());
                } catch (ReflectiveOperationException e) {
                    throw new IllegalStateException(e);
                }
            }
        }
        throw new IllegalStateException(type.getName() + " has no fitting constructor");
    }

    /** An object whose constructor never ran. All its fields are empty. */
    static Object allocate(Class<?> type) {
        try {
            return ReflectionFactory.getReflectionFactory()
                    .newConstructorForSerialization(type, Object.class.getDeclaredConstructor()).newInstance();
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException("cannot make an empty " + type.getName(), e);
        }
    }

    static Field field(Class<?> type, String name) {
        Map<String, Field> fields = MEMBERS.get(type).fields;
        Field known = fields.get(name);
        if (known != null) {
            return known;
        }
        return fields.computeIfAbsent(name, ignored -> {
            for (Class<?> current = type; current != null; current = current.getSuperclass()) {
                try {
                    Field field = current.getDeclaredField(name);
                    field.setAccessible(true);
                    return field;
                } catch (NoSuchFieldException e) {
                    continue;
                }
            }
            throw new IllegalStateException(type.getName() + " has no field " + name);
        });
    }

    static boolean hasField(Class<?> type, String name) {
        return MEMBERS.get(type).known.computeIfAbsent(name, ignored -> declares(type, name));
    }

    private static boolean declares(Class<?> type, String name) {
        for (Class<?> current = type; current != null; current = current.getSuperclass()) {
            for (Field field : current.getDeclaredFields()) {
                if (field.getName().equals(name)) {
                    return true;
                }
            }
        }
        return false;
    }

    static boolean hasMethod(Class<?> type, String name, int parameters) {
        for (Candidate<Method> candidate : methods(type, name)) {
            if (candidate.member.getParameterCount() == parameters) {
                return true;
            }
        }
        return false;
    }

    static Object get(Object target, String field) {
        return read(field(target.getClass(), field), target);
    }

    static Object constant(Class<?> type, String field) {
        return read(field(type, field), null);
    }

    static Object read(Field field, Object target) {
        try {
            return field.get(target);
        } catch (IllegalAccessException e) {
            throw new IllegalStateException(e);
        }
    }

    static void set(Object target, String field, Object value) {
        write(field(target.getClass(), field), target, value);
    }

    static void write(Field field, Object target, Object value) {
        try {
            field.set(target, value);
        } catch (IllegalAccessException e) {
            throw new IllegalStateException(e);
        }
    }

    /** A handle in which every type of the official server has become Object. */
    static MethodHandle handle(Class<?> type, String method, Class<?>... parameters) {
        try {
            Method found = type.getDeclaredMethod(method, parameters);
            found.setAccessible(true);
            return erased(LOOKUP.unreflect(found));
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(type.getName() + '.' + method, e);
        }
    }

    static MethodHandle getter(Class<?> type, String field) {
        try {
            return erased(LOOKUP.unreflectGetter(field(type, field)));
        } catch (IllegalAccessException e) {
            throw new IllegalStateException(e);
        }
    }

    private static MethodHandle erased(MethodHandle handle) {
        MethodType type = handle.type();
        for (int i = 0; i < type.parameterCount(); i++) {
            type = type.changeParameterType(i, erased(type.parameterType(i)));
        }
        return handle.asType(type.changeReturnType(erased(type.returnType())));
    }

    private static Class<?> erased(Class<?> type) {
        return type.getName().startsWith(ROOT) ? Object.class : type;
    }
}
