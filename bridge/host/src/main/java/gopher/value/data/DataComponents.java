package gopher.value.data;

import gopher.value.Values;
import gopher.value.component.Shape;
import gopher.value.nbt.Compound;
import io.papermc.paper.datacomponent.DataComponentType;
import io.papermc.paper.datacomponent.DataComponentTypes;
import java.lang.reflect.Field;
import java.lang.reflect.ParameterizedType;
import java.lang.reflect.Type;
import java.util.HashMap;
import java.util.LinkedHashSet;
import java.util.Map;
import java.util.Set;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;

/** The components of items as the API sees them. */
public final class DataComponents {
    private DataComponents() {}

    /** The API gives the type of a component only in the declaration of its constant. */
    private static final class Types {
        private static final Map<String, Type> BY_NAME = new HashMap<>();
        private static final Map<Class<?>, String> BY_CLASS = new HashMap<>();

        static {
            for (Field field : DataComponentTypes.class.getFields()) {
                if (field.getGenericType() instanceof ParameterizedType generic) {
                    Type type = generic.getActualTypeArguments()[0];
                    String name = name(constant(field));
                    BY_NAME.put(name, type);
                    BY_CLASS.putIfAbsent(Elements.rawType(type), name);
                }
            }
        }

        private static DataComponentType constant(Field field) {
            try {
                return (DataComponentType) field.get(null);
            } catch (IllegalAccessException e) {
                throw new IllegalStateException(e);
            }
        }
    }

    public static String name(DataComponentType type) {
        return Elements.nameOf(type);
    }

    public static DataComponentType type(String name) {
        return Registry.DATA_COMPONENT_TYPE.get(NamespacedKey.fromString(name));
    }

    /** The value as the type of the API, or null for a component that has none. */
    public static Object toJava(String component, Object stored) {
        Type type = Types.BY_NAME.get(component);
        return type == null ? null : Forms.toJava(type, stored, Values.current().shapes().shape(component));
    }

    /** toJava for a value that no item holds and that may be written in a short way. */
    public static Object read(String component, Object stored) {
        return toJava(component, Values.current().shapes().shape(component).normalise(stored));
    }

    public static Object toStored(String component, Object value) {
        return Values.current().shapes().shape(component).normalise(Forms.toStored(value));
    }

    /** The shape of a value type that is a component on its own, or null. */
    static Shape shapeOf(Class<?> valueType) {
        String component = Types.BY_CLASS.get(valueType);
        return component == null ? null : Values.current().shapes().shape(component);
    }

    /** The components of a stack with these defaults and changes, without those that were removed. */
    public static Set<DataComponentType> types(Compound defaults, Compound patch) {
        Set<DataComponentType> types = new LinkedHashSet<>();
        defaults.forEach((name, value) -> {
            if (!patch.has("!" + name)) {
                types.add(type(name));
            }
        });
        patch.forEach((name, value) -> {
            if (!name.startsWith("!")) {
                types.add(type(name));
            }
        });
        return types;
    }
}
