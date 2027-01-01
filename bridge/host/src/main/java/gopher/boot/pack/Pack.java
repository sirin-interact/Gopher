package gopher.boot.pack;

import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Comparator;
import java.util.HashSet;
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
    private static final String TAG = "#";

    private final PackTables tables;
    /** Of the game, and then of the server. Nobody changes the lists once others can see them. */
    private volatile List<Datapack> datapacks = List.of();
    private volatile Set<String> namespaces = Set.of();
    /** The entries of registries, which stay as they were at the start when the datapacks change. */
    private final Map<String, List<String>> fixed = new ConcurrentHashMap<>();
    private final Map<String, List<String>> registries = new ConcurrentHashMap<>();
    private final Set<String> data = new HashSet<>();
    private final Map<String, Map<String, Set<String>>> tags = new ConcurrentHashMap<>();

    /** Reads the archives in the order in which they were concatenated. Each one knows its own length. */
    public static Pack parse(byte[] archives) {
        ByteBuffer buffer = ByteBuffer.wrap(archives).order(ByteOrder.LITTLE_ENDIAN);
        if (!startsAt(buffer, 0, PackTables.MAGIC, PackTables.HEADER)) {
            throw new IllegalArgumentException("not a version pack");
        }
        int position = checkedLength(PackTables.length(buffer, 0), buffer, 0);
        Pack pack = new Pack(new PackTables(buffer.slice(0, position)));
        while (position < buffer.capacity()) {
            if (!startsAt(buffer, position, Datapack.MAGIC, Datapack.HEADER)) {
                throw new IllegalArgumentException("no datapack bundle at offset " + position);
            }
            int length = checkedLength(Datapack.length(buffer, position), buffer, position);
            pack.add(new Datapack(buffer.slice(position, length)));
            position += length;
        }
        return pack;
    }

    private static boolean startsAt(ByteBuffer archives, int position, int magic, int header) {
        return archives.remaining() - position >= header && archives.getInt(position) == magic;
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
        int[] builtin = registry.has("builtin") ? registry.ints("builtin") : new int[names.length];
        for (int i = 0; i < names.length; i++) {
            List<String> keys = new ArrayList<>(entries[i].length);
            for (String entry : entries[i]) {
                keys.add(qualified(entry));
            }
            registries.put(names[i], List.copyOf(keys));
            if (builtin[i] == 0) {
                data.add(names[i]);
            }
        }
    }

    /** Whether datapacks may add entries. */
    public boolean isData(String registry) {
        return data.contains(registry);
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

    /** Before there is a game: these bundles come after the files of the game, and may add entries to registries. */
    public synchronized void begin(List<byte[]> bundles) {
        List<Datapack> all = new ArrayList<>(List.of(datapacks.getFirst()));
        bundles.forEach(bundle -> all.add(new Datapack(ByteBuffer.wrap(bundle))));
        use(all);
    }

    /** Takes over other datapacks of the server while it runs. */
    public synchronized void renew(byte[] bundle) {
        if (fixed.isEmpty()) {
            registries.keySet().forEach(name -> fixed.put(name, keys(name)));
        }
        use(List.of(datapacks.getFirst(), new Datapack(ByteBuffer.wrap(bundle))));
    }

    /** Only an explicit registration can extend these built-in registries. Datapacks supply their tags. */
    public void append(String registry, List<String> more) {
        if (more.isEmpty()) {
            return;
        }
        List<String> all = new ArrayList<>(registries.get(registry));
        Set<String> seen = new HashSet<>(all);
        for (String name : more) {
            if (!seen.add(name)) {
                throw new IllegalArgumentException(registry + " already has " + name);
            }
            all.add(name);
        }
        registries.put(registry, List.copyOf(all));
    }

    public PackTables tables() {
        return tables;
    }

    /** Keys may leave out the usual namespace. */
    public static String qualified(String key) {
        return key.indexOf(':') < 0 ? DEFAULT_NAMESPACE + key : key;
    }

    /** Keys in the order of their network ids. Entries that only a server datapack has follow at the end, by the path of their file. */
    public List<String> keys(String registry) {
        List<String> settled = fixed.get(registry);
        if (settled != null) {
            return settled;
        }
        List<String> keys = registries.getOrDefault(registry, List.of());
        if (registry.equals("block") || registry.equals("item")) {
            return keys;
        }
        Set<String> known = new LinkedHashSet<>(keys);
        known.addAll(filesOf(registry));
        return List.copyOf(known);
    }

    private Collection<String> filesOf(String registry) {
        Set<String> keys = new TreeSet<>(Comparator.comparing(key -> path(registry, key)));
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

    /** The file of an entry, or with tags/ in front of the registry, of a tag. */
    public static String path(String registry, String key) {
        int colon = key.indexOf(':');
        return "data/" + key.substring(0, colon) + "/" + registry + "/" + key.substring(colon + 1) + JSON;
    }

    /** The definition of a data-driven entry, or an empty object. */
    public JsonObject element(String registry, String key) {
        String path = path(registry, key);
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

    /** One line of a tag. The name of another tag begins with #. */
    public record Line(String name, boolean required) {}

    /** The lines of all tags of a registry. */
    public Map<String, List<Line>> lines(String registry) {
        Set<String> names = new TreeSet<>();
        for (String namespace : namespaces) {
            collect("data/" + namespace + "/tags/" + registry + "/", namespace, names);
        }
        Map<String, List<Line>> declared = new LinkedHashMap<>();
        names.forEach(name -> declared.put(name, entries(path("tags/" + registry, name))));
        return declared;
    }

    private Map<String, Set<String>> resolveTags(String registry) {
        Map<String, List<Line>> declared = lines(registry);
        Map<String, Set<String>> resolved = new LinkedHashMap<>();
        declared.keySet().forEach(name -> resolve(name, declared, resolved));
        return resolved;
    }

    private List<Line> entries(String path) {
        List<Line> entries = new ArrayList<>();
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
                JsonObject detailed = value.isJsonObject() ? value.getAsJsonObject() : null;
                String name = detailed == null ? value.getAsString() : detailed.get("id").getAsString();
                boolean required = detailed == null || !detailed.has("required") || detailed.get("required").getAsBoolean();
                entries.add(new Line(name.startsWith(TAG) ? TAG + qualified(name.substring(1)) : qualified(name), required));
            }
        }
        return entries;
    }

    private static Set<String> resolve(
            String name, Map<String, List<Line>> declared, Map<String, Set<String>> resolved) {
        Set<String> members = resolved.get(name);
        if (members != null) {
            return members;
        }
        members = new LinkedHashSet<>();
        resolved.put(name, members);
        for (Line entry : declared.getOrDefault(name, List.of())) {
            if (entry.name.startsWith(TAG)) {
                members.addAll(resolve(entry.name.substring(1), declared, resolved));
            } else {
                members.add(entry.name);
            }
        }
        return members;
    }
}
