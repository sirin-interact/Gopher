package gopher.live.world;

import gopher.relink.LegacyMaterials;
import gopher.value.block.BlockNumbers;
import org.bukkit.Material;
import org.bukkit.block.data.BlockData;
import org.bukkit.material.MaterialData;

/** Blocks as plugins from before 1.13 know them: a material and a number. */
@SuppressWarnings("deprecation")
public final class OldData {
    private OldData() {}

    public static byte of(BlockData block) {
        return BlockNumbers.of(block);
    }

    public static byte of(Material material) {
        return material.isBlock() ? of(material.createBlockData()) : 0;
    }

    public static MaterialData dataOf(BlockData block) {
        return LegacyMaterials.legacy(block.getMaterial()).getNewData(of(block));
    }

    public static MaterialData dataOf(Material material) {
        return LegacyMaterials.legacy(material).getNewData(of(material));
    }
}
