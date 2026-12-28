package gopher.live.world;

import java.util.Collection;
import org.bukkit.block.Block;
import org.bukkit.entity.Entity;
import org.bukkit.util.BoundingBox;
import org.bukkit.util.RayTraceResult;
import org.bukkit.util.Vector;

/** Geometry of rays. */
public final class Rays {
    /** So that the next look starts behind the border of a block, not on it. */
    private static final double STEP = 1e-4;

    private Rays() {}

    /** How far a ray goes on until it has left the block. */
    static double leaves(Vector at, Vector direction, Block block) {
        double way = Double.POSITIVE_INFINITY;
        double[] position = {at.getX() - block.getX(), at.getY() - block.getY(), at.getZ() - block.getZ()};
        double[] speed = {direction.getX(), direction.getY(), direction.getZ()};
        for (int axis = 0; axis < speed.length; axis++) {
            if (speed[axis] != 0) {
                double wall = speed[axis] > 0 ? 1 : 0;
                way = Math.min(way, Math.max(0, (wall - position[axis]) / speed[axis]));
            }
        }
        return way + STEP;
    }

    /** The first entity on the way, whose box counts as larger by the given size. */
    public static RayTraceResult nearest(
            Vector from, Vector direction, double distance, double size, Collection<Entity> candidates) {
        RayTraceResult nearest = null;
        double best = Double.POSITIVE_INFINITY;
        for (Entity entity : candidates) {
            BoundingBox box = entity.getBoundingBox().expand(size);
            RayTraceResult hit = box.rayTrace(from, direction, distance);
            double away = hit == null ? best : hit.getHitPosition().distanceSquared(from);
            if (away < best) {
                best = away;
                nearest = new RayTraceResult(hit.getHitPosition(), entity, hit.getHitBlockFace());
            }
        }
        return nearest;
    }
}
