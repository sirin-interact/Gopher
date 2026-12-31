package gopher.value.registry;

import gopher.relink.Tables;
import java.util.HashMap;
import java.util.Map;

/** The names that enchantments and effects had in the first versions of the API, which getName still returns. */
final class OldConstants {
    private static final Map<String, String> NAMES = new HashMap<>();

    static {
        Tables.read("renamed-constants.txt").forEach(line ->
                NAMES.putIfAbsent(line[0].substring(line[0].lastIndexOf('/') + 1) + '.' + line[2], line[1]));
    }

    private OldConstants() {}

    static String name(String type, String presentName) {
        return NAMES.getOrDefault(type + '.' + presentName, presentName);
    }
}
