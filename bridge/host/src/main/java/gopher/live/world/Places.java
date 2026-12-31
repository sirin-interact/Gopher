package gopher.live.world;

import gopher.gen.Loc;
import gopher.live.Live;
import org.bukkit.Location;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;

/** Conversion of places between the bridge and the API. */
public final class Places {
    private static final int NO_FACE = 255;
    /** In the order of the bridge. */
    private static final BlockFace[] FACES =
            {BlockFace.DOWN, BlockFace.UP, BlockFace.NORTH, BlockFace.SOUTH, BlockFace.WEST, BlockFace.EAST};

    private Places() {}

    public static Location toJava(Loc place) {
        return new Location(Live.worlds().byId(place.w()), place.x(), place.y(), place.z(), place.yaw(), place.pitch());
    }

    /** The same place in a world. */
    static Location in(HostWorld world, Location at) {
        return new Location(world, at.getX(), at.getY(), at.getZ());
    }

    /** Fills the given location instead of a new one. */
    public static Location into(Location target, Loc place) {
        HostWorld world = Live.worlds().byId(place.w());
        // Setting the world creates a new weak reference. A plugin's own setter must still run.
        if (world == null || target.getClass() != Location.class || !sameWorld(target, world)) {
            target.setWorld(world);
        }
        target.set(place.x(), place.y(), place.z());
        target.setYaw(place.yaw());
        target.setPitch(place.pitch());
        return target;
    }

    private static boolean sameWorld(Location target, HostWorld world) {
        try {
            return target.getWorld() == world;
        } catch (IllegalArgumentException | IllegalStateException unloaded) {
            // The previous world may have been unloaded and its reference cleared.
            return false;
        }
    }

    public static Loc toWire(Location place) {
        return new Loc(Worlds.idOf(place.getWorld()), place.getX(), place.getY(), place.getZ(), place.getYaw(),
                place.getPitch());
    }

    public static BlockFace face(int number) {
        return number == NO_FACE ? BlockFace.SELF : FACES[number];
    }

    public static int number(BlockFace face) {
        for (int i = 0; i < FACES.length; i++) {
            if (FACES[i] == face) {
                return i;
            }
        }
        return NO_FACE;
    }

    public static Block block(int world, int x, int y, int z) {
        HostWorld found = Live.worlds().byId(world);
        if (found == null) {
            throw new IllegalStateException("the core named an unknown world " + world);
        }
        return found.getBlockAt(x, y, z);
    }
}
