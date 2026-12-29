package gopher.nms;

import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.UncheckedIOException;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;

/**
 * What the official classes of an older version have in another way than those of the newest one, for which this package
 * and grafts.txt are written. Each version has a file with what the next one changed, so a new version needs only one.
 */
public final class Differences {
    /** The newest comes first and has no file. */
    static final List<String> VERSIONS = List.of("26.4.1", "26.3", "26.2", "26.1.2", "1.21.11");
    private static final String FOLDER = "/gopher/nms/older/";
    private static final Differences HERE = of(System.getProperty("gopher.version", VERSIONS.getFirst()));

    /** Types by their newest name. */
    private final Map<String, String> former = new HashMap<>();
    /** Types that do not exist yet, and members in the form TYPE.NAME. */
    private final Set<String> missing = new HashSet<>();
    /** Lines in the form of grafts.txt, which are only for older versions. */
    final List<String> grafts = new ArrayList<>();
    /** Where Spigot keeps CraftBukkit, or null when it does not rename anything. */
    String spigot;

    private Differences() {}

    static Differences here() {
        return HERE;
    }

    /** The start of the names of CraftBukkit on Spigot, or null when Spigot has no names of its own in this version. */
    public static String spigotPlace() {
        return HERE.spigot;
    }

    /** A version that is not in the list is taken for the newest one. */
    static Differences of(String version) {
        Differences all = new Differences();
        for (String older : VERSIONS.subList(1, Math.max(0, VERSIONS.indexOf(version)) + 1)) {
            all.read(FOLDER + older + ".txt");
        }
        return all;
    }

    private void read(String file) {
        for (String line : lines(file)) {
            String[] words = line.split(" ");
            switch (words[0]) {
                case "was" -> former.put(words[1], words[2]);
                case "without" -> missing.add(words[1]);
                case "spigot" -> spigot = words[1];
                default -> grafts.add(line);
            }
        }
    }

    static List<String> lines(String file) {
        try (InputStream in = Differences.class.getResourceAsStream(file);
                BufferedReader lines = new BufferedReader(new InputStreamReader(in, StandardCharsets.UTF_8))) {
            return lines.lines().filter(line -> !line.isEmpty() && !line.startsWith("#")).toList();
        } catch (IOException e) {
            throw new UncheckedIOException("reading " + file, e);
        }
    }

    /** What this version calls a type. */
    String type(String name) {
        return former.getOrDefault(name, name);
    }

    boolean lacks(String type) {
        return missing.contains(type);
    }

    boolean lacks(String type, String member) {
        return missing.contains(type + '.' + member);
    }
}
