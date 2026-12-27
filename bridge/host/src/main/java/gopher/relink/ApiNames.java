package gopher.relink;

import gopher.synth.ClassIndex;
import gopher.synth.ClassInfo;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.regex.Pattern;

/** Decides which references of a plugin concern the API and what became of them. */
final class ApiNames {
    private static final List<String> API = List.of("org/bukkit/", "io/papermc/paper/", "com/destroystokyo/paper/",
            "org/spigotmc/", "co/aikar/timings/", "net/kyori/adventure/", "net/md_5/bungee/");
    private static final List<String> INTERNALS = List.of("net/minecraft/", "org/bukkit/craftbukkit/", "ca/spottedleaf/");
    private static final String FORMER_ENUM = "org/bukkit/util/OldEnum";
    private static final String ATTRIBUTE = "org/bukkit/attribute/Attribute";
    private static final Pattern ATTRIBUTE_PREFIX = Pattern.compile("^(GENERIC|HORSE|ZOMBIE|PLAYER)_");
    private static final Map<String, String> RENAMED = new HashMap<>();

    static {
        for (String[] line : Tables.read("renamed-constants.txt")) {
            RENAMED.put(line[0] + '.' + line[1], line[2]);
        }
    }

    private final ClassIndex index;

    ApiNames(ClassIndex index) {
        this.index = index;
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
        String name = RENAMED.get(owner + '.' + field);
        if (name == null && owner.equals(ATTRIBUTE)) {
            name = ATTRIBUTE_PREFIX.matcher(field).replaceFirst("");
        }
        return name != null && index.hasField(owner, name, descriptor) ? name : null;
    }
}
