package gopher.nms;

import gopher.live.entity.HostEntity;
import gopher.live.player.HostPlayer;
import java.util.Queue;
import org.bukkit.Bukkit;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.command.CommandSender;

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

    /** Runs work on the server thread like the official server: at once when this is it, otherwise in the next tick. */
    @SuppressWarnings("unchecked")
    public static void execute(Object server, Runnable work) {
        if (Bukkit.isPrimaryThread()) {
            work.run();
        } else {
            ((Queue<Runnable>) Official.get(server, "processQueue")).add(work);
        }
    }

    /** What the official server knows of somebody who runs a command. */
    public static Object commandSource(CommandSender sender) {
        Object source = Official.allocate(Official.type("commands.CommandSourceStack"));
        Official.set(source, "server", Internals.hollow().server());
        Official.set(source, "bukkitSender", sender);
        if (sender instanceof HostPlayer player) {
            Official.set(source, "entity", player(player));
        }
        return source;
    }

    public static CommandSender senderOf(Object source) {
        return (CommandSender) Official.get(source, "bukkitSender");
    }

    /** Paper lets the caller choose whether plugins hear of these. Nobody would, because the entity is not in the core. */
    public static void sitInPose(Object animal, boolean sits, boolean announced) {
        Official.call(animal, "setInSittingPose", sits);
    }

    public static void sit(Object fox, boolean sits, boolean announced) {
        Official.call(fox, "setSitting", sits);
    }

    public static void useItem(Object living, Object hand, boolean again) {
        Official.call(living, "startUsingItem", hand);
    }

    public static Object blockState(Object state) {
        return Bridges.toOfficial(((BlockState) state).getBlockData());
    }

    public static Object position(Object block) {
        Block at = (Block) block;
        return Official.create(Official.type("core.BlockPos"), at.getX(), at.getY(), at.getZ());
    }

    public static Object craftWorld(Object block) {
        return ((Block) block).getWorld();
    }

    public static Object levelAt(Object block) {
        return level(((Block) block).getWorld());
    }

    public static Object level(Object world) {
        return Internals.hollow().levels().of((World) world);
    }

    public static Object worldOf(Object level) {
        return Official.get(level, "bukkitWorld");
    }

    public static Object statistics(Object players, Object player) {
        return Internals.hollow().emptyStatistics();
    }

    public static Object advancements(Object players, Object player) {
        return Hollow.emptyAdvancements();
    }

    /** Makes the next look for changes find this one, even if the value is the old one. */
    public static void markDirty(Object entityData, Object accessor) {
        Official.call(Official.call(entityData, "getItem", accessor), "setDirty", true);
        Official.set(entityData, "isDirty", true);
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
