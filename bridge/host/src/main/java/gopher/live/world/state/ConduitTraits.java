package gopher.live.world.state;

import gopher.live.FieldTable;
import gopher.live.Fields;
import gopher.value.nbt.Compound;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Objects;
import java.util.UUID;
import org.bukkit.Location;
import org.bukkit.block.Block;
import org.bukkit.entity.LivingEntity;
import org.bukkit.util.BoundingBox;

/**
 * A conduit. Measured on Paper: also a copy tells what the block in the world has found at its last look, and nothing when that has gone. What it hunts
 * is read and changed there as well.
 */
public final class ConduitTraits {
    private static final String TARGET = "Target";
    private static final int HUNTS = 8;

    private ConduitTraits() {}

    private static Compound about(HostBlockState self) {
        return RareStates.order(self.getBlock(), "conduit", Compound.EMPTY) instanceof Compound about ? about : Compound.EMPTY;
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
        return BoundingBox.of(self.getBlock()).expand(HUNTS);
    }

    private static LivingEntity target(HostBlockState self, Fields real) {
        UUID id = real == null ? null : FieldTable.uuid(real.field(TARGET));
        return id != null && self.getWorld().getEntity(id) instanceof LivingEntity target ? target : null;
    }

    public static LivingEntity getTarget(HostBlockState self) {
        self.getBlock(); // a conduit that is nowhere refuses
        return target(self, BlockStates.inWorld(self));
    }

    public static boolean hasTarget(HostBlockState self) {
        LivingEntity target = getTarget(self);
        return target != null && !target.isDead();
    }

    /** Whom it cannot reach it lets go at once, and yet that is a change. */
    public static boolean setTarget(HostBlockState self, LivingEntity target) {
        Block block = self.getBlock();
        Fields real = BlockStates.inWorld(self);
        if (real == null) {
            return false;
        }
        boolean changed = !Objects.equals(target(self, real), target);
        real.field(TARGET, FieldTable.stored(target != null && reaches(block, target) ? target.getUniqueId() : null));
        return changed;
    }

    private static boolean reaches(Block block, LivingEntity target) {
        Location at = target.getLocation();
        return !target.isDead() && at.getWorld() == block.getWorld() && at.toBlockLocation().distanceSquared(block.getLocation()) < HUNTS * HUNTS;
    }
}
