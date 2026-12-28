package gopher.value.persistent;

import gopher.boot.HostContext;
import gopher.synth.HostObject;
import org.bukkit.NamespacedKey;
import org.bukkit.inventory.meta.tags.CustomItemTagContainer;
import org.bukkit.inventory.meta.tags.ItemTagAdapterContext;
import org.bukkit.inventory.meta.tags.ItemTagType;
import org.bukkit.persistence.PersistentDataAdapterContext;
import org.bukkit.persistence.PersistentDataContainer;
import org.bukkit.persistence.PersistentDataType;

/** The first version of the API for plugin data, which still works on the same content. */
public final class ItemTags {
    private ItemTags() {}

    public static CustomItemTagContainer of(PersistentDataContainer container) {
        return HostContext.current().synthesizer()
                .create(CustomItemTagContainer.class.getName(), container, Traits.class.getName());
    }

    private static ItemTagAdapterContext context(PersistentDataAdapterContext context) {
        return () -> of(context.newPersistentDataContainer());
    }

    /** Nested containers have a type of their own in both versions of the API. */
    private record Adapted<T, Z>(ItemTagType<T, Z> type) implements PersistentDataType<Object, Z> {
        @Override
        @SuppressWarnings("unchecked")
        public Class<Object> getPrimitiveType() {
            Class<?> primitive = type.getPrimitiveType();
            return (Class<Object>) (primitive == CustomItemTagContainer.class
                    ? PersistentDataContainer.class : primitive);
        }

        @Override
        public Class<Z> getComplexType() {
            return type.getComplexType();
        }

        @Override
        public Object toPrimitive(Z value, PersistentDataAdapterContext context) {
            Object primitive = type.toPrimitive(value, context(context));
            return primitive instanceof CustomItemTagContainer nested ? HostObject.stateOf(nested) : primitive;
        }

        @Override
        public Z fromPrimitive(Object value, PersistentDataAdapterContext context) {
            Object primitive = value instanceof PersistentDataContainer nested ? of(nested) : value;
            return type.fromPrimitive(type.getPrimitiveType().cast(primitive), context(context));
        }
    }

    public static final class Traits {
        private Traits() {}

        private static PersistentDataContainer container(Object self) {
            return HostObject.stateOf(self);
        }

        public static <T, Z> void setCustomTag(Object self, NamespacedKey key, ItemTagType<T, Z> type, Z value) {
            container(self).set(key, new Adapted<>(type), value);
        }

        public static <T, Z> boolean hasCustomTag(Object self, NamespacedKey key, ItemTagType<T, Z> type) {
            return container(self).has(key, new Adapted<>(type));
        }

        public static <T, Z> Z getCustomTag(Object self, NamespacedKey key, ItemTagType<T, Z> type) {
            return container(self).get(key, new Adapted<>(type));
        }

        public static void removeCustomTag(Object self, NamespacedKey key) {
            container(self).remove(key);
        }

        public static boolean isEmpty(Object self) {
            return container(self).isEmpty();
        }

        public static ItemTagAdapterContext getAdapterContext(Object self) {
            return context(container(self).getAdapterContext());
        }
    }
}
