package gopher.live.world.state;

import gopher.live.FieldTable;
import gopher.live.Fields;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.UUID;
import org.bukkit.block.Block;
import org.bukkit.entity.LivingEntity;
import org.bukkit.util.BoundingBox;

/** A conduit. Its frame and its strength are those of the block in the world, also for a copy, and nothing when it has gone. */
public final class ConduitTraits {
    private static final String TARGET = "Target";
    private static final int HUNTS = 8;

    private ConduitTraits() {}

    private static Compound about(HostBlockState self) {
        return self.hasPlace() && RareStates.order(self.getBlock(), "conduit", Compound.EMPTY) instanceof Compound about ? about : Compound.EMPTY;
    }

    private static int[] frame(HostBlockState self) {
        return about(self).get("frame") instanceof int[] places ? places : new int[0];
    }

    public static boolean isActive(HostBlockState self) {
        return about(self).flag("active", false);
    }

    public static boolean isHunting(HostBlockState self) {
        return about(self).flag("hunting", false);
    }

    public static int getRange(HostBlockState self) {
        return about(self).integer("range", 0);
    }

    public static Collection<Block> getFrameBlocks(HostBlockState self) {
        int[] places = frame(self);
        List<Block> blocks = new ArrayList<>();
        for (int i = 0; i < places.length; i += 3) {
            blocks.add(self.getWorld().getBlockAt(places[i], places[i + 1], places[i + 2]));
        }
        return blocks;
    }

    public static int getFrameBlockCount(HostBlockState self) {
        return frame(self).length / 3;
    }

    public static BoundingBox getHuntingArea(HostBlockState self) {
        return new BoundingBox(self.getX(), self.getY(), self.getZ(), self.getX() + 1, self.getY() + 1, self.getZ() + 1).expand(HUNTS);
    }

    public static LivingEntity getTarget(HostBlockState self) {
        UUID id = FieldTable.uuid(self.field(TARGET));
        return id != null && self.hasPlace() && self.getWorld().getEntity(id) instanceof LivingEntity target ? target : null;
    }

    public static boolean hasTarget(HostBlockState self) {
        LivingEntity target = getTarget(self);
        return target != null && !target.isDead();
    }

    /** The conduit hunts it at once. Whom it may not hunt it lets go again. */
    public static boolean setTarget(HostBlockState self, LivingEntity target) {
        Object id = FieldTable.stored(target == null ? null : target.getUniqueId());
        Fields real = BlockStates.inWorld(self);
        boolean changed = !Nbt.equal(real == null ? self.field(TARGET) : real.field(TARGET), id);
        if (real != null) {
            real.field(TARGET, id);
        }
        self.field(TARGET, id);
        return changed;
    }
}
