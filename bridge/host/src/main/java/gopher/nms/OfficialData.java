package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.callStatic;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.hasField;
import static gopher.nms.Official.type;

import java.io.PrintStream;
import java.util.List;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.Executor;

/** The registries of the game, loaded by its own code from the data in the official jar. No server is started. */
final class OfficialData {
    /** A RegistryAccess with everything. */
    final Object access;
    /** The same as a LayeredRegistryAccess. */
    final Object layers;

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
            List<Object> components = (List<Object>) call(constant(builtIn, "DATA_COMPONENT_INITIALIZERS"), "build", access);
            components.forEach(component -> call(component, "apply"));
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
