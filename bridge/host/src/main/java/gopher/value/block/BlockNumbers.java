package gopher.value.block;

import gopher.relink.LegacyMaterials;
import gopher.value.Values;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.Material;
import org.bukkit.block.data.BlockData;

/** The numbers from 0 to 15 that said before 1.13 where a block faces, how far it has grown or whether it is open. */
public final class BlockNumbers {
    private static final int NUMBERS = 16;
    private static final int HIGH = 8;
    private static final String PREFIX = "LEGACY_";

    private static final String SIDES = "down up north south west east";
    private static final String HORIZONTAL = "south west north east";
    private static final String RAILS = "north_south east_west ascending_east ascending_west ascending_north"
            + " ascending_south south_east south_west north_west north_east";

    /** All blocks by old material and number. */
    private static final Map<Material, HostBlockData[]> BLOCKS = new ConcurrentHashMap<>();

    private BlockNumbers() {}

    /** The number of a block, together with {@link LegacyMaterials#blockOf}. */
    public static byte of(BlockData block) {
        HostBlockData data = (HostBlockData) block;
        Material material = data.kind().material();
        Material old = material == null ? null : LegacyMaterials.blockOf(material);
        if (old == null || !old.isLegacy()) {
            return 0;
        }
        return (byte) of(new Reader(data), old.name().substring(PREFIX.length()), LegacyMaterials.blockNumber(material));
    }

    private record Reader(HostBlockData data) {
        boolean has(String property) {
            return data.kind().property(property) != null;
        }

        String text(String property) {
            return has(property) ? data.get(property) : "";
        }

        int number(String property) {
            return has(property) ? Integer.parseInt(data.get(property)) : 0;
        }

        /** The value of a flag, when this property has this value. */
        int flag(String property, String value, int bit) {
            return text(property).equals(value) ? bit : 0;
        }

        int flag(String property, int bit) {
            return flag(property, "true", bit);
        }

        /** The position of a value in a list, 0 when it is not there. */
        int among(String values, String property) {
            String[] list = values.split(" ");
            String text = text(property);
            for (int i = 0; i < list.length; i++) {
                if (list[i].equals(text)) {
                    return i;
                }
            }
            return 0;
        }
    }

    private static int of(Reader block, String old, int variant) {
        if (old.endsWith("_STAIRS")) {
            return block.among("east west south north", "facing") + block.flag("half", "top", 4);
        }
        if (old.endsWith("FENCE_GATE")) {
            return block.among(HORIZONTAL, "facing") + block.flag("open", 4) + block.flag("powered", HIGH);
        }
        if (old.endsWith("TRAPDOOR") || old.equals("TRAP_DOOR")) {
            return block.among("north south west east", "facing") + block.flag("open", 4)
                    + block.flag("half", "top", HIGH);
        }
        if (old.endsWith("_DOOR") || old.equals("IRON_DOOR_BLOCK")) {
            return block.text("half").equals("upper")
                    ? HIGH + block.flag("hinge", "right", 1) + block.flag("powered", 2)
                    : block.among("east south west north", "facing") + block.flag("open", 4);
        }
        if (old.endsWith("_GLAZED_TERRACOTTA")) {
            return block.among(HORIZONTAL, "facing");
        }
        if (old.endsWith("SHULKER_BOX")) {
            return block.among(SIDES, "facing");
        }
        return switch (old) {
            case "LOG", "LOG_2" -> variant + (block.has("axis") && !block.data.kind().name().endsWith("_wood")
                    ? 4 * block.among("y x z", "axis") : 12);
            case "HAY_BLOCK", "PURPUR_PILLAR", "BONE_BLOCK" -> 4 * block.among("y x z", "axis");
            case "QUARTZ_BLOCK" -> variant + block.among("y x z", "axis");
            case "PORTAL" -> 1 + block.among("x z", "axis");
            case "LEAVES", "LEAVES_2" -> variant + block.flag("persistent", 4);
            case "SAPLING" -> variant + HIGH * block.number("stage");
            case "STEP", "WOOD_STEP", "STONE_SLAB2", "PURPUR_SLAB" -> variant + block.flag("type", "top", HIGH);
            case "DOUBLE_PLANT" -> block.text("half").equals("upper") ? HIGH : variant;
            case "WALL_SIGN", "WALL_BANNER", "LADDER", "CHEST", "TRAPPED_CHEST", "ENDER_CHEST", "FURNACE",
                    "BURNING_FURNACE" -> block.among(SIDES, "facing");
            case "SKULL" -> block.has("facing") ? block.among(SIDES, "facing") : 1;
            case "SIGN_POST", "STANDING_BANNER" -> block.number("rotation");
            case "DISPENSER", "DROPPER" -> block.among(SIDES, "facing") + block.flag("triggered", HIGH);
            case "PISTON_BASE", "PISTON_STICKY_BASE" -> block.among(SIDES, "facing") + block.flag("extended", HIGH);
            case "PISTON_EXTENSION" -> block.among(SIDES, "facing") + block.flag("type", "sticky", HIGH);
            case "HOPPER" -> block.among(SIDES, "facing") + block.flag("enabled", "false", HIGH);
            case "OBSERVER" -> block.among(SIDES, "facing") + block.flag("powered", HIGH);
            case "COMMAND", "COMMAND_CHAIN", "COMMAND_REPEATING" ->
                    block.among(SIDES, "facing") + block.flag("conditional", HIGH);
            case "END_ROD" -> block.among(SIDES, "facing");
            case "TORCH", "REDSTONE_TORCH_ON", "REDSTONE_TORCH_OFF" ->
                    block.has("facing") ? 1 + block.among("east west south north", "facing") : 5;
            case "STONE_BUTTON", "WOOD_BUTTON" -> switch (block.text("face")) {
                case "ceiling" -> 0;
                case "floor" -> 5;
                default -> 1 + block.among("east west south north", "facing");
            } + block.flag("powered", HIGH);
            case "LEVER" -> {
                boolean alongX = block.among("north south east west", "facing") > 1;
                yield switch (block.text("face")) {
                    case "ceiling" -> alongX ? 0 : 7;
                    case "floor" -> alongX ? 6 : 5;
                    default -> 1 + block.among("east west south north", "facing");
                } + block.flag("powered", HIGH);
            }
            case "PUMPKIN", "JACK_O_LANTERN" -> block.among(HORIZONTAL, "facing");
            case "ENDER_PORTAL_FRAME" -> block.among(HORIZONTAL, "facing") + block.flag("eye", 4);
            case "BED_BLOCK" -> block.among(HORIZONTAL, "facing") + block.flag("occupied", 4)
                    + block.flag("part", "head", HIGH);
            case "ANVIL" -> 4 * variant + block.among(HORIZONTAL, "facing");
            case "COCOA" -> block.among(HORIZONTAL, "facing") + 4 * block.number("age");
            case "DIODE_BLOCK_OFF", "DIODE_BLOCK_ON" ->
                    block.among(HORIZONTAL, "facing") + 4 * Math.max(0, block.number("delay") - 1);
            case "REDSTONE_COMPARATOR_OFF", "REDSTONE_COMPARATOR_ON" -> block.among(HORIZONTAL, "facing")
                    + block.flag("mode", "subtract", 4) + block.flag("powered", HIGH);
            case "TRIPWIRE_HOOK" -> block.among(HORIZONTAL, "facing") + block.flag("attached", 4)
                    + block.flag("powered", HIGH);
            case "TRIPWIRE" -> block.flag("powered", 1) + block.flag("attached", 4) + block.flag("disarmed", HIGH);
            case "VINE" -> block.flag("south", 1) + block.flag("west", 2) + block.flag("north", 4)
                    + block.flag("east", HIGH);
            case "RAILS" -> block.among(RAILS, "shape");
            case "POWERED_RAIL", "DETECTOR_RAIL", "ACTIVATOR_RAIL" ->
                    block.among(RAILS, "shape") + block.flag("powered", HIGH);
            case "MELON_STEM", "PUMPKIN_STEM" -> block.has("age") ? block.number("age") : 7;
            case "CROPS", "CARROT", "POTATO", "BEETROOT_BLOCK", "NETHER_WARTS", "CACTUS", "SUGAR_CANE_BLOCK",
                    "CHORUS_FLOWER", "FIRE", "FROSTED_ICE" -> block.number("age");
            case "SOIL" -> block.number("moisture");
            case "REDSTONE_WIRE", "GOLD_PLATE", "IRON_PLATE", "DAYLIGHT_DETECTOR" -> block.number("power");
            case "STONE_PLATE", "WOOD_PLATE" -> block.flag("powered", 1);
            case "WATER", "STATIONARY_WATER", "LAVA", "STATIONARY_LAVA", "CAULDRON" -> block.number("level");
            case "SNOW" -> block.number("layers") - 1;
            case "CAKE_BLOCK" -> block.number("bites");
            case "JUKEBOX" -> block.flag("has_record", 1);
            case "BREWING_STAND" -> block.flag("has_bottle_0", 1) + block.flag("has_bottle_1", 2)
                    + block.flag("has_bottle_2", 4);
            default -> variant;
        };
    }

    /** The block that an old material and a number mean. A modern material stands for its old one. */
    public static BlockData block(Material material, int number) {
        Material old = LegacyMaterials.blockOf(material);
        HostBlockData[] known = BLOCKS.computeIfAbsent(old, BlockNumbers::all);
        HostBlockData found = known[number & NUMBERS - 1];
        return found != null ? (BlockData) found.clone() : BlockForms.of(LegacyMaterials.modern(material, number));
    }

    /** Of all states with one number, the one closest to what the block is by default. */
    private static HostBlockData[] all(Material old) {
        HostBlockData[] found = new HostBlockData[NUMBERS];
        int[] distances = new int[NUMBERS];
        for (Material material : old.isLegacy() ? Material.values() : new Material[0]) {
            BlockKind kind = LegacyMaterials.blockOf(material) == old ? Values.current().blocks().of(material) : null;
            if (kind == null || material.isLegacy()) {
                continue;
            }
            int usual = material == LegacyMaterials.modern(old, 0) ? 1 : 2;
            for (int state = kind.firstState(); state < kind.firstState() + kind.stateCount(); state++) {
                HostBlockData data = BlockForms.create(kind, state, null);
                int number = of((BlockData) data) & NUMBERS - 1;
                int distance = usual;
                for (BlockKind.Property property : kind.properties()) {
                    distance += kind.value(state, property).equals(kind.value(kind.defaultState(), property)) ? 0 : 2;
                }
                if (found[number] == null || distance < distances[number]) {
                    found[number] = data;
                    distances[number] = distance;
                }
            }
        }
        return found;
    }
}
