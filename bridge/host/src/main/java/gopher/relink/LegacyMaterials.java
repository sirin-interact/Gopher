package gopher.relink;

import java.util.Arrays;
import java.util.HashMap;
import java.util.Map;
import org.bukkit.Material;

/** Materials from before 1.13, when a block was a name plus a number and had another name as an item. */
@SuppressWarnings("deprecation")
public final class LegacyMaterials {
    private static final String PREFIX = "LEGACY_";
    private static final int FIRST_ITEM = 256;
    private static final Map<String, String> MODERN = new HashMap<>();
    /** Blocks that shared an old one without a number of their own, or that only the item had. */
    private static final Map<String, String> SHARED = Map.ofEntries(
            Map.entry("CAVE_AIR", "AIR"), Map.entry("VOID_AIR", "AIR"),
            Map.entry("WALL_TORCH", "TORCH"), Map.entry("REDSTONE_WALL_TORCH", "REDSTONE_TORCH_ON"),
            Map.entry("WATER_CAULDRON", "CAULDRON"), Map.entry("ATTACHED_MELON_STEM", "MELON_STEM"),
            Map.entry("ATTACHED_PUMPKIN_STEM", "PUMPKIN_STEM"), Map.entry("OAK_WOOD", "LOG"),
            Map.entry("SPRUCE_WOOD", "LOG"), Map.entry("BIRCH_WOOD", "LOG"), Map.entry("JUNGLE_WOOD", "LOG"),
            Map.entry("ACACIA_WOOD", "LOG_2"), Map.entry("DARK_OAK_WOOD", "LOG_2"));
    private static final int MATERIALS = Material.values().length;
    static final Material[] PRESENT = Arrays.stream(Material.values()).filter(material -> !material.isLegacy()).toArray(Material[]::new);
    /** What a modern material was as a block and as an item, by ordinal. */
    private static final Material[] BLOCKS = new Material[MATERIALS];
    private static final Material[] ITEMS = new Material[MATERIALS];
    private static final byte[] BLOCK_NUMBERS = new byte[MATERIALS];
    private static final byte[] ITEM_NUMBERS = new byte[MATERIALS];
    /** The present material without a number, by the ordinal of the old one. */
    private static final Material[] MODERN_MATERIALS = new Material[MATERIALS];
    private static final Map<Integer, Material> BY_ID = new HashMap<>();

    static {
        for (String[] line : Tables.read("legacy-materials.txt")) {
            MODERN.put(line[0] + ' ' + line[1], line[2]);
            enter(Material.getMaterial(PREFIX + line[0]), Material.getMaterial(line[2]), Byte.parseByte(line[1]));
        }
        SHARED.forEach((name, old) -> enter(Material.getMaterial(PREFIX + old), Material.getMaterial(name), (byte) 0));
        for (Material material : Material.values()) {
            if (material.isLegacy()) {
                BY_ID.putIfAbsent(material.getId(), material);
                Material modern = modern(nameOf(material), 0);
                MODERN_MATERIALS[material.ordinal()] = modern == null ? Material.AIR : modern;
                continue;
            }
            String shape = shapeOf(material.name());
            if (shape != null) {
                BLOCKS[material.ordinal()] = Material.getMaterial(shape);
                BLOCK_NUMBERS[material.ordinal()] = 0;
            }
            enter(Material.getMaterial(PREFIX + material.name()), material, (byte) 0);
        }
        for (int i = 0; i < MATERIALS; i++) {
            if (BLOCKS[i] == null) {
                BLOCKS[i] = ITEMS[i];
                BLOCK_NUMBERS[i] = ITEM_NUMBERS[i];
            } else if (ITEMS[i] == null) {
                ITEMS[i] = BLOCKS[i];
                ITEM_NUMBERS[i] = BLOCK_NUMBERS[i];
            }
        }
    }

    private LegacyMaterials() {}

    /** As blocks, beds and heads all had one material. The rest was in their block entity. */
    private static String shapeOf(String name) {
        if (name.endsWith("_BED")) {
            return PREFIX + "BED_BLOCK";
        }
        String head = name.replace("_WALL", "").replace("_SKULL", "").replace("_HEAD", "");
        boolean old = !head.equals(name) && switch (head) {
            case "SKELETON", "WITHER_SKELETON", "ZOMBIE", "PLAYER", "CREEPER", "DRAGON" -> true;
            default -> false;
        };
        return old ? PREFIX + "SKULL" : null;
    }

    private static void enter(Material old, Material modern, byte number) {
        if (old == null || modern == null) {
            return;
        }
        boolean block = old.getId() < FIRST_ITEM;
        Material[] names = block ? BLOCKS : ITEMS;
        if (names[modern.ordinal()] == null) {
            names[modern.ordinal()] = old;
            (block ? BLOCK_NUMBERS : ITEM_NUMBERS)[modern.ordinal()] = number;
        }
    }

    private static String nameOf(Material material) {
        return material.isLegacy() ? material.name().substring(PREFIX.length()) : material.name();
    }

    /** The modern material for an old name without prefix, or null when there never was one. */
    public static Material modern(String name, int data) {
        String modern = MODERN.get(name + ' ' + data);
        if (modern == null) {
            modern = MODERN.getOrDefault(name + " 0", name);
        }
        return Material.getMaterial(modern);
    }

    /** The variant that a material and an old data value mean together, or null when data is just damage. */
    static Material variant(Material material, int data) {
        Material old = itemOf(material);
        String variant = MODERN.get(nameOf(old) + ' ' + data);
        variant = variant == null ? MODERN.get(nameOf(material) + ' ' + data) : variant;
        return variant == null ? null : Material.getMaterial(variant);
    }

    public static Material modern(Material material, int data) {
        if (material == null || !material.isLegacy()) {
            return material;
        }
        if (data == 0) {
            return MODERN_MATERIALS[material.ordinal()];
        }
        Material modern = modern(nameOf(material), data);
        return modern == null ? Material.AIR : modern;
    }

    /** The old material with this number, or null. */
    static Material byId(int id) {
        return BY_ID.get(id);
    }

    /** What the API calls the old material. It has none for new materials. */
    public static Material legacy(Material material) {
        Material old = blockOf(material);
        return old == null || old.isLegacy() ? old : Material.LEGACY_AIR;
    }

    /** What plugins from before 1.13 call this block. New materials stay as they are. */
    public static Material blockOf(Material material) {
        Material old = material == null ? null : BLOCKS[material.ordinal()];
        return old == null ? material : old;
    }

    /** The same for an item. */
    public static Material itemOf(Material material) {
        Material old = material == null ? null : ITEMS[material.ordinal()];
        return old == null ? material : old;
    }

    /** The number that told this block from others with the same old name. */
    public static byte blockNumber(Material material) {
        return BLOCK_NUMBERS[material.ordinal()];
    }

    public static byte itemNumber(Material material) {
        return ITEM_NUMBERS[material.ordinal()];
    }
}
