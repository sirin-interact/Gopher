package gopher.relink;

import gopher.nms.Handles;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles.Lookup;
import java.lang.invoke.MethodType;
import java.lang.invoke.VarHandle;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.Arrays;
import java.util.List;
import java.util.function.Function;

/**
 * Stands in for the methods of Java that find classes and members by name, in the classes of plugins that were built for
 * Spigot. The methods here are called like those of Java, with the object in front.
 */
public final class Reflections {
    private static final String CLASS = "java/lang/Class";
    private static final String LOOKUP = "java/lang/invoke/MethodHandles$Lookup";
    private static final String STRING = "Ljava/lang/String;";

    private Reflections() {}

    /** Whether something here has to do the work of a method. */
    static boolean replace(String owner, String name, String descriptor) {
        return switch (owner) {
            case CLASS -> switch (name) {
                case "forName" -> descriptor.startsWith("(" + STRING);
                case "getField", "getDeclaredField", "getMethod", "getDeclaredMethod" -> true;
                default -> false;
            };
            case "java/lang/ClassLoader" -> name.equals("loadClass") && descriptor.startsWith("(" + STRING + ")");
            case LOOKUP -> name.startsWith("find") && descriptor.contains(STRING);
            case "java/lang/invoke/MethodType" -> name.equals("fromMethodDescriptorString");
            default -> false;
        };
    }

    /** Whether the method needs to know who calls it. */
    static boolean needsCaller(String name, String descriptor) {
        return name.equals("forName") && descriptor.startsWith("(" + STRING + ")");
    }

    static boolean findsClass(String name) {
        return name.equals("forName") || name.equals("loadClass") || name.equals("findClass");
    }

    /**
     * Finds classes for plugins that say that they use the names of today. Spigot has some of these names for other classes, so
     * only a name that nothing has here is taken for one of Spigot.
     */
    public static final class Modern {
        private Modern() {}

        public static Class<?> forName(String name, Class<?> caller) throws ClassNotFoundException {
            return Class.forName(nameOf(name, true), true, caller.getClassLoader());
        }

        public static Class<?> forName(String name, boolean initialize, ClassLoader loader) throws ClassNotFoundException {
            return Class.forName(nameOf(name, true), initialize, loader);
        }

        public static Class<?> loadClass(ClassLoader loader, String name) throws ClassNotFoundException {
            return loader.loadClass(nameOf(name, true));
        }

        public static Class<?> findClass(Lookup lookup, String name) throws ClassNotFoundException, IllegalAccessException {
            return lookup.findClass(nameOf(name, true));
        }
    }

    private static String nameOf(String name) {
        return nameOf(name, false);
    }

    private static String nameOf(String name, boolean modern) {
        SpigotNames names = SpigotNames.here();
        if (names == null || name == null) {
            return name;
        }
        int at = 0;
        while (at < name.length() && name.charAt(at) == '[') {
            at++;
        }
        boolean array = at > 0 && name.endsWith(";");
        String type = array ? name.substring(at + 1, name.length() - 1) : name;
        String path = type.replace('.', '/');
        String now = modern && names.isHere(path) ? type : names.type(path).replace('/', '.');
        return array ? name.substring(0, at + 1) + now + ';' : now;
    }

    public static Class<?> forName(String name, Class<?> caller) throws ClassNotFoundException {
        return Class.forName(nameOf(name), true, caller.getClassLoader());
    }

    public static Class<?> forName(String name, boolean initialize, ClassLoader loader) throws ClassNotFoundException {
        return Class.forName(nameOf(name), initialize, loader);
    }

    public static Class<?> loadClass(ClassLoader loader, String name) throws ClassNotFoundException {
        return loader.loadClass(nameOf(name));
    }

    /** What the member is called in the first class that has another name for it. */
    private static String search(Class<?> type, boolean above, Function<String, String> lookup) {
        String found = lookup.apply(type.getName().replace('.', '/'));
        if (!above || found != null) {
            return found;
        }
        if (type.getSuperclass() != null) {
            found = search(type.getSuperclass(), true, lookup);
        }
        Class<?>[] interfaces = type.getInterfaces();
        for (int i = 0; found == null && i < interfaces.length; i++) {
            found = search(interfaces[i], true, lookup);
        }
        return found;
    }

    private static String field(Class<?> type, String name, boolean above) {
        SpigotNames names = SpigotNames.here();
        String now = names == null || name == null ? null : search(type, above, owner -> names.field(owner, name));
        return now == null ? name : now;
    }

    private static String field(Class<?> owner, String name, Class<?> type) {
        SpigotNames names = SpigotNames.here();
        String now = names == null || name == null ? null
                : search(owner, true, above -> names.field(above, name + type.descriptorString()));
        return now == null ? name : now;
    }

    private static String method(Class<?> type, String name, boolean above, List<Class<?>> parameters) {
        SpigotNames names = SpigotNames.here();
        if (names == null || name == null) {
            return name;
        }
        StringBuilder key = new StringBuilder(name).append('(');
        for (Class<?> parameter : parameters) {
            if (parameter == null) {
                return name; // Java says what is wrong with it
            }
            key.append(parameter.descriptorString());
        }
        String full = key.append(')').toString();
        String now = search(type, above, owner -> names.method(owner, full));
        return now == null ? name : now;
    }

    private static String method(Class<?> type, String name, boolean above, Class<?>[] parameters) {
        return method(type, name, above, parameters == null ? List.of() : Arrays.asList(parameters));
    }

    public static Field getField(Class<?> type, String name) throws NoSuchFieldException {
        return type.getField(field(type, name, true));
    }

    public static Field getDeclaredField(Class<?> type, String name) throws NoSuchFieldException {
        return type.getDeclaredField(field(type, name, false));
    }

    public static Method getMethod(Class<?> type, String name, Class<?>... parameters) throws NoSuchMethodException {
        return type.getMethod(method(type, name, true, parameters), parameters);
    }

    public static Method getDeclaredMethod(Class<?> type, String name, Class<?>... parameters) throws NoSuchMethodException {
        return type.getDeclaredMethod(method(type, name, false, parameters), parameters);
    }

    public static MethodType fromMethodDescriptorString(String descriptor, ClassLoader loader) {
        SpigotNames names = SpigotNames.here();
        return MethodType.fromMethodDescriptorString(names == null ? descriptor : names.renamed(descriptor), loader);
    }

    public static Class<?> findClass(Lookup lookup, String name) throws ClassNotFoundException, IllegalAccessException {
        return lookup.findClass(nameOf(name));
    }

    public static MethodHandle findVirtual(Lookup lookup, Class<?> owner, String name, MethodType type)
            throws NoSuchMethodException, IllegalAccessException {
        return lookup.findVirtual(owner, method(owner, name, true, type.parameterList()), type);
    }

    public static MethodHandle findStatic(Lookup lookup, Class<?> owner, String name, MethodType type)
            throws NoSuchMethodException, IllegalAccessException {
        return lookup.findStatic(owner, method(owner, name, true, type.parameterList()), type);
    }

    public static MethodHandle findSpecial(Lookup lookup, Class<?> owner, String name, MethodType type, Class<?> caller)
            throws NoSuchMethodException, IllegalAccessException {
        return lookup.findSpecial(owner, method(owner, name, true, type.parameterList()), type, caller);
    }

    public static MethodHandle findGetter(Lookup lookup, Class<?> owner, String name, Class<?> type)
            throws NoSuchFieldException, IllegalAccessException {
        return Handles.getter(lookup, owner, field(owner, name, type), type);
    }

    public static MethodHandle findSetter(Lookup lookup, Class<?> owner, String name, Class<?> type)
            throws NoSuchFieldException, IllegalAccessException {
        return lookup.findSetter(owner, field(owner, name, type), type);
    }

    public static MethodHandle findStaticGetter(Lookup lookup, Class<?> owner, String name, Class<?> type)
            throws NoSuchFieldException, IllegalAccessException {
        return lookup.findStaticGetter(owner, field(owner, name, type), type);
    }

    public static MethodHandle findStaticSetter(Lookup lookup, Class<?> owner, String name, Class<?> type)
            throws NoSuchFieldException, IllegalAccessException {
        return lookup.findStaticSetter(owner, field(owner, name, type), type);
    }

    public static VarHandle findVarHandle(Lookup lookup, Class<?> owner, String name, Class<?> type)
            throws NoSuchFieldException, IllegalAccessException {
        return lookup.findVarHandle(owner, field(owner, name, type), type);
    }

    public static VarHandle findStaticVarHandle(Lookup lookup, Class<?> owner, String name, Class<?> type)
            throws NoSuchFieldException, IllegalAccessException {
        return lookup.findStaticVarHandle(owner, field(owner, name, type), type);
    }
}
