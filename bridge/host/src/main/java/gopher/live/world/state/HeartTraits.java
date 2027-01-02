package gopher.live.world.state;

import gopher.live.FieldTable;
import gopher.live.Live;
import gopher.live.entity.HostEntity;
import gopher.value.nbt.Compound;
import java.util.UUID;
import org.bukkit.Location;
import org.bukkit.block.Block;
import org.bukkit.entity.Creaking;

/** A creaking heart and the creaking that belongs to it. */
public final class HeartTraits {
    private static final String CREAKING = "creaking";
    private static final String HOME = "home_pos";

    private HeartTraits() {}

    public static Creaking getCreaking(HostBlockState self) {
        UUID id = FieldTable.uuid(self.field(CREAKING));
        return id != null && self.hasPlace() && self.getWorld().getEntity(id) instanceof Creaking creaking ? creaking : null;
    }

    /** At once in the world. Without its heart the creaking that belonged to it falls apart. */
    public static void setCreaking(HostBlockState self, Creaking creaking) {
        Block block = self.getBlock();
        if (creaking != null && creaking.getWorld() != block.getWorld()) {
            throw new IllegalArgumentException("the creaking is in another world than its heart");
        }
        HostBlockState real = BlockStates.inWorld(self);
        if (real != null && creaking != null) {
            leave(creaking, block);
            ((HostEntity) creaking).field(HOME, new int[] {block.getX(), block.getY(), block.getZ()});
        }
        keep(self, real, creaking);
    }

    /** The heart to which it belonged looks for another one. */
    private static void leave(Creaking creaking, Block to) {
        Location home = creaking.getHome();
        if (home != null && !home.getBlock().equals(to) && home.getBlock().getState(false) instanceof org.bukkit.block.CreakingHeart old
                && creaking.equals(getCreaking((HostBlockState) old))) {
            ((HostBlockState) old).field(CREAKING, Compound.EMPTY);
        }
    }

    private static void keep(HostBlockState self, HostBlockState real, Creaking creaking) {
        Object id = FieldTable.stored(creaking == null ? null : creaking.getUniqueId());
        if (real != null) {
            real.field(CREAKING, id);
        }
        self.field(CREAKING, id);
    }

    public static Creaking spawnCreaking(HostBlockState self) {
        if (!(RareStates.order(self.getBlock(), CREAKING, Compound.EMPTY) instanceof Number id)
                || !(Live.entities().byId(id.intValue()) instanceof Creaking creaking)) {
            return null;
        }
        keep(self, null, creaking);
        return creaking;
    }

    public static Location spreadResin(HostBlockState self) {
        return RareStates.order(self.getBlock(), "resin", Compound.EMPTY) instanceof int[] at
                ? new Location(self.getWorld(), at[0], at[1], at[2]) : null;
    }
}
