package gopher.adapter;

import java.util.Collection;
import gopher.live.world.state.BlockStates;
import gopher.value.nbt.Compound;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.block.Container;
import org.bukkit.block.PistonMoveReaction;
import org.bukkit.block.data.BlockData;
import org.bukkit.util.BoundingBox;

/** What an editor wants to know about a type of block. */
public class EditorMaterial {
    private static final BoundingBox WHOLE = new BoundingBox(0, 0, 0, 1, 1, 1);

    private Material type;
    private BlockData block;

    final EditorMaterial of(BlockData block) {
        type = block.getMaterial();
        this.block = block;
        return this;
    }

    public boolean isAir() {
        return type.isAir();
    }

    public boolean isFullCube() {
        Collection<BoundingBox> boxes = block.getCollisionShape(new Location(null, 0, 0, 0)).getBoundingBoxes();
        return boxes.size() == 1 && boxes.contains(WHOLE);
    }

    public boolean isOpaque() {
        return type.isOccluding();
    }

    public boolean isPowerSource() {
        return block instanceof org.bukkit.block.data.AnaloguePowerable || block instanceof org.bukkit.block.data.Powerable
                || type == Material.REDSTONE_BLOCK;
    }

    public boolean isLiquid() {
        return type == Material.WATER || type == Material.LAVA || type == Material.BUBBLE_COLUMN;
    }

    public boolean isSolid() {
        return type.isSolid();
    }

    public float getHardness() {
        return type.getHardness();
    }

    public float getResistance() {
        return type.getBlastResistance();
    }

    public float getSlipperiness() {
        return type.getSlipperiness();
    }

    public int getLightValue() {
        return block.getLightEmission();
    }

    public boolean isFragileWhenPushed() {
        return block.getPistonMoveReaction() == PistonMoveReaction.BREAK;
    }

    public boolean isUnpushable() {
        return block.getPistonMoveReaction() == PistonMoveReaction.BLOCK;
    }

    public boolean isTicksRandomly() {
        return block.isRandomlyTicked();
    }

    public boolean isMovementBlocker() {
        return type.isSolid();
    }

    public boolean isBurnable() {
        return type.isBurnable();
    }

    public boolean isToolRequired() {
        return block.requiresCorrectToolForDrops();
    }

    public boolean isReplacedDuringPlacement() {
        return block.isReplaceable();
    }

    public boolean isTranslucent() {
        return !type.isOccluding();
    }

    /** Editors for whole chunks mean all blocks with data by that. */
    public boolean hasContainer() {
        return Editor.hasOwnNumbers() ? isTile() : block.createBlockState() instanceof Container;
    }

    public int getLightOpacity() {
        return type.isOccluding() ? 15 : 0;
    }

    public boolean isTile() {
        return BlockStates.entityOf(block) != null;
    }

    /** Editors look for data only in blocks that have some from the beginning. */
    public Object defaultTile() {
        String kind = BlockStates.entityOf(block);
        return kind == null ? null : EditorChunk.wrap(Compound.of("id", kind));
    }

    public int getMapColor() {
        return block.getMapColor().asRGB();
    }
}
