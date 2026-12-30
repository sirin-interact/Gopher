package gopher.relink;

import gopher.boot.HostContext;
import gopher.synth.ClassIndex;
import gopher.synth.ClassInfo;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.regex.Pattern;

/** Decides which references of a plugin concern the API and what became of them. Relinked code asks for new names, too. */
public final class ApiNames {
    private static final List<String> API = List.of("org/bukkit/", "io/papermc/paper/", "com/destroystokyo/paper/",
            "org/spigotmc/", "co/aikar/timings/", "net/kyori/adventure/", "net/md_5/bungee/");
    private static final List<String> INTERNALS = List.of("net/minecraft/", "org/bukkit/craftbukkit/", "ca/spottedleaf/");
    private static final String FORMER_ENUM = "org/bukkit/util/OldEnum";
    private static final String ATTRIBUTE = "org/bukkit/attribute/Attribute";
    private static final Pattern ATTRIBUTE_PREFIX = Pattern.compile("^(GENERIC|HORSE|ZOMBIE|PLAYER)_");
    private static final Set<String> LOOKUPS = Set.of("valueOf", "getByName", "getMaterial", "matchMaterial");
    private static final Map<String, String> RENAMED = new HashMap<>();
    private static final Set<String> RENAMED_OWNERS = new HashSet<>(Set.of(ATTRIBUTE));

    static {
        for (String[] line : Tables.read("renamed-constants.txt")) {
            RENAMED.put(line[0] + '.' + line[1], line[2]);
            RENAMED_OWNERS.add(line[0]);
        }
    }

    private final ClassIndex index;

    ApiNames(ClassIndex index) {
        this.index = index;
    }

    /** Classes that moved, as far as this version of the API has only the new one. */
    Map<String, String> renamedTypes() {
        Map<String, String> types = new HashMap<>();
        for (String[] line : Tables.read("renamed-types.txt")) {
            if (index.find(line[0]) == null && index.find(line[1]) != null) {
                types.put(line[0], line[1]);
            }
        }
        return types;
    }

    static boolean isApi(String type) {
        for (String prefix : API) {
            if (type.startsWith(prefix)) {
                return !isInternal(type);
            }
        }
        return false;
    }

    static boolean isInternal(String type) {
        for (String prefix : INTERNALS) {
            if (type.startsWith(prefix)) {
                return true;
            }
        }
        return false;
    }

    /** Types that were enums and are interfaces now. */
    boolean isFormerEnum(String type) {
        if (!type.startsWith("org/bukkit/")) {
            return false;
        }
        ClassInfo info = index.find(type);
        return info != null && info.isInterface() && info.interfaces().contains(FORMER_ENUM);
    }

    /** The present name of a constant that is no longer declared, or null. */
    String renamed(String owner, String field, String descriptor) {
        String name = newName(owner, field);
        return name != null && index.hasField(owner, name, descriptor) ? name : null;
    }

    private static String newName(String owner, String field) {
        String name = RENAMED.get(owner + '.' + field);
        return name == null && owner.equals(ATTRIBUTE) ? ATTRIBUTE_PREFIX.matcher(field).replaceFirst("") : name;
    }

    /** Whether a method finds constants by a name that may be an old one. */
    static boolean isLookup(String owner, String method, String parameters) {
        return LOOKUPS.contains(method) && RENAMED_OWNERS.contains(owner) && parameters.equals("(Ljava/lang/String;)");
    }

    /** Called in front of such methods by relinked code. Most of them do not care about upper and lower case. */
    public static String presentName(String name, String owner) {
        if (name == null) {
            return null;
        }
        String constant = name.toUpperCase(Locale.ROOT);
        String renamed = newName(owner, constant);
        boolean gone = renamed != null && HostContext.current().synthesizer().index().fieldType(owner, constant) == null;
        return gone ? renamed : name;
    }
}
