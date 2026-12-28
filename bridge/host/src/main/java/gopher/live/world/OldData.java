package gopher.live.world;

import gopher.relink.LegacyMaterials;
import org.bukkit.Material;
import org.bukkit.material.MaterialData;

/** Blocks as plugins from before 1.13 know them: a material and a number. */
@SuppressWarnings("deprecation")
public final class OldData {
    private static final int VALUES = 16;

    private OldData() {}

    /** The number that told this material from others with the same old name. */
    public static byte of(Material material) {
        Material old = LegacyMaterials.legacy(material);
        for (int data = 0; old != null && data < VALUES; data++) {
            if (LegacyMaterials.modern(old, data) == material) {
                return (byte) data;
            }
        }
        return 0;
    }

    public static MaterialData dataOf(Material material) {
        return LegacyMaterials.legacy(material).getNewData(of(material));
    }
}
