package gopher.synth;

import java.lang.reflect.Array;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Function;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;

/** Converts values between the types that different API versions use for the same thing. */
public final class Convert {
    private static final Map<Class<?>, Function<Object, Object>> CONVERTERS = new ConcurrentHashMap<>();

    private Convert() {}

    /** The converter returns null for values it does not know. */
    public static void register(Class<?> target, Function<Object, Object> converter) {
        CONVERTERS.put(target, converter);
    }

    public static Object to(Object value, Class<?> target) {
        if (value == null || target.isInstance(value)) {
            return value;
        }
        if (target == Optional.class) {
            return Optional.of(value);
        }
        if (value instanceof Optional<?> optional) {
            return to(optional.orElse(null), target);
        }
        if (target == String.class) {
            return value instanceof Component text
                    ? LegacyComponentSerializer.legacySection().serialize(text)
                    : value.toString();
        }
        if (target == Component.class && value instanceof String text) {
            return LegacyComponentSerializer.legacySection().deserialize(text);
        }
        if (value instanceof Collection<?> elements) {
            if (target == List.class) {
                return List.copyOf(elements);
            }
            if (target == Set.class) {
                return Set.copyOf(elements);
            }
            if (target.isArray() && !target.componentType().isPrimitive()) {
                return elements.toArray((Object[]) Array.newInstance(target.componentType(), 0));
            }
        }
        Function<Object, Object> converter = CONVERTERS.get(target);
        Object converted = converter == null ? null : converter.apply(value);
        if (converted == null) {
            throw new ClassCastException("no conversion from " + value.getClass().getName() + " to " + target.getName());
        }
        return converted;
    }

    public static boolean toBoolean(Object value) {
        return value instanceof Boolean flag ? flag : value instanceof Number number && number.intValue() != 0;
    }

    public static int toInt(Object value) {
        return switch (value) {
            case null -> 0;
            case Character character -> character;
            case Boolean flag -> flag ? 1 : 0;
            default -> ((Number) value).intValue();
        };
    }

    public static long toLong(Object value) {
        return value == null ? 0 : ((Number) value).longValue();
    }

    public static double toDouble(Object value) {
        return value == null ? 0 : ((Number) value).doubleValue();
    }

    public static float toFloat(Object value) {
        return value == null ? 0 : ((Number) value).floatValue();
    }

    public static short toShort(Object value) {
        return (short) toInt(value);
    }

    public static byte toByte(Object value) {
        return (byte) toInt(value);
    }

    public static char toChar(Object value) {
        return (char) toInt(value);
    }
}
