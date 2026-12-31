package gopher.boot.registry;

import io.papermc.paper.registry.RegistryKey;
import java.lang.reflect.Field;
import java.lang.reflect.ParameterizedType;
import java.lang.reflect.Type;
import java.util.Collections;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.Map;

/** Which registry holds which type, as the API declares it: RegistryKey&lt;Enchantment&gt; ENCHANTMENT. */
public final class RegistryTypes {
    private static final Map<RegistryKey<?>, Class<?>> TYPES = new LinkedHashMap<>();
    private static final Map<Class<?>, RegistryKey<?>> KEYS = new HashMap<>();

    static {
        for (Field field : RegistryKey.class.getFields()) {
            if (field.getType() == RegistryKey.class) {
                Type element = ((ParameterizedType) field.getGenericType()).getActualTypeArguments()[0];
                Class<?> type = (Class<?>) (element instanceof ParameterizedType generic ? generic.getRawType() : element);
                RegistryKey<?> key = keyIn(field);
                TYPES.put(key, type);
                KEYS.put(type, key);
            }
        }
    }

    private RegistryTypes() {}

    private static RegistryKey<?> keyIn(Field field) {
        try {
            return (RegistryKey<?>) field.get(null);
        } catch (IllegalAccessException e) {
            throw new IllegalStateException(e);
        }
    }

    static Map<RegistryKey<?>, Class<?>> all() {
        return Collections.unmodifiableMap(TYPES);
    }

    /** The type of the entries, or null for a registry that the API does not name. */
    public static Class<?> typeOf(RegistryKey<?> registry) {
        return TYPES.get(registry);
    }

    /** The registry whose entries have this type, or null. */
    public static RegistryKey<?> keyOf(Class<?> type) {
        return KEYS.get(type);
    }
}
