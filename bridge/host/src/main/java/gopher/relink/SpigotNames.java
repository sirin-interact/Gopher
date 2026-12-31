package gopher.relink;

import gopher.nms.Differences;
import gopher.synth.ClassIndex;
import gopher.synth.ClassInfo;
import java.io.IOException;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardCopyOption;
import java.nio.file.StandardOpenOption;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeSet;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Consumer;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.jar.Manifest;
import java.util.logging.Level;
import java.util.logging.Logger;
import java.util.stream.Stream;

/**
 * What server internals are called on Spigot before 26.1, where everybody took the names of Mojang. The names belong to
 * others, so they are not a part of Gopher: they come from the server jar that Paper made on the machine of the operator.
 */
public final class SpigotNames {
    private static final String FOLDER = ".gopher/names";
    private static final String ENTRY = "META-INF/mappings/reobf.tiny";
    private static final String HEADER = "tiny\t2\t0\tmojang\tspigot\n";
    private static final String NAMESPACE = "paperweight-mappings-namespace";
    private static final String OFFICIAL = "net/minecraft/";
    private static final String CRAFT = "org/bukkit/craftbukkit/";
    private static final String END_OF_NAME = ";<>.:(";

    private static final Set<String> MISSED = ConcurrentHashMap.newKeySet();
    private static volatile Source source;

    /** Reads the names when somebody needs them. */
    private static final class Source {
        private final Path folder;
        private final Logger logger;
        private boolean read;
        private SpigotNames names;

        Source(Path folder, Logger logger) {
            this.folder = folder;
            this.logger = logger;
        }

        synchronized SpigotNames get() {
            if (!read) {
                read = true;
                names = find(folder, System.getProperty("gopher.version"), Differences.spigotPlace().replace('.', '/'), logger);
            }
            return names;
        }
    }

    /**
     * The names of members by those that Spigot has for them. Methods are listed with their parameters, and fields both alone
     * and with their type, because a class may use a name again that something above it has for a field of another type.
     */
    private record Members(Map<String, String> fields, Map<String, String> methods) {
        static final Members NONE = new Members(Map.of(), Map.of());
    }

    /** The start of the names of all classes of CraftBukkit, with slashes. */
    private final String place;
    private final byte[] text;
    /** Classes with another name here, by the one that Spigot has for them. */
    private final Map<String, String> types = new HashMap<>();
    /** Where the members of each class begin in the text. Negative when Spigot calls the class in another way. */
    private final Map<String, Integer> places = new HashMap<>();
    private final Map<String, Members> members = new ConcurrentHashMap<>();

    private SpigotNames(byte[] text, String place) throws IOException {
        this.text = text;
        this.place = place;
        if (text.length < HEADER.length() || !read(0, HEADER.length()).equals(HEADER)) {
            throw new IOException("these are not the names of Spigot and Mojang in a form that is known here");
        }
        for (int at = HEADER.length(); at < text.length;) {
            int end = find('\n', at);
            if (text[at] == 'c') {
                int tab = find('\t', at + 2);
                String here = read(at + 2, tab);
                String there = read(tab + 1, end);
                boolean same = here.equals(there);
                places.put(here, same ? end + 1 : -end - 1);
                if (!same) {
                    types.put(there, here);
                }
            }
            at = end + 1;
        }
        if (types.keySet().stream().noneMatch(name -> name.startsWith(place))) {
            throw new IOException("these names are for another version of Minecraft");
        }
    }

    static SpigotNames of(String text, String place) throws IOException {
        return new SpigotNames(text.getBytes(StandardCharsets.ISO_8859_1), place);
    }

    private int find(char wanted, int from) {
        int at = from;
        while (at < text.length && text[at] != wanted) {
            at++;
        }
        return at;
    }

    private String read(int from, int to) {
        return new String(text, from, to - from, StandardCharsets.ISO_8859_1);
    }

    /** Where to look for the names once a plugin needs them. */
    public static void prepare(Path serverFolder, Logger logger) {
        source = Differences.spigotPlace() == null ? null : new Source(serverFolder, logger);
    }

    static void use(SpigotNames names) {
        Source known = new Source(null, null);
        known.read = true;
        known.names = names;
        source = names == null ? null : known;
    }

    /** The names, or null when nobody has them or this version needs none. */
    static SpigotNames here() {
        Source current = source;
        return current == null ? null : current.get();
    }

    /** Whether this version of the game had names of its own on Spigot. */
    static boolean mayExist() {
        return source != null;
    }

    /** Whether a plugin may need them on this version. */
    public static boolean concern(JarFile plugin) throws IOException {
        return source != null && isForeign(plugin);
    }

    /** Whether the classes of a plugin use the names of Spigot, by the rule of Paper. */
    static boolean isForeign(JarFile plugin) throws IOException {
        Manifest manifest = plugin.getManifest();
        String namespace = manifest == null ? null : manifest.getMainAttributes().getValue(NAMESPACE);
        return namespace == null ? plugin.getJarEntry("paper-plugin.yml") == null : namespace.equalsIgnoreCase("spigot");
    }

    /** What the names were read from before comes first, then what a Paper server left here, then what somebody brought. */
    static SpigotNames find(Path folder, String version, String place, Logger logger) {
        Path own = folder.resolve(FOLDER);
        Path kept = own.resolve(version + ".tiny");
        try {
            if (Files.exists(kept)) {
                return new SpigotNames(Files.readAllBytes(kept), place);
            }
        } catch (IOException | RuntimeException e) {
            logger.log(Level.WARNING, "Cannot use " + kept, e);
        }
        for (Path directory : List.of(folder.resolve("versions").resolve(version), own, folder)) {
            for (Path jar : jars(directory)) {
                try {
                    byte[] text = content(jar);
                    if (text != null) {
                        SpigotNames names = new SpigotNames(text, place);
                        keep(text, kept, logger);
                        return names;
                    }
                } catch (IOException | RuntimeException e) {
                    logger.log(Level.FINE, "No names from " + jar, e);
                }
            }
        }
        return null;
    }

    private static List<Path> jars(Path folder) {
        if (!Files.isDirectory(folder)) {
            return List.of();
        }
        try (Stream<Path> files = Files.list(folder)) {
            return files.filter(file -> file.toString().endsWith(".jar")).sorted().toList();
        } catch (IOException e) {
            return List.of();
        }
    }

    private static byte[] content(Path file) throws IOException {
        try (JarFile jar = new JarFile(file.toFile(), false)) {
            JarEntry entry = jar.getJarEntry(ENTRY);
            if (entry == null) {
                return null;
            }
            try (InputStream in = jar.getInputStream(entry)) {
                return in.readAllBytes();
            }
        }
    }

    /** The plugins go on working when somebody tidies up what Paper left behind. */
    private static void keep(byte[] text, Path file, Logger logger) {
        try {
            Files.createDirectories(file.getParent());
            Path part = Files.createTempFile(file.getParent(), "names", ".part");
            try {
                Files.write(part, text, StandardOpenOption.WRITE, StandardOpenOption.SYNC);
                Files.move(part, file, StandardCopyOption.REPLACE_EXISTING);
            } finally {
                Files.deleteIfExists(part);
            }
        } catch (IOException e) {
            logger.log(Level.WARNING, "Cannot write " + file, e);
        }
    }

    /** Whether a class file has any names of internals, also in texts. */
    static boolean areInternalsIn(byte[] classFile) {
        String all = new String(classFile, StandardCharsets.ISO_8859_1);
        return all.contains(OFFICIAL) || all.contains("net.minecraft.") || all.contains("craftbukkit");
    }

    /** Whether a class cannot work without the names, which is so for all that link to CraftBukkit under the name of Spigot. */
    static boolean areNeeded(byte[] classFile) {
        return ConstantPool.mentions(classFile, Differences.spigotPlace().replace('.', '/'));
    }

    static void missedBy(Path plugin) {
        MISSED.add(plugin.getFileName().toString());
    }

    /** Says which plugins lack the names, all of them at once. Server thread only. */
    public static void tell(Logger logger) {
        if (MISSED.isEmpty()) {
            return;
        }
        List<String> plugins = new ArrayList<>(new TreeSet<>(MISSED));
        MISSED.removeAll(plugins);
        String version = System.getProperty("gopher.version");
        logger.warning("These plugins will not work or only in part, because they have the names of Spigot for server internals: "
                + String.join(", ", plugins) + ". To have them translated, copy the file versions/" + version + "/paper-" + version
                + ".jar from a folder in which Paper " + version + " has been started into "
                + FOLDER + " and restart");
    }

    /** What a class is called here. */
    String type(String name) {
        String now = types.get(name);
        if (now != null) {
            return now;
        }
        return name.startsWith(place) ? CRAFT + name.substring(place.length()) : name;
    }

    /** A quick look at a whole class file. */
    boolean areIn(byte[] classFile) {
        String all = new String(classFile, StandardCharsets.ISO_8859_1);
        return all.contains(OFFICIAL) || all.contains(place);
    }

    String renamed(String text) {
        return renamed(text, type -> { });
    }

    /** Changes the names of classes in a name, a descriptor or a signature. The observer sees each of them as it was. */
    String renamed(String text, Consumer<String> observer) {
        StringBuilder changed = null;
        int done = 0;
        for (int at = next(text, 0); at >= 0; at = next(text, at + 1)) {
            if (at > 0 && text.charAt(at - 1) != 'L') {
                continue;
            }
            int end = at;
            while (end < text.length() && END_OF_NAME.indexOf(text.charAt(end)) < 0) {
                end++;
            }
            String type = text.substring(at, end);
            observer.accept(type);
            String now = type(type);
            if (!now.equals(type)) {
                changed = changed == null ? new StringBuilder() : changed;
                changed.append(text, done, at).append(now);
                done = end;
            }
        }
        return changed == null ? text : changed.append(text, done, text.length()).toString();
    }

    private int next(String text, int from) {
        int official = text.indexOf(OFFICIAL, from);
        int craft = text.indexOf(place, from);
        return official < 0 || craft >= 0 && craft < official ? craft : official;
    }

    /** Whether a class has this name here. */
    boolean isHere(String type) {
        return places.containsKey(type);
    }

    /** Whether only Spigot has a class of this name. */
    boolean isSpigots(String type) {
        return types.containsKey(type) && !places.containsKey(type);
    }

    /** Whether Spigot has no class of this name, but a class like this under another one. */
    boolean isMojangs(String type) {
        return places.getOrDefault(type, 0) < 0 && !types.containsKey(type);
    }

    /** Whether a class can have members with other names, by its name here. */
    boolean concerns(String type) {
        return places.containsKey(type) || type.startsWith(CRAFT);
    }

    private Members members(String type) {
        return places.containsKey(type) ? members.computeIfAbsent(type, this::parse) : Members.NONE;
    }

    /** A line has a kind, a descriptor, the name here and the one of Spigot. */
    private Members parse(String type) {
        Map<String, String> fields = new HashMap<>();
        Map<String, String> methods = new HashMap<>();
        for (int at = Math.abs(places.get(type)); at < text.length && text[at] == '\t';) {
            int end = find('\n', at);
            if (text[at + 1] != '\t') {
                String[] line = read(at + 1, end).split("\t");
                if (line[0].equals("f")) {
                    fields.putIfAbsent(line[3], line[2]);
                    fields.put(line[3] + line[1], line[2]);
                } else {
                    methods.putIfAbsent(line[3] + line[1].substring(0, line[1].indexOf(')') + 1), line[2]);
                }
            }
            at = end + 1;
        }
        return new Members(fields, methods);
    }

    /** What the class itself calls its field here, or null. The key is the name, with or without the descriptor. */
    String field(String type, String key) {
        return members(type).fields.get(key);
    }

    /** What the class itself calls its method here, or null. The key is the name with the parameters. */
    String method(String type, String key) {
        return members(type).methods.get(key);
    }

    /** What a class or anything above it calls the member here, or null. */
    String inherited(ClassIndex index, String type, String key, boolean method) {
        if (!concerns(type)) {
            return null;
        }
        String name = method ? method(type, key) : field(type, key);
        ClassInfo info = name == null ? index.find(type) : null;
        if (info == null) {
            return name;
        }
        if (info.superName() != null) {
            name = inherited(index, info.superName(), key, method);
        }
        for (int i = 0; name == null && i < info.interfaces().size(); i++) {
            name = inherited(index, info.interfaces().get(i), key, method);
        }
        return name;
    }
}
