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

    /** Fills the given location instead of a new one. */
    public static Location into(Location target, Loc place) {
        target.setWorld(Live.worlds().byId(place.w()));
        target.set(place.x(), place.y(), place.z());
        target.setYaw(place.yaw());
        target.setPitch(place.pitch());
        return target;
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
