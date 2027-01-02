package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.callStatic;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.hasField;
import static gopher.nms.Official.type;

import java.io.PrintStream;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.Executor;
import java.util.function.BiConsumer;

/** The registries of the game, loaded by its own code from the data in the official jar. No server is started. */
final class OfficialData {
    /** A RegistryAccess with everything. */
    final Object access;
    /** The same as a LayeredRegistryAccess. */
    final Object layers;
    /** Present only when bootstrap increased the width of the direct palette. */
    volatile ChunkPalettes palettes;

    private final int initializers;

    @SuppressWarnings("unchecked")
    OfficialData() {
        callStatic(type("SharedConstants"), "tryDetectVersion");
        PrintStream out = System.out;
        PrintStream err = System.err;
        callStatic(type("server.Bootstrap"), "bootStrap");
        System.setOut(out);
        System.setErr(err);

        Class<?> layerType = type("server.RegistryLayer");
        Class<?> loader = type("resources.RegistryDataLoader");
        Class<?> tagLoader = type("tags.TagLoader");
        Object resources = vanillaPack();
        Object initial = callStatic(layerType, "createRegistryAccess");
        List<Object> tags = (List<Object>) callStatic(tagLoader, "loadTagsForExistingRegistries", resources,
                call(initial, "getLayer", constant(layerType, "STATIC")));
        boolean singleWorldLayer = hasField(layerType, "WORLD");
        Object worldLayer = constant(layerType, singleWorldLayer ? "WORLD" : "WORLDGEN");
        Object wanted = constant(loader, singleWorldLayer ? "WORLD_REGISTRIES" : "WORLDGEN_REGISTRIES");
        Object lookups = callStatic(tagLoader, "buildUpdatedLookups",
                call(initial, "getAccessForLoading", worldLayer), tags);
        layers = call(initial, "replaceFrom", worldLayer, List.of(load(loader, resources, lookups, wanted)));
        access = call(layers, "compositeAccess");
        tags.forEach(tag -> call(tag, "apply"));
        Class<?> builtIn = type("core.registries.BuiltInRegistries");
        if (hasField(builtIn, "DATA_COMPONENT_INITIALIZERS")) {
            Object defaults = constant(builtIn, "DATA_COMPONENT_INITIALIZERS");
            List<Object> components = (List<Object>) call(defaults, "build", access);
            components.forEach(component -> call(component, "apply"));
            initializers = ((List<?>) Official.get(defaults, "initializers")).size();
        } else {
            initializers = -1;
        }
    }

    /** New entries missed the initial tag load. Other engines can enumerate their tags
     * as soon as plugins load. Leave any tags already bound by the bootstrapper alone. */
    static Object bindTags(Object entry) {
        Object holder = call(entry, "builtInRegistryHolder");
        if (Official.get(holder, "tags") == null) {
            call(holder, "bindTags", List.of());
        }
        return holder;
    }

    /** Since 26.1 items also defer their components until the registries are ready. Run only
     * the new initializers, without replacing vanilla defaults or a plugin's own binding. */
    void bindItems(Object items, int first, int count) {
        if (first == count) {
            return;
        }
        Set<Object> pending = new HashSet<>();
        for (int id = first; id < count; id++) {
            Object holder = bindTags(call(items, "byId", id));
            if (initializers >= 0 && !(boolean) call(holder, "areComponentsBound")) {
                pending.add(call(holder, "key"));
            }
        }
        if (pending.isEmpty()) {
            return;
        }
        Object defaults = constant(type("core.registries.BuiltInRegistries"), "DATA_COMPONENT_INITIALIZERS");
        List<?> entries = (List<?>) Official.get(defaults, "initializers");
        Object added = create(defaults.getClass());
        for (int i = initializers; i < entries.size(); i++) {
            Object entry = entries.get(i);
            Object key = call(entry, "key");
            if (pending.contains(key)) {
                call(added, "add", key, call(entry, "initializer"));
            }
        }
        // A whole group also binds empty defaults to entries with no initializer in
        // this batch. That would erase the components of every existing item.
        BiConsumer<Object, Object> bind = (holder, components) -> {
            if (pending.remove(call(holder, "key"))) {
                call(holder, "bindComponents", components);
            }
        };
        for (Object group : (List<?>) call(added, "build", access)) {
            if (call(items, "key").equals(call(group, "key"))) {
                call(group, "forEach", bind);
            }
        }
        if (!pending.isEmpty()) {
            throw new IllegalStateException("Missing default components for " + pending.iterator().next());
        }
    }

    private static Object load(Class<?> loader, Object resources, Object lookups, Object wanted) {
        if (Official.hasMethod(loader, "load", 3)) {
            return callStatic(loader, "load", resources, lookups, wanted); // before 26.1
        }
        Executor here = Runnable::run;
        return ((CompletableFuture<?>) callStatic(loader, "load", resources, lookups, wanted, here)).join();
    }

    private static Object vanillaPack() {
        Class<?> packType = type("server.packs.PackResources");
        Object source = callStatic(type("server.packs.repository.ServerPacksSource"), "createVanillaPackSource");
        Object pack = packType.isInstance(source) ? source : call(source, "fullResources");
        return create(type("server.packs.resources.MultiPackResourceManager"),
                constant(type("server.packs.PackType"), "SERVER_DATA"), List.of(pack));
    }
}
