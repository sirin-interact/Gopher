package gopher.extractor;

import static gopher.extractor.Reflect.asBool;
import static gopher.extractor.Reflect.asInt;
import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.callStatic;
import static gopher.extractor.Reflect.construct;
import static gopher.extractor.Reflect.game;
import static gopher.extractor.Reflect.getStatic;
import static gopher.extractor.Reflect.hasField;

import java.io.IOException;
import java.io.PrintStream;
import java.net.URISyntaxException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Collection;
import java.util.IdentityHashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Optional;
import java.util.TreeMap;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ForkJoinPool;
import java.util.function.Predicate;
import java.util.jar.JarFile;
import java.util.stream.Stream;

/** The game's registries, loaded without a server. */
final class Game {
    private static final String DEFAULT_NAMESPACE = "minecraft:";

    final Class<?> holderType;
    final Class<?> keyType;
    final Class<?> identifierType;
    final Class<?> tagType;
    final Class<?> blockType;
    final Class<?> stateType;

    final Object access;
    final Object layers;
    final Object resources;
    final List<Object> syncedRegistries;
    final Map<String, Object> registries = new LinkedHashMap<>();
    final Object blocks;
    final Object items;
    final Object sounds;
    final Object entityTypes;
    final Object fluids;
    final Object potions;
    final Object origin;
    final Object emptyWorld;

    private final int builtInCount;
    private final Object states;
    private final Map<Object, Object> registryOf = new IdentityHashMap<>();

    @SuppressWarnings("unchecked")
    Game() {
        callStatic(game("SharedConstants"), "tryDetectVersion");
        PrintStream out = System.out;
        PrintStream err = System.err;
        callStatic(game("server.Bootstrap"), "bootStrap");
        System.setOut(out);
        System.setErr(err);

        holderType = game("core.Holder");
        keyType = game("resources.ResourceKey");
        identifierType = game("resources.Identifier");
        tagType = game("tags.TagKey");
        blockType = game("world.level.block.Block");
        stateType = game("world.level.block.state.BlockState");

        Class<?> builtIn = game("core.registries.BuiltInRegistries");
        Class<?> layerType = game("server.RegistryLayer");
        Class<?> loader = game("resources.RegistryDataLoader");
        Class<?> tagLoader = game("tags.TagLoader");
        resources = openVanillaPack();
        Object initial = callStatic(layerType, "createRegistryAccess");
        List<Object> tags = (List<Object>) callStatic(tagLoader, "loadTagsForExistingRegistries", resources,
            call(initial, "getLayer", getStatic(layerType, "STATIC")));
        boolean singleWorldLayer = hasField(layerType, "WORLD");
        Object worldLayer = getStatic(layerType, singleWorldLayer ? "WORLD" : "WORLDGEN");
        Object wanted = getStatic(loader, singleWorldLayer ? "WORLD_REGISTRIES" : "WORLDGEN_REGISTRIES");
        Object lookups = callStatic(tagLoader, "buildUpdatedLookups", call(initial, "getAccessForLoading", worldLayer), tags);
        layers = call(initial, "replaceFrom", worldLayer, List.of(load(lookups, wanted)));
        access = call(layers, "compositeAccess");
        tags.forEach(t -> call(t, "apply"));
        if (hasField(builtIn, "DATA_COMPONENT_INITIALIZERS")) {
            ((List<Object>) call(getStatic(builtIn, "DATA_COMPONENT_INITIALIZERS"), "build", access)).forEach(c -> call(c, "apply"));
        }

        for (Object registry : values(getStatic(builtIn, "REGISTRY"))) {
            registries.put(registryName(registry), registry);
        }
        builtInCount = registries.size();
        TreeMap<String, Object> loaded = new TreeMap<>();
        ((Stream<Object>) call(access, "registries")).forEach(entry -> {
            Object registry = call(entry, "value");
            if (!registries.containsKey(registryName(registry))) {
                loaded.put(registryName(registry), registry);
            }
        });
        registries.putAll(loaded);
        for (Object registry : registries.values()) {
            for (Object value : values(registry)) {
                registryOf.putIfAbsent(value, registry);
            }
        }
        syncedRegistries = (List<Object>) getStatic(loader, "SYNCHRONIZED_REGISTRIES");

        blocks = registry("block");
        items = registry("item");
        sounds = registry("sound_event");
        entityTypes = registry("entity_type");
        fluids = registry("fluid");
        potions = registry("potion");
        states = getStatic(blockType, "BLOCK_STATE_REGISTRY");
        origin = getStatic(game("core.BlockPos"), "ZERO");
        emptyWorld = Reflect.constants(game("world.level.EmptyBlockGetter"))[0];
    }

    private static Object openVanillaPack() {
        Class<?> packType = game("server.packs.PackResources");
        Object source = callStatic(game("server.packs.repository.ServerPacksSource"), "createVanillaPackSource");
        Object pack = packType.isInstance(source) ? source : call(source, "fullResources");
        return construct(game("server.packs.resources.MultiPackResourceManager"), getStatic(game("server.packs.PackType"), "SERVER_DATA"), List.of(pack));
    }

    /** Loads datapack registries; the signature and the result type differ between versions. */
    Object load(Object lookups, Object wanted) {
        Class<?> loader = game("resources.RegistryDataLoader");
        Object result;
        try {
            result = callStatic(loader, "load", resources, lookups, wanted, ForkJoinPool.commonPool());
        } catch (Reflect.Missing e) {
            result = callStatic(loader, "load", resources, lookups, wanted);
        }
        return result instanceof CompletableFuture<?> future ? future.join() : result;
    }

    static String shortName(String id) {
        return id.startsWith(DEFAULT_NAMESPACE) ? id.substring(DEFAULT_NAMESPACE.length()) : id;
    }

    static String keyId(Object resourceKey) {
        return call(resourceKey, "identifier").toString();
    }

    static String keyName(Object resourceKey) {
        return shortName(keyId(resourceKey));
    }

    static String registryName(Object registryOrData) {
        return keyName(call(registryOrData, "key"));
    }

    static List<Object> values(Object registry) {
        List<Object> out = new ArrayList<>();
        ((Iterable<?>) registry).forEach(out::add);
        return out;
    }

    static int id(Object registry, Object value) {
        return asInt(call(registry, "getId", value));
    }

    static String key(Object registry, Object value) {
        Object key = call(registry, "getKey", value);
        return key == null ? null : key.toString();
    }

    static String name(Object registry, Object value) {
        return shortName(key(registry, value));
    }

    static Object holderValue(Object holder) {
        return call(holder, "value");
    }

    static String holderId(Object holder) {
        return ((Optional<?>) call(holder, "unwrapKey")).map(Game::keyId).orElse(null);
    }

    static String optionalKeyName(Object optionalKey) {
        return ((Optional<?>) optionalKey).map(Game::keyName).orElse("");
    }

    static String enumName(Object constant) {
        try {
            return (String) call(constant, "getSerializedName");
        } catch (Reflect.Missing e) {
            return lowerName(constant);
        }
    }

    static String lowerName(Object constant) {
        return ((Enum<?>) constant).name().toLowerCase(Locale.ROOT);
    }

    static List<String> features(Object element) {
        Object flags = call(element, "requiredFeatures");
        List<String> out = new ArrayList<>();
        for (Object id : (Collection<?>) call(featureRegistry(), "toNames", flags)) {
            String name = shortName(id.toString());
            if (!name.equals("vanilla")) {
                out.add(name);
            }
        }
        return out;
    }

    static Object allFeatures() {
        return call(featureRegistry(), "allFlags");
    }

    private static Object featureRegistry() {
        return getStatic(game("world.flag.FeatureFlags"), "REGISTRY");
    }

    static Object newRandom() {
        return callStatic(game("util.RandomSource"), "create");
    }

    Object registry(String name) {
        Object registry = registries.get(name);
        if (registry == null) {
            throw new Reflect.Missing("registry " + name);
        }
        return registry;
    }

    boolean isBuiltIn(String registry) {
        return new ArrayList<>(registries.keySet()).indexOf(registry) < builtInCount;
    }

    /** Null when the version has no such entry. */
    Object value(Object registry, String name) {
        return call(registry, "getValue", callStatic(identifierType, "withDefaultNamespace", name));
    }

    /** Full id of a registered object, or null. */
    String keyOf(Object value) {
        Object registry = registryOf.get(value);
        return registry == null ? null : key(registry, value);
    }

    List<Object> tagged(Object registry, Object tag) {
        List<Object> out = new ArrayList<>();
        for (Object holder : (Iterable<?>) call(registry, "getTagOrEmpty", tag)) {
            out.add(holderValue(holder));
        }
        return out;
    }

    static List<Integer> ids(Object registry, Iterable<?> values) {
        List<Integer> out = new ArrayList<>();
        values.forEach(v -> out.add(id(registry, v)));
        out.sort(null);
        return out;
    }

    static List<Integer> matching(Object registry, Predicate<Object> test) {
        return ids(registry, values(registry).stream().filter(test).toList());
    }

    int stateCount() {
        return asInt(call(states, "size"));
    }

    Object state(int id) {
        return call(states, "byId", id);
    }

    int stateId(Object state) {
        return id(states, state);
    }

    static Object defaultState(Object block) {
        return call(block, "defaultBlockState");
    }

    Object defaultStateOf(String block) {
        return defaultState(value(blocks, block));
    }

    static List<?> statesOf(Object block) {
        return (List<?>) call(call(block, "getStateDefinition"), "getPossibleStates");
    }

    static Object property(Object state, String name) {
        for (Object p : (Collection<?>) call(state, "getProperties")) {
            if (call(p, "getName").equals(name)) {
                return p;
            }
        }
        throw new Reflect.Missing("property " + name + " of " + state);
    }

    /** One more than the network id; 0 stands for no sound. */
    int soundReference(Object sound) {
        Object s = sound instanceof Optional<?> o ? o.orElse(null) : sound;
        if (s == null) {
            return 0;
        }
        return id(sounds, holderType.isInstance(s) ? holderValue(s) : s) + 1;
    }

    int namedSound(String name) {
        return soundReference(value(sounds, name));
    }

    /** The item of a stack or stack template, or null for an empty stack. */
    static Object itemOf(Object stack) {
        if (game("world.item.ItemStack").isInstance(stack)) {
            return asBool(call(stack, "isEmpty")) ? null : call(stack, "getItem");
        }
        return holderValue(call(stack, "item"));
    }

    Object component(Object item, String component) {
        Object type = value(registry("data_component_type"), component);
        return type == null ? null : call(call(item, "components"), "get", type);
    }

    static Path jarPath() {
        try {
            return Path.of(game("SharedConstants").getProtectionDomain().getCodeSource().getLocation().toURI());
        } catch (URISyntaxException e) {
            throw new IllegalStateException(e);
        }
    }

    static TreeMap<String, String> dataFiles(String prefix) throws IOException {
        TreeMap<String, String> out = new TreeMap<>();
        try (JarFile jar = new JarFile(jarPath().toFile())) {
            for (var entry : (Iterable<java.util.jar.JarEntry>) jar.stream()::iterator) {
                if (entry.getName().startsWith(prefix) && entry.getName().endsWith(".json")) {
                    out.put(entry.getName(), new String(jar.getInputStream(entry).readAllBytes(), StandardCharsets.UTF_8));
                }
            }
        }
        return out;
    }
}
