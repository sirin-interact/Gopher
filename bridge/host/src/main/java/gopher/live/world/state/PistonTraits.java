package gopher.live.world.state;

import gopher.live.world.Places;
import gopher.value.block.BlockForms;
import gopher.value.nbt.Compound;
import org.bukkit.Material;
import org.bukkit.block.BlockFace;
import org.bukkit.block.data.BlockData;

/** A block on its way with a piston. */
public final class PistonTraits {
    private PistonTraits() {}

    public static BlockData getMovingBlock(HostBlockState self) {
        Object saved = self.field("blockState");
        return saved instanceof Compound none && none.isEmpty() ? BlockForms.of(Material.AIR)
                : BlockForms.of(BlockForms.stateOf(BlockForms.saved(saved)));
    }

    /** What is kept is the face of the piston. It pulls the other way. */
    public static BlockFace getDirection(HostBlockState self) {
        BlockFace face = Places.face(self.integer("facing", 0));
        return self.flag("extending", false) ? face : face.getOppositeFace();
    }
}
