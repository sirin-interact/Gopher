package gopher.live.world.state;

import gopher.live.FieldTable;
import gopher.live.Live;
import gopher.value.nbt.Compound;
import java.util.UUID;
import org.bukkit.Location;
import org.bukkit.block.Block;
import org.bukkit.entity.Creaking;

/** A creaking heart and the creaking that belongs to it. Measured on Paper: a copy tells what the block in the world has, and changes that. */
public final class HeartTraits {
    private static final String CREAKING = "creaking";

    private HeartTraits() {}

    public static Creaking getCreaking(HostBlockState self) {
        HostBlockState real = BlockStates.inWorld(self);
        UUID id = real == null ? null : FieldTable.uuid(real.field(CREAKING));
        return id != null && self.getWorld().getEntity(id) instanceof Creaking creaking ? creaking : null;
    }

    /** The creaking stays at home where it was. One whose home is this heart falls apart without it. */
    public static void setCreaking(HostBlockState self, Creaking creaking) {
        Block block = self.getBlock();
        if (creaking != null && creaking.getWorld() != block.getWorld()) {
            throw new IllegalArgumentException("the creaking is in another world than its heart");
        }
        HostBlockState real = BlockStates.inWorld(self);
        if (real != null) {
            real.field(CREAKING, FieldTable.stored(creaking == null ? null : creaking.getUniqueId()));
        }
    }

    public static Creaking spawnCreaking(HostBlockState self) {
        return RareStates.order(self.getBlock(), CREAKING, Compound.EMPTY) instanceof Number id
                && Live.entities().byId(id.intValue()) instanceof Creaking creaking ? creaking : null;
    }

    public static Location spreadResin(HostBlockState self) {
        return RareStates.order(self.getBlock(), "resin", Compound.EMPTY) instanceof int[] at
                ? new Location(self.getWorld(), at[0], at[1], at[2]) : null;
    }
}
