package gopher.value.storage;

import gopher.boot.pack.Pack;
import java.util.Map;

/** Items that got another name after 1.13. */
public final class OldNames {
    private record Rename(int version, String name) {}

    private static final Map<String, Rename> ITEMS = Map.ofEntries(
            Map.entry("minecraft:sign", new Rename(1802, "minecraft:oak_sign")),
            Map.entry("minecraft:rose_red", new Rename(1914, "minecraft:red_dye")),
            Map.entry("minecraft:dandelion_yellow", new Rename(1914, "minecraft:yellow_dye")),
            Map.entry("minecraft:cactus_green", new Rename(1914, "minecraft:green_dye")),
            Map.entry("minecraft:zombie_pigman_spawn_egg", new Rename(2509, "minecraft:zombified_piglin_spawn_egg")),
            Map.entry("minecraft:grass_path", new Rename(2680, "minecraft:dirt_path")),
            Map.entry("minecraft:grass", new Rename(3692, "minecraft:short_grass")),
            Map.entry("minecraft:scute", new Rename(3820, "minecraft:turtle_scute")),
            Map.entry("minecraft:chain", new Rename(4541, "minecraft:iron_chain")));

    private OldNames() {}

    /** The present name of an item that a file of this data version names. */
    public static String item(String name, int version) {
        String full = name == null ? null : Pack.qualified(name);
        Rename rename = full == null ? null : ITEMS.get(full);
        return rename == null || version >= rename.version ? full : rename.name;
    }
}
