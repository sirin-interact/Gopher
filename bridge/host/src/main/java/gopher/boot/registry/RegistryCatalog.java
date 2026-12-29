package gopher.boot.registry;

import gopher.boot.HostContext;
import gopher.synth.ClassSpec;
import gopher.synth.HostObject;
import gopher.synth.Synthesizer;
import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.tag.Tag;
import io.papermc.paper.registry.tag.TagKey;
import java.lang.classfile.ClassFile;
import java.lang.classfile.instruction.ConstantInstruction;
import java.lang.classfile.instruction.InvokeInstruction;
import java.lang.reflect.Field;
import java.lang.reflect.Modifier;
import java.lang.reflect.ParameterizedType;
import java.lang.reflect.Type;
import java.util.Arrays;
import java.util.Collection;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.NoSuchElementException;
import java.util.Queue;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.function.Supplier;
import net.kyori.adventure.key.Key;
import org.bukkit.Keyed;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;

/** All registries of the running version. */
public abstract class RegistryCatalog implements RegistryAccess {
    public static final String SERVICE = "io.papermc.paper.registry.RegistryAccess";
    private static final String REGISTRY_CLASS = "gopher.impl.HostRegistry";
    private static final String COMPONENT_TYPES = "io.papermc.paper.datacomponent.DataComponentTypes";
    private static final String COMPONENT_FACTORY = "(Ljava/lang/String;)Lio/papermc/paper/datacomponent/DataComponentType$";
    private static final StackWalker STACK = StackWalker.getInstance();

    /** Constants of these registries are cast to a narrower type while the API initialises. */
    private static final Map<String, String> NARROWER_TYPES = Map.of(
            "block", "org.bukkit.block.BlockType$Typed",
            "item", "org.bukkit.inventory.ItemType$Typed",
            "menu", "org.bukkit.inventory.MenuType$Typed");

    private final Map<RegistryKey<?>, Class<?>> types = new LinkedHashMap<>();
    private final Map<Class<?>, RegistryKey<?>> keys = new HashMap<>();
    private final Map<RegistryKey<?>, HostRegistry<?>> registries = new ConcurrentHashMap<>();
    private final Map<String, Queue<String>> placeholders = new ConcurrentHashMap<>();
    private final HostContext context = HostContext.current();

    public static void install(HostContext context) {
        context.synthesizer().register(ClassSpec.named(REGISTRY_CLASS).extending(HostRegistry.class.getName()));
    }

    protected RegistryCatalog() {
        for (Field field : RegistryKey.class.getFields()) {
            if (field.getType() == RegistryKey.class) {
                Type element = ((ParameterizedType) field.getGenericType()).getActualTypeArguments()[0];
                Class<?> type = (Class<?>) (element instanceof ParameterizedType generic ? generic.getRawType() : element);
                RegistryKey<?> key = keyIn(field);
                types.put(key, type);
                keys.put(type, key);
            }
        }
    }

    private static RegistryKey<?> keyIn(Field field) {
        try {
            return (RegistryKey<?>) field.get(null);
        } catch (IllegalAccessException e) {
            throw new IllegalStateException(e);
        }
    }

    Map<RegistryKey<?>, Class<?>> types() {
        return types;
    }

    /** Names constants of the API that this Minecraft version does not have. */
    void reportPlaceholders() {
        placeholders.forEach((registry, names) -> context.logger().warning("The API names " + names.size()
                + " entries of registry " + registry + " that this Minecraft version does not have, such as "
                + names.peek() + ". They do nothing."));
    }

    @Override
    @SuppressWarnings("unchecked")
    public <T extends Keyed> Registry<T> getRegistry(Class<T> type) {
        RegistryKey<?> key = keys.get(type);
        return key == null ? null : (Registry<T>) registry(key);
    }

    @Override
    @SuppressWarnings("unchecked")
    public <T extends Keyed> Registry<T> getRegistry(RegistryKey<T> key) {
        if (!types.containsKey(key)) {
            throw new NoSuchElementException("No registry " + key.key());
        }
        return (Registry<T>) registry(key);
    }

    HostRegistry<?> registry(RegistryKey<?> key) {
        HostRegistry<?> known = registries.get(key);
        if (known != null) {
            return known;
        }
        // These initialisers may come back here, so their class locks have to be taken before the monitor.
        Synthesizer.initialise(Registry.class);
        if (hasOwnConstants(types.get(key))) {
            Synthesizer.initialise(types.get(key));
        }
        synchronized (registries) {
            known = registries.get(key);
            if (known == null) {
                known = open(key);
                registries.put(key, known);
            }
            return known;
        }
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private HostRegistry<?> open(RegistryKey<?> key) {
        Class<?> type = types.get(key);
        HostRegistry registry = context.synthesizer().create(REGISTRY_CLASS);
        if (hasOwnConstants(type)) {
            Map<NamespacedKey, Object> constants = constantsOf(type);
            registry.open(key, type, constants.keySet(), new ApiConstants(constants));
        } else {
            registry.open(key, type, keysOf(key), new GeneratedElements(registry, key.key().value(), type.getName()));
        }
        return registry;
    }

    /** Reads the registries that datapacks fill again. Only before there is a game. */
    public void renew() {
        registries.forEach((key, registry) -> {
            if (!hasOwnConstants(types.get(key)) && context.pack().isData(key.key().value())) {
                registry.renew(keysOf(key));
            }
        });
    }

    private List<NamespacedKey> keysOf(RegistryKey<?> key) {
        return context.pack().keys(key.key().value()).stream().map(NamespacedKey::fromString).toList();
    }

    /** A tag, which is empty when nobody has made it yet. */
    @SuppressWarnings("unchecked")
    public static <T extends Keyed> Tag<T> tag(TagKey<T> key) {
        Registry<T> registry = RegistryAccess.registryAccess().getRegistry(key.registryKey());
        return registry.hasTag(key) ? registry.getTag(key) : new HostTag<>(key, List.of());
    }

    private static boolean hasOwnConstants(Class<?> type) {
        return type.isEnum() || Modifier.isFinal(type.getModifiers());
    }

    private static Map<NamespacedKey, Object> constantsOf(Class<?> type) {
        Collection<?> values;
        try {
            values = type.isEnum()
                    ? Arrays.asList(type.getEnumConstants())
                    : (Collection<?>) type.getMethod("values").invoke(null);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException("reading constants of " + type.getName(), e);
        }
        Map<NamespacedKey, Object> constants = new LinkedHashMap<>();
        for (Object value : values) {
            try {
                constants.put(((Keyed) value).getKey(), value);
            } catch (IllegalArgumentException keyless) {
                continue;
            }
        }
        return constants;
    }

    static Map<String, Set<String>> tags(String registry) {
        return HostContext.current().pack().tags(registry);
    }

    static Set<String> members(String registry, Key tag) {
        return tags(registry).getOrDefault(tag.asString(), Set.of());
    }

    /** The API already has these as enum constants, the registry only finds them by key. */
    private record ApiConstants(Map<NamespacedKey, Object> constants) implements HostRegistry.Source {
        @Override
        public Class<?> implementation(NamespacedKey key) {
            return Object.class;
        }

        @Override
        public Object create(Class<?> implementation, NamespacedKey key, int id) {
            return constants.get(key);
        }

        @Override
        public boolean allowsUnknown(NamespacedKey key) {
            return false;
        }
    }

    private final class GeneratedElements implements HostRegistry.Source {
        private final HostRegistry<?> registry;
        private final String path;
        private final String type;
        private final String[] traits;
        private final Map<String, String> typePerKey;
        private final Map<Class<?>, Supplier<Object>> factories = new ConcurrentHashMap<>();

        GeneratedElements(HostRegistry<?> registry, String path, String type) {
            this.registry = registry;
            this.path = path;
            this.type = NARROWER_TYPES.getOrDefault(path, type);
            traits = context.elementTraits(path);
            typePerKey = path.equals("data_component_type") ? componentTypes() : Map.of();
        }

        @Override
        public Class<?> implementation(NamespacedKey key) {
            return context.synthesizer().implementationOf(typePerKey.getOrDefault(key.getKey(), type), traits);
        }

        @Override
        public Object create(Class<?> implementation, NamespacedKey key, int id) {
            Object element = factories.computeIfAbsent(implementation, context.synthesizer()::factory).get();
            ((HostObject) element).gopher$state(new Element(registry, key, id));
            return element;
        }

        /** One missing key would poison the whole constants class for good, so the API's own initialisers get a placeholder. */
        @Override
        public boolean allowsUnknown(NamespacedKey key) {
            boolean initialising = STACK.walk(frames -> frames.anyMatch(frame ->
                    frame.getMethodName().equals("<clinit>") && isApiClass(frame.getClassName())));
            if (initialising) {
                placeholders.computeIfAbsent(path, ignored -> new ConcurrentLinkedQueue<>()).add(key.getKey());
            }
            return initialising;
        }

        private static boolean isApiClass(String name) {
            return name.startsWith("org.bukkit.") || name.startsWith("io.papermc.") || name.startsWith("com.destroystokyo.");
        }

        /**
         * Whether a component has a value is only visible in the calls DataComponentTypes makes while it initialises:
         * the names of its constants differ from the keys.
         */
        private Map<String, String> componentTypes() {
            Map<String, String> types = new HashMap<>();
            String[] key = new String[1];
            ClassFile.of().parse(context.loader().classFile(COMPONENT_TYPES)).methods().stream()
                    .filter(method -> method.methodName().equalsString("<clinit>"))
                    .flatMap(method -> method.code().orElseThrow().elementStream())
                    .forEach(instruction -> {
                        if (instruction instanceof ConstantInstruction constant
                                && constant.constantValue() instanceof String text) {
                            key[0] = text;
                        } else if (instruction instanceof InvokeInstruction call
                                && call.type().stringValue().startsWith(COMPONENT_FACTORY)) {
                            String result = call.typeSymbol().returnType().descriptorString();
                            types.put(key[0], result.substring(1, result.length() - 1).replace('/', '.'));
                        }
                    });
            return types;
        }
    }
}
