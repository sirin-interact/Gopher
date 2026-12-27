package gopher.extractor;

import java.lang.reflect.Field;
import java.util.HashMap;
import java.util.IdentityHashMap;
import java.util.Locale;
import java.util.Map;

/** Names of objects that the game keeps only as static fields. */
final class ConstantNames {
    private static final Map<Class<?>, Map<Object, String>> NAMES = new HashMap<>();

    private ConstantNames() {
    }

    /** Lower-case field name, or "" when no static field of {@code holder} refers to the value. */
    static String of(Class<?> holder, Object value) {
        return NAMES.computeIfAbsent(holder, ConstantNames::read).getOrDefault(value, "");
    }

    private static Map<Object, String> read(Class<?> holder) {
        Map<Object, String> names = new IdentityHashMap<>();
        for (Field field : holder.getDeclaredFields()) {
            if (!Reflect.isStatic(field.getModifiers()) || field.getType().isPrimitive()) {
                continue;
            }
            Object value = Reflect.read(field, null);
            if (value != null) {
                names.putIfAbsent(value, field.getName().toLowerCase(Locale.ROOT));
            }
        }
        return names;
    }
}
