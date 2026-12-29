package gopher.boot.pack;

import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeSet;
import java.util.concurrent.ConcurrentHashMap;

/** The data of the running Minecraft version: static tables, then the vanilla datapack, then the datapacks of the server. */
public final class Pack {
    private static final String DEFAULT_NAMESPACE = "minecraft:";
    private static final String JSON = ".json";

    private final PackTables tables;
    /** Of the game, and then of the server. Nobody changes the lists once others can see them. */
    private volatile List<Datapack> datapacks = List.of();
    private volatile Set<String> namespaces = Set.of();
    /** The entries of registries, which stay as they were at the start when the datapacks change. */
    private final Map<String, List<String>> fixed = new ConcurrentHashMap<>();
    private final Map<String, List<String>> registries = new HashMap<>();
    private final Map<String, Map<String, Set<String>>> tags = new ConcurrentHashMap<>();

    /** Reads the archives in the order in which they were concatenated. Each one knows its own length. */
    public static Pack parse(byte[] archives) {
        ByteBuffer buffer = ByteBuffer.wrap(archives).order(ByteOrder.LITTLE_ENDIAN);
        if (!PackTables.startsAt(buffer, 0)) {
            throw new IllegalArgumentException("not a version pack");
        }
        int position = checkedLength(PackTables.length(buffer, 0), buffer, 0);
        Pack pack = new Pack(new PackTables(buffer.slice(0, position)));
        while (position < buffer.capacity()) {
            if (!Datapack.startsAt(buffer, position)) {
                throw new IllegalArgumentException("no datapack bundle at offset " + position);
            }
            int length = checkedLength(Datapack.length(buffer, position), buffer, position);
            pack.add(new Datapack(buffer.slice(position, length)));
            position += length;
        }
        return pack;
    }

    private static int checkedLength(int length, ByteBuffer buffer, int position) {
        if (length <= 0 || length > buffer.capacity() - position) {
            throw new IllegalArgumentException("version pack is truncated at offset " + position);
        }
        return length;
    }

    private Pack(PackTables tables) {
        this.tables = tables;
        PackTables.Table registry = tables.table("registry");
        String[] names = registry.strings("name");
        String[][] entries = registry.stringLists("entries");
        for (int i = 0; i < names.length; i++) {
            List<String> keys = new ArrayList<>(entries[i].length);
            for (String entry : entries[i]) {
                keys.add(qualified(entry));
            }
            registries.put(names[i], keys);
        }
    }

    private void add(Datapack datapack) {
        List<Datapack> all = new ArrayList<>(datapacks);
        all.add(datapack);
        use(all);
    }

    private void use(List<Datapack> all) {
        Set<String> spaces = new TreeSet<>();
        for (Datapack each : all) {
            for (String path : each.paths()) {
                String[] parts = path.split("/", 3);
                if (parts.length == 3 && parts[0].equals("data")) {
                    spaces.add(parts[1]);
                }
            }
        }
        namespaces = spaces;
        datapacks = all;
        tags.clear();
    }

    /** Takes over other datapacks of the server while it runs. */
    public synchronized void renew(byte[] bundle) {
        if (fixed.isEmpty()) {
            registries.keySet().forEach(name -> fixed.put(name, keys(name)));
        }
        use(List.of(datapacks.getFirst(), new Datapack(ByteBuffer.wrap(bundle))));
    }

    public PackTables tables() {
        return tables;
    }

    private static String qualified(String key) {
        return key.indexOf(':') < 0 ? DEFAULT_NAMESPACE + key : key;
    }

    /** Keys in the order of their network ids. Entries that only a server datapack has follow at the end, by name. */
    public List<String> keys(String registry) {
        List<String> settled = fixed.get(registry);
        if (settled != null) {
            return settled;
        }
        List<String> keys = registries.getOrDefault(registry, List.of());
        Set<String> known = new LinkedHashSet<>(keys);
        known.addAll(filesOf(registry));
        return List.copyOf(known);
    }

    private Collection<String> filesOf(String registry) {
        Set<String> keys = new TreeSet<>();
        for (String namespace : namespaces) {
            collect("data/" + namespace + "/" + registry + "/", namespace, keys);
        }
        return keys;
    }

    private void collect(String folder, String namespace, Set<String> into) {
        for (Datapack datapack : datapacks) {
            for (String path : datapack.list(folder)) {
                if (path.endsWith(JSON)) {
                    into.add(namespace + ":" + path.substring(folder.length(), path.length() - JSON.length()));
                }
            }
        }
    }

    /** The definition of a data-driven entry, or an empty object. */
    public JsonObject element(String registry, String key) {
        int colon = key.indexOf(':');
        String path = "data/" + key.substring(0, colon) + "/" + registry + "/" + key.substring(colon + 1) + JSON;
        for (Datapack datapack : datapacks.reversed()) {
            byte[] content = datapack.read(path);
            if (content != null) {
                return parse(path, content).getAsJsonObject();
            }
        }
        return new JsonObject();
    }

    private static JsonElement parse(String path, byte[] content) {
        try {
            return JsonParser.parseString(new String(content, StandardCharsets.UTF_8));
        } catch (RuntimeException e) {
            throw new IllegalArgumentException("datapack file " + path + " is not valid JSON", e);
        }
    }

    /** All tags of a registry with their members, nested tags resolved. */
    public Map<String, Set<String>> tags(String registry) {
        return tags.computeIfAbsent(registry, this::resolveTags);
    }

    private Map<String, Set<String>> resolveTags(String registry) {
        Set<String> names = new TreeSet<>();
        Map<String, List<String>> declared = new HashMap<>();
        for (String namespace : namespaces) {
            String folder = "data/" + namespace + "/tags/" + registry + "/";
            Set<String> own = new TreeSet<>();
            collect(folder, namespace, own);
            for (String name : own) {
                declared.put(name, entries(folder + name.substring(namespace.length() + 1) + JSON));
            }
            names.addAll(own);
        }
        Map<String, Set<String>> resolved = new LinkedHashMap<>();
        names.forEach(name -> resolve(name, declared, resolved));
        return resolved;
    }

    private List<String> entries(String path) {
        List<String> entries = new ArrayList<>();
        for (Datapack datapack : datapacks) {
            byte[] content = datapack.read(path);
            if (content == null) {
                continue;
            }
            JsonObject tag = parse(path, content).getAsJsonObject();
            if (tag.has("replace") && tag.get("replace").getAsBoolean()) {
                entries.clear();
            }
            for (JsonElement value : tag.getAsJsonArray("values")) {
                entries.add(value.isJsonObject() ? value.getAsJsonObject().get("id").getAsString() : value.getAsString());
            }
        }
        return entries;
    }

    private static Set<String> resolve(
            String name, Map<String, List<String>> declared, Map<String, Set<String>> resolved) {
        Set<String> members = resolved.get(name);
        if (members != null) {
            return members;
        }
        members = new LinkedHashSet<>();
        resolved.put(name, members);
        for (String entry : declared.getOrDefault(name, List.of())) {
            if (entry.startsWith("#")) {
                members.addAll(resolve(qualified(entry.substring(1)), declared, resolved));
            } else {
                members.add(qualified(entry));
            }
        }
        return members;
    }
}
