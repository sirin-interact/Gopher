package gopher.boot;

import gopher.boot.launch.ApiLoader;
import gopher.boot.pack.Pack;
import gopher.boot.registry.ElementTraits;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.logging.Logger;

/** Everything the parts of the host share. The API finds its providers statically, so there is one per process. */
public final class HostContext {
    private static volatile HostContext current;

    private final ApiLoader loader;
    private final Synthesizer synthesizer;
    private final ApiVersion version;
    private final Pack pack;
    private final Path serverFolder;
    private final Path pluginFolder;
    private final Logger logger = Logger.getLogger("Gopher");
    private final Map<String, ClassSpec> providers = new LinkedHashMap<>();
    private final Map<String, List<String>> elementTraits = new HashMap<>();
    private final List<String> movedMethods = new ArrayList<>(List.of(MovedMethods.class.getName()));
    private String serverBase = HostServer.class.getName();
    private String unsafeBase = HostUnsafe.class.getName();

    HostContext(ApiLoader loader, Pack pack, Path serverFolder, Path pluginFolder) {
        this.loader = loader;
        this.pack = pack;
        this.serverFolder = serverFolder;
        this.pluginFolder = fromHere(pluginFolder);
        synthesizer = new Synthesizer(loader);
        version = ApiVersion.read(loader);
        current = this;
    }

    public static HostContext current() {
        HostContext context = current;
        if (context == null) {
            throw new IllegalStateException("the plugin host has not been started");
        }
        return context;
    }

    public ApiLoader loader() {
        return loader;
    }

    public Synthesizer synthesizer() {
        return synthesizer;
    }

    public ApiVersion version() {
        return version;
    }

    public Pack pack() {
        return pack;
    }

    public Path serverFolder() {
        return serverFolder;
    }

    public Path pluginFolder() {
        return pluginFolder;
    }

    /**
     * The path as plugins see it. They know theirs as plugins/Name, and some put "./" in front of that to name a database,
     * so with an absolute path they would look for it somewhere else.
     */
    public static Path fromHere(Path path) {
        Path here = Path.of("").toAbsolutePath();
        Path whole = path.toAbsolutePath().normalize();
        return whole.startsWith(here) ? here.relativize(whole) : whole;
    }

    public Logger logger() {
        return logger;
    }

    /**
     * Supplies a service interface of the API. A later call replaces an earlier one. The base only needs methods of the
     * right shape, the generated class adds the interface, so package-private services work too.
     */
    public void provider(String service, String baseClass, String... traits) {
        providers.put(service, providerSpec(service).extending(baseClass).traits(traits));
    }

    /** Supplies a service whose methods all share one generic body. */
    public void genericProvider(String service, String bodyClass) {
        providers.put(service, providerSpec(service).genericBody(bodyClass));
    }

    private static ClassSpec providerSpec(String service) {
        int dot = service.lastIndexOf('.');
        String name = service.substring(0, dot) + ".Gopher" + service.substring(dot + 1).replace("$", "");
        return ClassSpec.named(name).implementing(service);
    }

    /**
     * Implements methods that the API looks for in InternalAPIBridge, but up to 26.1.2 in UnsafeValues. Later calls win
     * over earlier ones, and methods of the two base classes over both.
     */
    public void movedMethods(String... traits) {
        movedMethods.addAll(0, List.of(traits));
    }

    String[] movedMethods() {
        return movedMethods.toArray(String[]::new);
    }

    /** The service interfaces that have a provider and exist in this version of the API. */
    public List<String> services() {
        return providers.keySet().stream().filter(synthesizer::exists).toList();
    }

    void publishProviders() {
        providers.get(ApiBridge.SERVICE).fallbacks(movedMethods());
        providers.forEach((service, spec) -> {
            if (synthesizer.exists(service)) {
                loader.service(service, synthesizer.register(spec));
            }
        });
    }

    /** Adds behaviour to the constants of one registry, such as enchantment. It wins over the common traits. */
    public void elementTraits(String registry, String... traits) {
        elementTraits.computeIfAbsent(registry, ignored -> new ArrayList<>()).addAll(List.of(traits));
    }

    public String[] elementTraits(String registry) {
        List<String> traits = new ArrayList<>(elementTraits.getOrDefault(registry, List.of()));
        traits.add(ElementTraits.class.getName());
        return traits.toArray(String[]::new);
    }

    /** The class behind the server object. It must extend HostServer. */
    public void serverBase(String className) {
        serverBase = className;
    }

    String serverBase() {
        return serverBase;
    }

    /** The class behind Server#getUnsafe. It must extend HostUnsafe. */
    public void unsafeBase(String className) {
        unsafeBase = className;
    }

    String unsafeBase() {
        return unsafeBase;
    }
}
