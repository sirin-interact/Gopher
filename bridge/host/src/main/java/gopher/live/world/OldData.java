package gopher.live.world;

import gopher.relink.LegacyMaterials;
import gopher.value.block.BlockNumbers;
import org.bukkit.block.data.BlockData;
import org.bukkit.material.MaterialData;

/** Blocks as plugins from before 1.13 know them: a material and a number. */
@SuppressWarnings("deprecation")
public final class OldData {
    private OldData() {}

    public static byte of(BlockData block) {
        return BlockNumbers.of(block);
    }

    public static MaterialData dataOf(BlockData block) {
        return LegacyMaterials.legacy(block.getMaterial()).getNewData(of(block));
    }
}
