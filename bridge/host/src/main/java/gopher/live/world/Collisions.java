package gopher.live.world;

import java.util.Collection;
import org.bukkit.util.BoundingBox;

/** What is in the way of a box. */
public final class Collisions {
    private Collisions() {}

    /** The boxes of a block, which begin at its corner. */
    public interface Shapes {
        Collection<BoundingBox> at(int x, int y, int z);
    }

    /** Fences and walls are higher than their block. */
    public static boolean withBlocks(BoundingBox box, Shapes shapes) {
        for (int x = (int) Math.floor(box.getMinX()); x <= Math.floor(box.getMaxX()); x++) {
            for (int z = (int) Math.floor(box.getMinZ()); z <= Math.floor(box.getMaxZ()); z++) {
                for (int y = (int) Math.floor(box.getMinY()) - 1; y <= Math.floor(box.getMaxY()); y++) {
                    for (BoundingBox part : shapes.at(x, y, z)) {
                        if (part.clone().shift(x, y, z).overlaps(box)) {
                            return true;
                        }
                    }
                }
            }
        }
        return false;
    }
}
