package gopher.live;

import java.lang.reflect.Array;
import java.util.HashMap;
import java.util.Map;

/** Finds constants of the API under the names that the bridge uses. */
public final class Enums {
    private static final ClassValue<Map<String, Enum<?>>> BY_NAME = new ClassValue<>() {
        @Override
        protected Map<String, Enum<?>> computeValue(Class<?> type) {
            Map<String, Enum<?>> constants = new HashMap<>();
            for (Object constant : type.getEnumConstants()) {
                constants.put(((Enum<?>) constant).name(), (Enum<?>) constant);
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
            for (E constant : api.getEnumConstants()) {
                if (constant.name().replace("_", "").equals(bridge[i].name())) {
                    table[i] = constant;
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
