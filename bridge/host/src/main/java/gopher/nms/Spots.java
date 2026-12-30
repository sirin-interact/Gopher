package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.callStatic;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.type;

import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;
import org.bukkit.block.BlockState;
import org.bukkit.util.Vector;

/** Places, distances and directions in the words of both sides. */
public final class Spots {
    private static final Class<?> EXACT = type("world.phys.Vec3");
    private static final Class<?> WHOLE = type("core.BlockPos");
    private static final Class<?> PATH = type("world.level.pathfinder.Node");

    private Spots() {}

    /** The official one is a point, a block or a step on a path. */
    public static Vector vector(Object place) {
        if (EXACT.isInstance(place)) {
            return new Vector((double) call(place, "x"), (double) call(place, "y"), (double) call(place, "z"));
        }
        Object block = PATH.isInstance(place) ? call(place, "asBlockPos") : place;
        return new Vector((int) call(block, "getX"), (int) call(block, "getY"), (int) call(block, "getZ"));
    }

    public static Location location(Object place) {
        return location(place, (World) null);
    }

    public static Location location(Object place, World world) {
        return location(place, world, 0, 0);
    }

    public static Location location(Object place, World world, float yaw, float pitch) {
        return vector(place).toLocation(world, yaw, pitch);
    }

    public static Location location(Object place, Object level) {
        return location(place, LevelAccess.world(level));
    }

    public static Location location(Object place, Object level, float yaw, float pitch) {
        return location(place, LevelAccess.world(level), yaw, pitch);
    }

    public static Object exact(Location place) {
        return create(EXACT, place.getX(), place.getY(), place.getZ());
    }

    public static Object exact(Vector vector) {
        return create(EXACT, vector.getX(), vector.getY(), vector.getZ());
    }

    public static Object whole(Location place) {
        return create(WHOLE, place.getBlockX(), place.getBlockY(), place.getBlockZ());
    }

    public static Object whole(Vector vector) {
        return create(WHOLE, vector.getBlockX(), vector.getBlockY(), vector.getBlockZ());
    }

    /** A place with the name of its world. */
    public static Object global(Location place) {
        return callStatic(type("core.GlobalPos"), "of", call(Internals.hollow().levels().of(place.getWorld()), "dimension"), whole(place));
    }

    public static Location fromGlobal(Object place) {
        World world = Bukkit.getWorld(Bridges.fromOfficialNamespacedKey(call(call(place, "dimension"), "identifier")));
        return location(call(place, "pos"), world);
    }

    // ---- blocks ----

    public static Object ofState(Object state) {
        return ((BlockState) state).getBlock();
    }

    public static Object block(Object level, Object position) {
        return LevelAccess.block(level, position);
    }

    public static Object state(Object block) {
        return Bridges.toOfficial(((Block) block).getBlockData());
    }

    public static Object fluid(Object block) {
        return call(state(block), "getFluidState");
    }

    public static Object position(Object state) {
        return whole(((BlockState) state).getLocation());
    }

    public static BlockFace face(Object direction) {
        return direction == null ? BlockFace.SELF : BlockFace.valueOf(((Enum<?>) direction).name());
    }

    /** Null for faces that are not one of the six. */
    public static Object direction(BlockFace face) {
        return switch (face) {
            case DOWN, UP, NORTH, SOUTH, WEST, EAST -> constant(type("core.Direction"), face.name());
            default -> null;
        };
    }
}
