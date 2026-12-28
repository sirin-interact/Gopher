package gopher.value.data;

import com.google.gson.JsonObject;
import gopher.boot.HostContext;
import gopher.boot.registry.Element;
import gopher.boot.registry.ElementTraits;
import gopher.synth.HostObject;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtException;
import gopher.value.nbt.NbtJson;
import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import java.lang.reflect.Field;
import java.lang.reflect.ParameterizedType;
import java.lang.reflect.Type;
import java.lang.reflect.WildcardType;
import java.util.HashMap;
import java.util.Map;
import net.kyori.adventure.key.Key;
import org.bukkit.Keyed;
import org.bukkit.NamespacedKey;

/** Entries of registries by name, and values that take the place of an entry without having a name. */
public final class Elements {
    private Elements() {}

    private static final class Keys {
        private static final Map<Class<?>, RegistryKey<?>> BY_TYPE = new HashMap<>();

        static {
            for (Field field : RegistryKey.class.getFields()) {
                if (field.getGenericType() instanceof ParameterizedType generic) {
                    try {
                        BY_TYPE.put(rawType(generic.getActualTypeArguments()[0]), (RegistryKey<?>) field.get(null));
                    } catch (IllegalAccessException e) {
                        throw new IllegalStateException(e);
                    }
                }
            }
        }
    }

    static Class<?> rawType(Type type) {
        return switch (type) {
            case Class<?> raw -> raw;
            case ParameterizedType generic -> (Class<?>) generic.getRawType();
            case WildcardType wildcard -> rawType(wildcard.getUpperBounds()[0]);
            default -> Object.class;
        };
    }

    /** The registry whose entries have this type, or null. */
    @SuppressWarnings("unchecked")
    static <T extends Keyed> RegistryKey<T> registryOf(Class<?> type) {
        return (RegistryKey<T>) Keys.BY_TYPE.get(type);
    }

    static Class<?> typeOf(RegistryKey<?> registry) {
        for (Map.Entry<Class<?>, RegistryKey<?>> entry : Keys.BY_TYPE.entrySet()) {
            if (entry.getValue().equals(registry)) {
                return entry.getKey();
            }
        }
        throw new IllegalArgumentException("no registry " + registry.key());
    }

    /** The entry with this name, or null. */
    public static <T extends Keyed> T find(Class<T> type, String name) {
        NamespacedKey key = NamespacedKey.fromString(name);
        return key == null ? null : RegistryAccess.registryAccess().getRegistry(Elements.<T>registryOf(type)).get(key);
    }

    public static <T extends Keyed> T require(Class<T> type, Object stored) {
        T element = stored instanceof String name ? find(type, name) : inline(type, (Compound) stored);
        if (element == null) {
            throw new NbtException("there is no " + type.getSimpleName() + " " + stored);
        }
        return element;
    }

    /** The name of an entry, or the definition of a value without one. */
    static Object stored(Keyed element) {
        return element instanceof HostObject object && object.gopher$state() instanceof Inline inline
                ? inline.definition : element.getKey().toString();
    }

    /** A value with this definition that takes the place of an entry. */
    static <T extends Keyed> T inline(Class<T> type, Compound definition) {
        HostContext host = HostContext.current();
        String[] common = host.elementTraits(registryOf(type).key().value());
        String[] traits = new String[common.length + 1];
        traits[0] = InlineTraits.class.getName();
        System.arraycopy(common, 0, traits, 1, common.length);
        return host.synthesizer().create(type.getName(), new Inline(definition), traits);
    }

    /** What the version pack or the value itself says about it. */
    public static JsonObject definition(Object element) {
        Object state = HostObject.stateOf(element);
        return state instanceof Inline inline
                ? NbtJson.toJson(inline.definition).getAsJsonObject() : ((Element) state).definition();
    }

    private record Inline(Compound definition) {}

    /** Replaces what {@link ElementTraits} takes from the name of an entry. */
    public static final class InlineTraits {
        private InlineTraits() {}

        public static NamespacedKey getKey(Object self) {
            throw new IllegalStateException("this value is no entry of a registry and has no key");
        }

        public static Key key(Object self) {
            return getKey(self);
        }

        public static boolean equals(Object self, Object other) {
            return other instanceof HostObject object && HostObject.stateOf(self).equals(object.gopher$state());
        }

        public static int hashCode(Object self) {
            return HostObject.stateOf(self).hashCode();
        }

        public static String toString(Object self) {
            return definition(self).toString();
        }
    }
}
