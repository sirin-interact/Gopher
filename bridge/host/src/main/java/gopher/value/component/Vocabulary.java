package gopher.value.component;

import gopher.boot.pack.Pack;
import gopher.value.nbt.NbtException;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

/** The names in every registry of the running version, by network id and back. */
public final class Vocabulary {
    private static final String DEFAULT_NAMESPACE = "minecraft:";

    private final Pack pack;
    private final Map<String, Entries> registries = new ConcurrentHashMap<>();

    private record Entries(List<String> names, Map<String, Integer> ids) {}

    public Vocabulary(Pack pack) {
        this.pack = pack;
    }

    /** Reads the names again, which plugins may have changed before there is a game. */
    public void renew() {
        registries.clear();
    }

    private Entries entries(String registry) {
        Entries known = registries.get(registry);
        if (known == null) {
            List<String> names = pack.keys(registry);
            Map<String, Integer> ids = new HashMap<>();
            for (int id = 0; id < names.size(); id++) {
                ids.put(names.get(id), id);
            }
            registries.put(registry, known = new Entries(names, ids));
        }
        return known;
    }

    public List<String> names(String registry) {
        return entries(registry).names;
    }

    /** The network id, or -1. */
    public int id(String registry, String name) {
        return entries(registry).ids.getOrDefault(name, -1);
    }

    String name(String registry, int id) {
        List<String> names = entries(registry).names;
        if (id < 0 || id >= names.size()) {
            throw new NbtException("registry " + registry + " has no entry " + id);
        }
        return names.get(id);
    }

    /** The full name of an entry that exists. */
    String require(String registry, Object value) {
        String name = identifier(value);
        if (id(registry, name) < 0) {
            throw new NbtException("registry " + registry + " has no entry " + name);
        }
        return name;
    }

    boolean hasTag(String registry, String tag) {
        return pack.tags(registry).containsKey(tag);
    }

    /** A valid resource name with its namespace. */
    static String identifier(Object value) {
        if (!(value instanceof String text)) {
            throw unexpected("a name", value);
        }
        int colon = text.indexOf(':');
        String name = colon < 0 ? DEFAULT_NAMESPACE + text : colon == 0 ? DEFAULT_NAMESPACE + text.substring(1) : text;
        int path = name.indexOf(':') + 1;
        for (int i = 0; i < name.length(); i++) {
            char c = name.charAt(i);
            boolean valid = c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.'
                    || c == '/' && i >= path || c == ':' && i == path - 1;
            if (!valid) {
                throw new NbtException("'" + text + "' is not a valid name");
            }
        }
        return name;
    }

    static NbtException unexpected(String wanted, Object value) {
        return new NbtException("expected " + wanted + ", got " + value);
    }
}
