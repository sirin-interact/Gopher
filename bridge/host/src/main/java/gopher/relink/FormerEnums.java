package gopher.relink;

import java.lang.reflect.InvocationTargetException;
import java.util.Arrays;
import java.util.Collection;
import java.util.Comparator;
import java.util.EnumMap;
import java.util.List;
import org.bukkit.util.OldEnum;

/**
 * Stands in for java.lang.Enum, EnumMap and EnumSet where old plugins use types that no longer are enums. Relinked code
 * calls these methods, so their names and parameters are fixed.
 */
@SuppressWarnings({"rawtypes", "unchecked"})
public final class FormerEnums {
    static final Comparator<Object> BY_ORDINAL = Comparator.comparingInt(FormerEnums::ordinal);

    private FormerEnums() {}

    public static int ordinal(Object constant) {
        return constant instanceof Enum<?> real ? real.ordinal() : ((OldEnum<?>) constant).ordinal();
    }

    public static String name(Object constant) {
        return constant instanceof Enum<?> real ? real.name() : ((OldEnum<?>) constant).name();
    }

    public static String toString(Object constant) {
        return constant.toString();
    }

    public static int hashCode(Object constant) {
        return constant.hashCode();
    }

    public static boolean equals(Object constant, Object other) {
        return constant.equals(other);
    }

    public static int compareTo(Object constant, Object other) {
        return Integer.compare(ordinal(constant), ordinal(other));
    }

    public static Class getDeclaringClass(Object constant) {
        return constant instanceof Enum<?> real ? real.getDeclaringClass() : apiType(constant);
    }

    public static Object valueOf(Class type, String name) {
        if (type.isEnum()) {
            return Enum.valueOf(type, name);
        }
        try {
            return type.getMethod("valueOf", String.class).invoke(null, name);
        } catch (InvocationTargetException e) {
            throw new IllegalArgumentException("No constant " + type.getName() + "." + name, e.getCause());
        } catch (ReflectiveOperationException e) {
            throw new IllegalArgumentException(type.getName() + " has no constants", e);
        }
    }

    private static Class<?> apiType(Object constant) {
        for (Class<?> parent : constant.getClass().getInterfaces()) {
            if (OldEnum.class.isAssignableFrom(parent)) {
                return parent;
            }
        }
        return constant.getClass();
    }

    static Collection<Object> constants(Class<?> type) {
        if (type.isEnum()) {
            return List.of(type.getEnumConstants());
        }
        try {
            return Arrays.asList((Object[]) type.getMethod("values").invoke(null));
        } catch (ReflectiveOperationException e) {
            throw new IllegalArgumentException(type.getName() + " has no constants", e);
        }
    }

    public static Object put(EnumMap map, Object key, Object value) {
        return map instanceof FormerEnumMap former ? former.putConstant(key, value) : map.put((Enum) key, value);
    }
}
