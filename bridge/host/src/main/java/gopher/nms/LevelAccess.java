package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.create;
import static gopher.nms.Official.type;

import java.lang.invoke.MethodHandle;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.entity.Player;

/** What plugins do to a hollow level happens in the world of the core. */
public final class LevelAccess {
    private static final int EVENT_DISTANCE = 64;
    private static final int UPDATE_NEIGHBOURS = 1;
    private static final Class<?> VECTOR = type("core.Vec3i");
    private static final MethodHandle X = Official.handle(VECTOR, "getX");
    private static final MethodHandle Y = Official.handle(VECTOR, "getY");
    private static final MethodHandle Z = Official.handle(VECTOR, "getZ");
    private LevelAccess() {}

    static World world(Object level) {
        return (World) Official.get(level, "bukkitWorld");
    }

    static Block block(Object level, Object position) {
        try {
            return world(level).getBlockAt((int) X.invokeExact(position), (int) Y.invokeExact(position),
                    (int) Z.invokeExact(position));
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }

    public static Object blockState(Object level, Object position) {
        return Bridges.toOfficial(block(level, position).getBlockData());
    }

    public static Object fluidState(Object level, Object position) {
        return call(blockState(level, position), "getFluidState");
    }

    public static boolean setBlock(Object level, Object position, Object state, int flags, int depth) {
        Block block = block(level, position);
        block.setBlockData(Bridges.fromOfficialState(state), (flags & UPDATE_NEIGHBOURS) != 0);
        return true;
    }

    public static boolean destroyBlock(Object level, Object position, boolean drops, Object breaker, int depth) {
        Block block = block(level, position);
        if (block.isEmpty()) {
            return false;
        }
        if (drops) {
            return block.breakNaturally(true);
        }
        block.setType(Material.AIR);
        return true;
    }

    public static boolean removeBlock(Object level, Object position, boolean moved) {
        return destroyBlock(level, position, false, null, 0);
    }

    public static boolean isLoaded(Object level, Object position) {
        Block block = block(level, position);
        return block.getWorld().isChunkLoaded(block.getX() >> 4, block.getZ() >> 4);
    }

    public static boolean isChunkLoaded(Object chunks, int x, int z) {
        return world(Official.get(chunks, "level")).isChunkLoaded(x, z);
    }

    /** Nothing moves in a hollow level, so nothing has to collide. */
    public static Object noChunk(Object level, int x, int z) {
        return null;
    }

    /** Players nearby see or hear it. */
    public static void levelEvent(Object level, Object cause, int event, Object position, int data) {
        Object packet = create(type("network.protocol.game.ClientboundLevelEventPacket"), event, position, data, false);
        Location at = block(level, position).getLocation();
        for (Player player : at.getNearbyPlayers(EVENT_DISTANCE)) {
            if (cause == null || player.getEntityId() != (int) call(cause, "getId")) {
                call(Official.get(Handles.player(player), "connection"), "send", packet);
            }
        }
    }

    /** The core drops the experience of a block itself. */
    public static int noExperience(Object block, Object state, Object level, Object position, Object tool, boolean drops) {
        return 0;
    }
}
