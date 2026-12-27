package gopher.relink;

import java.util.HashMap;
import java.util.Map;
import org.bukkit.Material;

/** Materials from before 1.13, when a block was a name plus a number. */
public final class LegacyMaterials {
    private static final String PREFIX = "LEGACY_";
    private static final Map<String, String> MODERN = new HashMap<>();
    private static final Map<String, String> LEGACY = new HashMap<>();

    static {
        for (String[] line : Tables.read("legacy-materials.txt")) {
            MODERN.put(line[0] + ' ' + line[1], line[2]);
            LEGACY.putIfAbsent(line[2], line[0]);
        }
    }

    private LegacyMaterials() {}

    /** The modern material for an old name without prefix, or null when there never was one. */
    public static Material modern(String name, int data) {
        String modern = MODERN.get(name + ' ' + data);
        if (modern == null) {
            modern = MODERN.getOrDefault(name + " 0", name);
        }
        return Material.getMaterial(modern);
    }

    /** The variant that a modern material and an old data value mean together, or null when data is just damage. */
    static Material variant(Material material, int data) {
        String variant = MODERN.get(LEGACY.getOrDefault(material.name(), material.name()) + ' ' + data);
        return variant == null ? null : Material.getMaterial(variant);
    }

    public static Material modern(Material material, int data) {
        if (material == null || !material.isLegacy()) {
            return material;
        }
        Material modern = modern(material.name().substring(PREFIX.length()), data);
        return modern == null ? Material.AIR : modern;
    }

    public static Material legacy(Material material) {
        if (material == null || material.isLegacy()) {
            return material;
        }
        Material legacy = Material.getMaterial(PREFIX + LEGACY.getOrDefault(material.name(), material.name()));
        return legacy == null ? Material.LEGACY_AIR : legacy;
    }
}
