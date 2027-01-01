package inlay;

import io.papermc.paper.plugin.bootstrap.BootstrapContext;
import io.papermc.paper.plugin.bootstrap.PluginBootstrap;
import io.papermc.paper.plugin.lifecycle.event.types.LifecycleEvents;
import java.lang.reflect.Field;
import java.util.Collection;
import java.util.IdentityHashMap;

/** Exercises a real engine's registration path without depending on a particular server jar at compile time. */
public final class Bootstrap implements PluginBootstrap {
    @Override
    public void bootstrap(BootstrapContext context) {
        context.getLifecycleManager().registerEventHandler(LifecycleEvents.DATAPACK_DISCOVERY, event -> {
            try {
                register();
            } catch (ReflectiveOperationException e) {
                throw new IllegalStateException(e);
            }
        });
    }

    private static void register() throws ReflectiveOperationException {
        Class<?> registries = Class.forName("net.minecraft.core.registries.BuiltInRegistries");
        Class<?> block = Class.forName("net.minecraft.world.level.block.Block");
        Class<?> properties = Class.forName("net.minecraft.world.level.block.state.BlockBehaviour$Properties");
        Class<?> itemProperties = Class.forName("net.minecraft.world.item.Item$Properties");
        Object pillar;
        try (Entries entries = new Entries(registries.getField("BLOCK").get(null))) {
            Object key = entries.key("pillar");
            Object options = properties.getMethod("of").invoke(null);
            properties.getMethod("setId", key.getClass()).invoke(options, key);
            properties.getMethod("strength", float.class).invoke(options, 4f);
            pillar = Class.forName("net.minecraft.world.level.block.RotatedPillarBlock")
                    .getConstructor(properties).newInstance(options);
            entries.add(key, pillar);
            Object states = block.getField("BLOCK_STATE_REGISTRY").get(null);
            Object definition = block.getMethod("getStateDefinition").invoke(pillar);
            for (Object state : (Collection<?>) definition.getClass().getMethod("getPossibleStates").invoke(definition)) {
                states.getClass().getMethod("add", Object.class).invoke(states, state);
                state.getClass().getMethod("initCache").invoke(state);
            }
        }
        try (Entries entries = new Entries(registries.getField("ITEM").get(null))) {
            Object key = entries.key("pillar");
            Object options = itemProperties.getConstructor().newInstance();
            itemProperties.getMethod("setId", key.getClass()).invoke(options, key);
            entries.add(key, Class.forName("net.minecraft.world.item.BlockItem")
                    .getConstructor(block, itemProperties).newInstance(pillar, options));
            key = entries.key("wand");
            options = itemProperties.getConstructor().newInstance();
            itemProperties.getMethod("setId", key.getClass()).invoke(options, key);
            itemProperties.getMethod("stacksTo", int.class).invoke(options, 7);
            entries.add(key, Class.forName("net.minecraft.world.item.Item").getConstructor(itemProperties).newInstance(options));
        }
    }

    /** Keep both registries frozen outside the scope of this test plugin's registrations. */
    private static final class Entries implements AutoCloseable {
        private final Object table;
        private final Field frozen, holders;
        private final Object previous;
        private final boolean locked;

        Entries(Object table) throws ReflectiveOperationException {
            this.table = table;
            Class<?> mapped = Class.forName("net.minecraft.core.MappedRegistry");
            frozen = mapped.getDeclaredField("frozen");
            holders = mapped.getDeclaredField("unregisteredIntrusiveHolders");
            frozen.setAccessible(true);
            holders.setAccessible(true);
            previous = holders.get(table);
            locked = frozen.getBoolean(table);
            holders.set(table, new IdentityHashMap<>());
            frozen.setBoolean(table, false);
        }

        Object key(String name) throws ReflectiveOperationException {
            Class<?> identifier = Class.forName("net.minecraft.resources.Identifier");
            Class<?> key = Class.forName("net.minecraft.resources.ResourceKey");
            Object path = identifier.getMethod("fromNamespaceAndPath", String.class, String.class).invoke(null, "inlay", name);
            return key.getMethod("create", key, identifier).invoke(null, table.getClass().getMethod("key").invoke(table), path);
        }

        void add(Object key, Object value) throws ReflectiveOperationException {
            Class<?> registry = Class.forName("net.minecraft.core.Registry");
            registry.getMethod("register", registry, key.getClass(), Object.class).invoke(null, table, key, value);
        }

        @Override
        public void close() throws IllegalAccessException {
            frozen.setBoolean(table, locked);
            holders.set(table, previous);
        }
    }
}
