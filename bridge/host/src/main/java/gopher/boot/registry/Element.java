package gopher.boot.registry;

import com.google.gson.JsonObject;
import gopher.boot.HostContext;
import gopher.synth.HostObject;
import java.util.Locale;
import org.bukkit.NamespacedKey;

/** State behind every registry-backed API constant. */
public final class Element {
    private final HostRegistry<?> registry;
    private final NamespacedKey key;
    private int id;
    private JsonObject definition;
    private String name;
    private String constantName;

    Element(HostRegistry<?> registry, NamespacedKey key, int id) {
        this.registry = registry;
        this.key = key;
        this.id = id;
    }

    public static Element of(Object constant) {
        return HostObject.stateOf(constant);
    }

    public NamespacedKey key() {
        return key;
    }

    /** The key as text, which takes a while to put together. */
    public String name() {
        String known = name;
        if (known == null) {
            name = known = key.toString();
        }
        return known;
    }

    /** How a constant of an enum with this key would be called. */
    String constantName() {
        String known = constantName;
        if (known == null) {
            constantName = known = key.getKey().toUpperCase(Locale.ROOT).replace('.', '_').replace('/', '_');
        }
        return known;
    }

    /** Registry path without namespace, such as worldgen/biome. */
    public String registry() {
        return registry.path();
    }

    /** Network id, or -1 for a constant that this Minecraft version does not have. */
    public int id() {
        return id;
    }

    /** Datapacks of plugins move entries that were there before. */
    synchronized void renew(int id) {
        this.id = id;
        definition = null;
    }

    /** The datapack definition, empty for built-in registries. */
    public synchronized JsonObject definition() {
        if (definition == null) {
            definition = HostContext.current().pack().element(registry(), name());
        }
        return definition;
    }
}
