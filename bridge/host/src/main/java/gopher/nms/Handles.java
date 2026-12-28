package gopher.nms;

import gopher.live.entity.HostEntity;
import gopher.live.player.HostPlayer;

/** What the getHandle methods of the CraftBukkit classes and their counterparts in the official classes return. */
public final class Handles {
    private Handles() {}

    public static Object server(Object server) {
        return Internals.hollow().server();
    }

    public static Object anyServer() {
        return Internals.hollow().server();
    }

    public static Object playerList(Object server) {
        return Official.get(Internals.hollow().server(), "playerList");
    }

    public static Object player(Object player) {
        Object handle = ((HostPlayer) player).official();
        return handle != null ? handle : Internals.hollow().playerOf((HostPlayer) player);
    }

    /** Only players have an object behind them so far. */
    public static Object entity(Object entity) {
        if (entity instanceof HostPlayer) {
            return player(entity);
        }
        throw new UnsupportedOperationException("Gopher has no internals for entities other than players");
    }

    public static Object profile(Object player) {
        return Official.get(player(player), "gameProfile");
    }

    public static Object entityOf(Object official) {
        Object entity = Official.get(official, "bukkitEntity");
        if (entity == null) {
            throw new IllegalStateException("this entity exists only inside the plugin that made it, not on the server");
        }
        return (HostEntity) entity;
    }

    public static Object connectionOf(Object listener) {
        return Official.get(listener, "connection");
    }
}
