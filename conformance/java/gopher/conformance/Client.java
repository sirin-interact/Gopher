package gopher.conformance;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.stream.Stream;

/** The parts of the vanilla client that turn the configuration of a server into registries. */
final class Client {
    private static final String MULTIPLAYER = "client.multiplayer.";

    private final Object packs = Reflect.construct(Reflect.game(MULTIPLAYER + "KnownPacksManager"));
    private Object access = Reflect.call(Reflect.callStatic(Reflect.game(MULTIPLAYER + "ClientRegistryLayer"), "createRegistryAccess"), "compositeAccess");
    private Object collector = newCollector();
    private List<Object> selected = List.of();

    private static Object newCollector() {
        return Reflect.construct(Reflect.game(MULTIPLAYER + "RegistryDataCollector"));
    }

    void offerPacks(Object packet) {
        selected = List.copyOf((List<?>) Reflect.call(packs, "trySelectingPacks", Reflect.call(packet, "knownPacks")));
    }

    /** Names of the packs that this client takes from an offer. */
    List<String> selected() {
        return selected.stream().map(Client::packName).toList();
    }

    static List<String> packNames(Object packet) {
        return ((List<?>) Reflect.call(packet, "knownPacks")).stream().map(Client::packName).toList();
    }

    private static String packName(Object pack) {
        return Reflect.call(pack, "namespace") + ":" + Reflect.call(pack, "id") + ":" + Reflect.call(pack, "version");
    }

    void addRegistry(Object packet) {
        Reflect.call(collector, "appendContents", Reflect.call(packet, "registry"), Reflect.call(packet, "entries"));
    }

    void addTags(Object packet) {
        Reflect.call(collector, "appendTags", Reflect.call(packet, Reflect.has(packet, "tags") ? "tags" : "getTags"));
    }

    /** Builds the registries like a client that is about to enter the world, and returns their sizes. */
    Map<String, Object> load() throws Exception {
        Object received = collector;
        collector = newCollector();
        try (AutoCloseable resources = (AutoCloseable) Reflect.call(packs, "createResourceManager")) {
            access = Reflect.call(received, "collectGameRegistries", resources, access, false);
        }
        Map<String, Object> sizes = new LinkedHashMap<>();
        for (Object entry : ((Stream<?>) Reflect.call(access, "registries")).toList()) {
            sizes.put(Reflect.call(Reflect.call(entry, "key"), "identifier").toString(), Reflect.call(Reflect.call(entry, "value"), "size"));
        }
        return sizes;
    }

    Object registries() {
        return access;
    }

    /** What the game says about a failure, including the errors of single entries that it hides in a crash report. */
    static String explain(Throwable failure) {
        List<String> causes = new ArrayList<>();
        for (Throwable cause = failure; cause != null; cause = cause.getCause()) {
            causes.add(cause.getClass().getSimpleName() + ": " + cause.getMessage());
            if (Reflect.game("ReportedException").isInstance(cause)) {
                StringBuilder text = new StringBuilder();
                Reflect.call(Reflect.call(cause, "getReport"), "getDetails", text);
                causes.add(text.toString());
            }
        }
        return String.join("; ", causes).replaceAll("\\s+", " ");
    }
}
