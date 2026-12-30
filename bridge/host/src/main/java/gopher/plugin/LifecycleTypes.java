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
import io.papermc.paper.registry.TypedKey;
import io.papermc.paper.registry.event.RegistryEventProvider;
import io.papermc.paper.registry.event.type.RegistryEntryAddConfiguration;
import io.papermc.paper.registry.event.type.RegistryEntryAddEventType;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.Consumer;
import java.util.function.Function;
import java.util.function.Predicate;
import java.util.function.Supplier;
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

    public static class EventType implements LifecycleEventType.Prioritizable, LifecycleEventType.Monitorable {
        private final String name;
        private final List<Registration> registrations = new CopyOnWriteArrayList<>();
        /** What it is about, for types that exist once for every registry. */
        private RegistryKey registry;

        EventType(String name) {
            this.name = name;
        }

        private EventType about(RegistryKey registry) {
            this.registry = registry;
            return this;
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

    public static class Configuration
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

    public static final class EntryAddType extends EventType implements RegistryEntryAddEventType {
        EntryAddType(String name) {
            super(name);
        }

        @Override
        public EntryAddConfiguration newHandler(LifecycleEventHandler handler) {
            return new EntryAddConfiguration(this, handler);
        }
    }

    public static final class EntryAddConfiguration extends Configuration implements RegistryEntryAddConfiguration {
        private Predicate filter = key -> true;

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
            this.filter = filter;
            return this;
        }
    }

    public record CommandsEvent(Commands registrar, ReloadableRegistrarEvent.Cause cause)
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
        fire((EventType) LifecycleEvents.COMMANDS, registration -> ownerType.isInstance(registration.owner), plugin -> {
            before.accept(plugin);
            return event;
        }, "Could not register the commands of ");
    }

    private static void fire(EventType type, Predicate<Registration> wanted, Function<PluginMeta, LifecycleEvent> event,
            String failure) {
        List<Registration> registrations = new ArrayList<>(type.registrations);
        registrations.sort(FIRING_ORDER);
        PluginHost plugins = PluginHost.current();
        for (Registration registration : registrations) {
            if (!wanted.test(registration)) {
                continue;
            }
            PluginMeta plugin = registration.owner.getPluginMeta();
            LifecycleEvent own = event.apply(plugin);
            plugins.activity().enter(plugins.indexOf(plugin), own);
            try {
                registration.configuration.handler.run(own);
            } catch (Throwable e) {
                Logger.getLogger(plugin.getName()).log(Level.SEVERE, failure + plugin.getDisplayName(), e);
            } finally {
                plugins.activity().leave();
            }
        }
    }

    /** The steps in which plugins change the data before anybody uses it. */
    enum Step {
        ADD("entries of registry "), COMPOSE("registry "), TAGS("tags of "), FLAT_TAGS("resolved tags of ");

        private final String prefix;

        Step(String prefix) {
            this.prefix = prefix;
        }

        private String name(RegistryKey registry) {
            return prefix + registry.key().value();
        }
    }

    static void fireDiscovery(Function<PluginMeta, LifecycleEvent> event) {
        fire((EventType) LifecycleEvents.DATAPACK_DISCOVERY, registration -> true, event,
                "Could not take over the datapacks of ");
    }

    static void fire(Step step, RegistryKey<?> registry, LifecycleEvent event) {
        EventType type = TYPES.get(step.name(registry));
        if (type != null) {
            fire(type, registration -> true, plugin -> event, "Could not change the " + step.name(registry) + " for ");
        }
    }

    /** Runs the handlers that want to see this entry, and returns their event, or null when there are none. */
    static <E extends LifecycleEvent> E fireAdd(TypedKey<?> key, Supplier<E> event) {
        EventType type = TYPES.get(Step.ADD.name(key.registryKey()));
        if (type == null) {
            return null;
        }
        Predicate<Registration> wants = registration ->
                ((EntryAddConfiguration) registration.configuration).filter.test(key);
        if (type.registrations.stream().noneMatch(wants)) {
            return null;
        }
        E own = event.get();
        fire(type, wants, plugin -> own, "Could not change " + key.key() + " for ");
        return own;
    }

    /** The registries that somebody wants to change in one of these steps. */
    static Set<RegistryKey<?>> wanted(Step... steps) {
        Set<RegistryKey<?>> registries = new LinkedHashSet<>();
        for (Step step : steps) {
            TYPES.values().stream()
                    .filter(type -> type.registry != null && !type.registrations.isEmpty()
                            && type.name.equals(step.name(type.registry)))
                    .sorted(Comparator.comparing(EventType::name))
                    .forEach(type -> registries.add(type.registry));
        }
        return registries;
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
                return type(Step.TAGS.name(registry)).about(registry);
            }

            @Override
            public LifecycleEventType.Prioritizable postFlatten(RegistryKey registry) {
                return type(Step.FLAT_TAGS.name(registry)).about(registry);
            }
        };
    }

    /** The registry events. Up to 26.3 the API passes a RegistryEventProvider, later a RegistryKey. */
    public static class Registries {
        public static final String SERVICE = "io.papermc.paper.registry.event.RegistryEventTypeProvider";

        private static RegistryKey<?> key(Object registry) {
            return registry instanceof RegistryKey<?> direct
                    ? direct : ((RegistryEventProvider) registry).registryKey();
        }

        public RegistryEntryAddEventType registryEntryAdd(Object registry) {
            RegistryKey<?> key = key(registry);
            return (EntryAddType) TYPES.computeIfAbsent(Step.ADD.name(key), EntryAddType::new).about(key);
        }

        public LifecycleEventType.Prioritizable registryCompose(Object registry) {
            return type(Step.COMPOSE.name(key(registry))).about(key(registry));
        }
    }
}
