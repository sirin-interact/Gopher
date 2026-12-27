package gopher.plugin;

import io.papermc.paper.command.brigadier.Commands;
import io.papermc.paper.plugin.configuration.PluginMeta;
import io.papermc.paper.plugin.lifecycle.event.LifecycleEvent;
import io.papermc.paper.plugin.lifecycle.event.LifecycleEventOwner;
import io.papermc.paper.plugin.lifecycle.event.handler.LifecycleEventHandler;
import io.papermc.paper.plugin.lifecycle.event.handler.configuration.LifecycleEventHandlerConfiguration;
import io.papermc.paper.plugin.lifecycle.event.handler.configuration.MonitorLifecycleEventHandlerConfiguration;
import io.papermc.paper.plugin.lifecycle.event.handler.configuration.PrioritizedLifecycleEventHandlerConfiguration;
import io.papermc.paper.plugin.lifecycle.event.registrar.Registrar;
import io.papermc.paper.plugin.lifecycle.event.registrar.ReloadableRegistrarEvent;
import io.papermc.paper.plugin.lifecycle.event.types.LifecycleEventType;
import io.papermc.paper.plugin.lifecycle.event.types.LifecycleEvents;
import io.papermc.paper.plugin.lifecycle.event.types.TagEventTypeProvider;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.event.RegistryEventProvider;
import io.papermc.paper.registry.event.type.RegistryEntryAddConfiguration;
import io.papermc.paper.registry.event.type.RegistryEntryAddEventType;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.Consumer;
import java.util.function.Predicate;
import java.util.logging.Level;
import java.util.logging.Logger;

/**
 * Lifecycle event types and the order in which their handlers run. The API declares these types with generics that no
 * single class can satisfy, hence the raw types.
 */
@SuppressWarnings({"rawtypes", "unchecked"})
public class LifecycleTypes {
    public static final String SERVICE = "io.papermc.paper.plugin.lifecycle.event.types.LifecycleEventTypeProvider";
    private static final AtomicInteger SEQUENCE = new AtomicInteger();
    private static final Map<String, EventType> TYPES = new ConcurrentHashMap<>();
    private static final Comparator<Registration> FIRING_ORDER = Comparator
            .comparing((Registration registration) -> registration.configuration.monitor)
            .thenComparingInt(registration -> registration.configuration.priority)
            .thenComparingInt(Registration::sequence);

    private record Registration(LifecycleEventOwner owner, Configuration configuration, int sequence) {}

    static class EventType implements LifecycleEventType.Prioritizable, LifecycleEventType.Monitorable {
        private final String name;
        private final List<Registration> registrations = new CopyOnWriteArrayList<>();

        EventType(String name) {
            this.name = name;
        }

        @Override
        public String name() {
            return name;
        }

        @Override
        public Configuration newHandler(LifecycleEventHandler handler) {
            return new Configuration(this, handler);
        }
    }

    static class Configuration
            implements PrioritizedLifecycleEventHandlerConfiguration, MonitorLifecycleEventHandlerConfiguration {
        private final EventType type;
        private final LifecycleEventHandler handler;
        private int priority;
        private boolean monitor;

        Configuration(EventType type, LifecycleEventHandler handler) {
            this.type = type;
            this.handler = handler;
        }

        @Override
        public Configuration priority(int priority) {
            this.priority = priority;
            monitor = false;
            return this;
        }

        @Override
        public Configuration monitor() {
            monitor = true;
            return this;
        }
    }

    private static final class EntryAddType extends EventType implements RegistryEntryAddEventType {
        EntryAddType(String name) {
            super(name);
        }

        @Override
        public EntryAddConfiguration newHandler(LifecycleEventHandler handler) {
            return new EntryAddConfiguration(this, handler);
        }
    }

    private static final class EntryAddConfiguration extends Configuration implements RegistryEntryAddConfiguration {
        EntryAddConfiguration(EventType type, LifecycleEventHandler handler) {
            super(type, handler);
        }

        @Override
        public EntryAddConfiguration priority(int priority) {
            super.priority(priority);
            return this;
        }

        @Override
        public EntryAddConfiguration monitor() {
            super.monitor();
            return this;
        }

        @Override
        public EntryAddConfiguration filter(Predicate filter) {
            return this;
        }
    }

    private record CommandsEvent(Commands registrar, ReloadableRegistrarEvent.Cause cause)
            implements ReloadableRegistrarEvent<Registrar> {}

    private static EventType type(String name) {
        return TYPES.computeIfAbsent(name, EventType::new);
    }

    static void register(LifecycleEventOwner owner, LifecycleEventHandlerConfiguration configuration) {
        Configuration own = (Configuration) configuration;
        own.type.registrations.add(new Registration(owner, own, SEQUENCE.incrementAndGet()));
    }

    /** Returns whether the plugin had any handlers. */
    static boolean unregister(PluginMeta plugin) {
        boolean removed = false;
        for (EventType type : TYPES.values()) {
            removed |= type.registrations.removeIf(registration -> registration.owner.getPluginMeta() == plugin);
        }
        return removed;
    }

    /** Runs the COMMANDS handlers of one kind of owner by priority, monitors last. */
    public static void fireCommands(Class<? extends LifecycleEventOwner> ownerType, Commands registrar,
            Consumer<PluginMeta> before, ReloadableRegistrarEvent.Cause cause) {
        LifecycleEvent event = new CommandsEvent(registrar, cause);
        List<Registration> registrations = new ArrayList<>(((EventType) LifecycleEvents.COMMANDS).registrations);
        registrations.sort(FIRING_ORDER);
        PluginHost plugins = PluginHost.current();
        for (Registration registration : registrations) {
            if (!ownerType.isInstance(registration.owner)) {
                continue;
            }
            PluginMeta plugin = registration.owner.getPluginMeta();
            before.accept(plugin);
            plugins.activity().enter(plugins.indexOf(plugin));
            try {
                registration.configuration.handler.run(event);
            } catch (Throwable e) {
                Logger.getLogger(plugin.getName()).log(Level.SEVERE, "Could not register the commands of "
                        + plugin.getDisplayName(), e);
            } finally {
                plugins.activity().leave();
            }
        }
    }

    /** Names the plugins that want to change registries, tags or datapacks, which is not possible yet. */
    static void reportUnsupported(Logger logger) {
        TYPES.forEach((name, type) -> {
            if (type != LifecycleEvents.COMMANDS) {
                type.registrations.stream().map(registration -> registration.owner.getPluginMeta().getName())
                        .distinct().forEach(plugin -> logger.warning(plugin + " wants to change " + name
                                + " while the server starts. Gopher does not support that yet, the change is missing."));
            }
        });
    }

    public LifecycleEventType.Monitorable monitor(String name, Class eventType) {
        return type(name);
    }

    public LifecycleEventType.Prioritizable prioritized(String name, Class eventType) {
        return type(name);
    }

    public TagEventTypeProvider tagProvider() {
        return new TagEventTypeProvider() {
            @Override
            public LifecycleEventType.Prioritizable preFlatten(RegistryKey registry) {
                return type("tags of " + registry.key().value());
            }

            @Override
            public LifecycleEventType.Prioritizable postFlatten(RegistryKey registry) {
                return type("resolved tags of " + registry.key().value());
            }
        };
    }

    /** The registry events. Up to 26.3 the API passes a RegistryEventProvider, later a RegistryKey. */
    public static class Registries {
        public static final String SERVICE = "io.papermc.paper.registry.event.RegistryEventTypeProvider";

        private static String path(Object registry) {
            RegistryKey<?> key = registry instanceof RegistryKey<?> direct
                    ? direct : ((RegistryEventProvider) registry).registryKey();
            return key.key().value();
        }

        public RegistryEntryAddEventType registryEntryAdd(Object registry) {
            return (EntryAddType) TYPES.computeIfAbsent("entries of registry " + path(registry), EntryAddType::new);
        }

        public LifecycleEventType.Prioritizable registryCompose(Object registry) {
            return type("registry " + path(registry));
        }
    }
}
