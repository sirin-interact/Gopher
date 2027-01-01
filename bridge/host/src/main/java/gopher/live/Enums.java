package gopher.live;

import java.lang.reflect.Array;
import java.lang.reflect.Field;
import java.util.HashMap;
import java.util.Map;

/** Finds constants of the API under the names that the bridge uses. */
public final class Enums {
    private static final ClassValue<Map<String, Enum<?>>> BY_NAME = new ClassValue<>() {
        @Override
        protected Map<String, Enum<?>> computeValue(Class<?> type) {
            Map<String, Enum<?>> constants = new HashMap<>();
            for (Field field : type.getFields()) { // also those that keep a former name
                if (field.getType() == type) {
                    try {
                        constants.put(field.getName(), (Enum<?>) field.get(null));
                    } catch (IllegalAccessException e) {
                        throw new IllegalStateException(e);
                    }
                }
            }
            return constants;
        }
    };

    private Enums() {}

    /** The constant of the API for each constant of the bridge, whose names have no underscores. */
    @SuppressWarnings("unchecked")
    public static <E extends Enum<E>> E[] table(Class<E> api, Enum<?>[] bridge, E unknown) {
        E[] table = (E[]) Array.newInstance(api, bridge.length);
        for (int i = 0; i < bridge.length; i++) {
            table[i] = unknown;
            for (Map.Entry<String, Enum<?>> constant : BY_NAME.get(api).entrySet()) {
                if (constant.getKey().replace("_", "").equals(bridge[i].name())) {
                    table[i] = api.cast(constant.getValue());
                }
            }
        }
        return table;
    }

    /** The position of a constant in such a table. */
    public static int number(Enum<?>[] table, Enum<?> constant) {
        for (int i = 0; i < table.length; i++) {
            if (table[i] == constant) {
                return i;
            }
        }
        throw new IllegalArgumentException("the core knows no " + constant);
    }

    public static <E extends Enum<E>> E named(Class<E> api, String name, E unknown) {
        Enum<?> constant = BY_NAME.get(api).get(name);
        return constant == null ? unknown : api.cast(constant);
    }
}
