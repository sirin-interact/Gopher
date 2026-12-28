package gopher.nms;

import static gopher.nms.Official.allocate;
import static gopher.nms.Official.call;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import com.google.common.collect.ImmutableMultimap;
import gopher.live.player.HostPlayer;
import io.netty.channel.ChannelFuture;
import io.netty.channel.ChannelHandler;
import java.lang.reflect.Field;
import java.lang.reflect.Modifier;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;

/**
 * Objects of the official classes that no constructor has seen: a server, its levels and its players. They hold what
 * plugins usually read there. The real state is in the core.
 */
final class Hollow {
    private final OfficialData data;
    private final Object server;
    private final Object serverConnection;
    private Connections connections;

    Hollow(OfficialData data, Thread serverThread) {
        this.data = data;
        server = allocate(type("server.dedicated.DedicatedServer"));
        fillCollections(server);
        set(server, "registries", data.layers);
        set(server, "serverThread", serverThread);
        set(server, "running", true);
        serverConnection = create(type("server.network.ServerConnectionListener"), server);
        set(server, "connection", serverConnection);
        Object players = allocate(type("server.dedicated.DedicatedPlayerList"));
        fillCollections(players);
        set(players, "server", server);
        set(server, "playerList", players);
    }

    @SuppressWarnings("unchecked")
    void connect(Connections connections, ChannelFuture gate) {
        this.connections = connections;
        ((List<Object>) Official.get(serverConnection, "channels")).add(gate);
    }

    Object server() {
        return server;
    }

    OfficialData data() {
        return data;
    }

    /** Fields that a constructor would have filled with an empty collection. */
    static void fillCollections(Object target) {
        for (Class<?> type = target.getClass(); type != Object.class; type = type.getSuperclass()) {
            for (Field field : type.getDeclaredFields()) {
                if ((field.getModifiers() & Modifier.STATIC) != 0 || field.getType().isPrimitive()) {
                    continue;
                }
                Object empty = emptyCollection(field.getType());
                if (empty != null) {
                    field.setAccessible(true);
                    Official.write(field, target, empty);
                }
            }
        }
    }

    private static Object emptyCollection(Class<?> type) {
        if (type == Map.class) {
            return new HashMap<>();
        }
        if (type == List.class) {
            return new ArrayList<>();
        }
        if (type == Set.class) {
            return new HashSet<>();
        }
        String name = type.getName();
        if (!name.startsWith("it.unimi.dsi.fastutil.") && !name.startsWith("java.util.")) {
            return null;
        }
        String concrete = type.isInterface()
                ? name.replaceAll("(Map|Set)$", "OpenHash$1").replaceAll("List$", "ArrayList") : name;
        try {
            return Class.forName(concrete).getConstructor().newInstance();
        } catch (ReflectiveOperationException e) {
            return null;
        }
    }

    /** What plugins look for in the listener of a connection. */
    void prepareListener(Object listener, Object connection, UUID player) {
        for (String field : List.of("connection", "server")) {
            if (Official.hasField(listener.getClass(), field)) {
                set(listener, field, field.equals("server") ? server : connection);
            }
        }
    }

    /** The ServerPlayer of a player. It is made when a plugin asks for the first time. */
    synchronized Object playerOf(HostPlayer player) {
        Object known = player.official();
        if (known != null) {
            return known;
        }
        Object handle = allocate(type("server.level.ServerPlayer"));
        set(handle, "id", player.getEntityId());
        set(handle, "uuid", player.getUniqueId());
        set(handle, "stringUUID", player.getUniqueId().toString());
        set(handle, "gameProfile", profileOf(player));
        set(handle, "server", server);
        set(handle, "bukkitEntity", player);
        Object connection = connections.connectionOf(player.getUniqueId());
        if (connection == null) {
            connection = create(type("network.Connection"), constant(type("network.protocol.PacketFlow"), "SERVERBOUND"));
        }
        Object listener = Official.get(connection, "packetListener");
        if (!type("server.network.ServerGamePacketListenerImpl").isInstance(listener)) {
            listener = allocate(type("server.network.ServerGamePacketListenerImpl"));
            prepareListener(listener, connection, player.getUniqueId());
        }
        set(listener, "player", handle);
        set(handle, "connection", listener);
        player.official(handle);
        return handle;
    }

    static Object profileOf(HostPlayer player) {
        return profileOf(player.getPlayerProfile());
    }

    /** A GameProfile, which is a record with a map of properties. */
    static Object profileOf(PlayerProfile profile) {
        Class<?> propertyType = Official.named("com.mojang.authlib.properties.Property");
        ImmutableMultimap.Builder<String, Object> properties = ImmutableMultimap.builder();
        for (ProfileProperty property : profile.getProperties()) {
            properties.put(property.getName(),
                    create(propertyType, property.getName(), property.getValue(), property.getSignature()));
        }
        return create(Official.named("com.mojang.authlib.GameProfile"), profile.getId(), profile.getName(),
                create(Official.named("com.mojang.authlib.properties.PropertyMap"), properties.build()));
    }

    /** Whether a plugin has put something between the port of the server and its connections. */
    boolean gateIsTouched(GateChannel gate) {
        for (Map.Entry<String, ChannelHandler> handler : gate.pipeline()) {
            if (WatchedPipeline.isForeign(handler.getValue())) {
                return true;
            }
            if (Official.hasField(handler.getValue().getClass(), "childHandler")) {
                ChannelHandler child = (ChannelHandler) Official.get(handler.getValue(), "childHandler");
                if (WatchedPipeline.isForeign(child)) {
                    return true;
                }
            }
        }
        return false;
    }
}
