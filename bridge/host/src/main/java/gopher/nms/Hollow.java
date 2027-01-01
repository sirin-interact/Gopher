package gopher.nms;

import static gopher.nms.Official.allocate;
import static gopher.nms.Official.call;
import static gopher.nms.Official.callStatic;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import ca.spottedleaf.common.time.TickData;
import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import com.google.common.collect.ImmutableMultimap;
import com.google.common.collect.LinkedHashMultimap;
import gopher.boot.HostServer;
import gopher.live.Live;
import gopher.live.entity.HostEntity;
import gopher.live.player.HostPlayer;
import io.netty.channel.ChannelFuture;
import io.netty.channel.ChannelHandler;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.VarHandle;
import java.lang.reflect.Field;
import java.lang.reflect.Modifier;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Queue;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.logging.Level;
import org.bukkit.Bukkit;
import org.bukkit.Location;

/**
 * Objects of the official classes that no constructor has seen: a server, its levels and its players. They hold what
 * plugins usually read there. The real state is in the core.
 */
final class Hollow {
    private final OfficialData data;
    private final Object server;
    private final Object serverConnection;
    private final HollowLevels levels;
    private final MethodHandle processPackets;
    /** What plugins want to run on the server thread. */
    private final Queue<Runnable> tasks;
    private final Object maps = MapAccess.index();
    private final Object commands = allocate(type("commands.Commands"));
    private final TickHistory ticks = new TickHistory(Bukkit::getTickTimes, 5 * TickHistory.SECOND);
    private Connections connections;

    @SuppressWarnings("unchecked")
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
        if (Official.hasField(players.getClass(), "registries")) {
            set(players, "registries", data.layers);
        }
        set(players, "playerIo", StandIns.storage());
        set(server, "playerList", players);
        fillServer();
        Object store = MapAccess.store(server, data.access);
        if (Official.hasField(server.getClass(), "savedDataStorage")) {
            set(server, "savedDataStorage", store);
        }
        levels = new HollowLevels(data, server, store);
        Object processor = create(type("network.PacketProcessor"), serverThread);
        set(server, "packetProcessor", processor);
        processPackets = Official.handle(processor.getClass(), "processQueuedPackets").bindTo(processor);
        tasks = (Queue<Runnable>) Official.get(server, "processQueue");
        set(server, "storageSource", allocate(type("world.level.storage.LevelStorageSource$LevelStorageAccess")));
        set(server, "tickRateManager", create(type("server.ServerTickRateManager"), server));
        set(server, "tickTimes1m", new TickData(ticks::sortedMinute));
        for (int seconds : new int[] {5, 10, 60}) {
            set(server, "tickTimes" + seconds + "s", new TickData(() -> ticks.last(seconds * TickHistory.SECOND)));
        }
    }

    /** What the constructor of a player asks the server for. */
    private void fillServer() {
        set(server, "fixerUpper", callStatic(type("util.datafix.DataFixers"), "getDataFixer"));
        set(server, "settings", create(type("server.dedicated.DedicatedServerSettings"), Path.of("server.properties")));
        Object features = call(constant(type("world.flag.FeatureFlags"), "REGISTRY"), "allFlags");
        Object survival = constant(type("world.level.GameType"), "SURVIVAL");
        set(server, "worldData", Stand.in(type("world.level.storage.WorldData"),
                Map.of("enabledFeatures", features, "getGameType", survival)));
        set(server, "scoreboard", create(type("server.ServerScoreboard"), server));
        set(server, "options", call(create(Official.named("joptsimple.OptionParser")), "parse", (Object) new String[0]));
        set(server, "services", services());
        set(server, "debugSubscribers", create(type("util.debug.ServerDebugSubscribers"), server));
        Object recipes = allocate(type("world.item.crafting.RecipeManager"));
        fillCollections(recipes);
        // Plugins can edit their own recipe index. Never write to the shared empty map.
        Object index = create(type("world.item.crafting.RecipeMap"), LinkedHashMultimap.create(), new LinkedHashMap<>());
        set(recipes, "recipes", index);
        set(recipes, "enabledFlags", features);
        Object managers = allocate(type("server.ReloadableServerResources"));
        set(managers, "recipes", recipes);
        if (Official.exists("server.ReloadableServerRegistries$Holder")) {
            set(managers, "fullRegistryHolder", create(type("server.ReloadableServerRegistries$Holder"), data.access));
        }
        set(server, "resources", create(type("server.MinecraftServer$ReloadableResources"), null, managers));
    }

    /** Plugins look up players by their names there, and ask Mojang for profiles. Nobody is asked before that. */
    private static Object services() {
        Class<?> type = type("server.Services");
        Object accounts = AccountProfiles.services();
        return create(type, Arrays.stream(type.getRecordComponents()).map(part -> switch (part.getName()) {
            case "sessionService" -> call(accounts, "createMinecraftSessionService");
            case "servicesKeySet" -> call(accounts, "getServicesKeySet");
            case "profileRepository" -> call(accounts, "createProfileRepository");
            case "nameToIdCache" -> people();
            default -> null;
        }).toArray());
    }

    private static Object people() {
        Object people = allocate(type("server.players.CachedUserNameToIdResolver"));
        fillCollections(people);
        return people;
    }

    /** The statistics and advancements of a player are not here. */
    Object emptyStatistics() {
        return create(type("stats.ServerStatsCounter"), server, Path.of("no", "statistics"));
    }

    static Object emptyAdvancements() {
        Object advancements = allocate(type("server.PlayerAdvancements"));
        fillCollections(advancements);
        return advancements;
    }

    /** The commands of the server. What plugins add to them become commands like those that they register. */
    Object commands() {
        Object dispatcher = ((HostServer) Bukkit.getServer()).commands().dispatcher();
        set(commands, "upstreamDispatcher", dispatcher);
        if (Official.hasField(commands.getClass(), "dispatcher")) {
            set(commands, "dispatcher", dispatcher);
        } else if ((boolean) Official.get(server, "running")) {
            // During shutdown plugins only need the live dispatcher to unregister their nodes.
            set(commands, "parseBox", callStatic(type("commands.ParseBox"), "fromFullTree", dispatcher));
            set(commands, "suggestionBox", callStatic(type("commands.SuggestionBox"), "fromFullTree", dispatcher));
        }
        return commands;
    }

    /** What counts the maps. */
    Object maps() {
        return maps;
    }

    HollowLevels levels() {
        return levels;
    }

    void tick() {
        ticks.tick();
        Official.write(Official.field(server.getClass(), "currentTick"), null, Live.tick());
        set(server, "recentTps", Bukkit.getTPS());
        Live.players().online().forEach(player -> PlayerAccess.clock(((HostPlayer) player).official()));
        Loans.tick();
        Newcomers.tick();
        attempt(() -> {
            try {
                processPackets.invokeExact();
            } catch (Throwable e) {
                throw Official.rethrow(e);
            }
        });
        for (int left = tasks.size(); left > 0; left--) {
            attempt(tasks.remove());
        }
    }

    /** Plugins may leave nonsense in official objects, and their tasks may fail. Everything else goes on. */
    static void attempt(Runnable work) {
        try {
            work.run();
        } catch (Throwable e) {
            Live.logger().log(Level.SEVERE, "A plugin has given work to the server that failed", e);
        }
    }

    Connections connections() {
        return connections;
    }

    @SuppressWarnings("unchecked")
    void connect(Connections connections, ChannelFuture gate) {
        this.connections = connections;
        ((List<Object>) Official.get(serverConnection, "channels")).add(gate);
    }

    void watch(UUID player) {
        connections.watch(player);
    }

    PlayerConnection playerConnection(Object connection) {
        return connections.of(connection);
    }

    /** Fills the fields in which a real CraftServer keeps the official server. */
    void adorn(Object craftServer) {
        set(craftServer, "console", server);
        set(server, "server", craftServer);
        set(craftServer, "playerList", Official.get(server, "playerList"));
    }

    /** Loads what the first player would have to wait for. */
    static void warmUp() {
        for (String name : List.of("server.level.ServerPlayer", "server.level.ServerLevel",
                "server.network.ServerGamePacketListenerImpl", "world.item.ItemStack")) {
            for (Class<?> type = type(name); type != null; type = type.getSuperclass()) {
                type.getDeclaredMethods();
                type.getDeclaredFields();
            }
        }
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
        if (type == Queue.class) {
            return new ConcurrentLinkedQueue<>();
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

    /**
     * The ServerPlayer of a player. It is made when a plugin asks for the first time. During the login there is no connection
     * yet, so it gets one later. The network thread may wait for this lock, so nobody may wait for that thread inside.
     */
    Object playerOf(HostPlayer player) {
        UUID id = player.getUniqueId();
        boolean plays = Live.players().byUuid(id) == player; // the same account may be in the game while it logs in once more
        Object connection = plays ? connections.connectionOf(id) : null;
        synchronized (this) {
            Object handle = player.official();
            if (handle == null) {
                handle = newPlayer(player);
                join(handle, player, connection);
                player.official(handle);
            } else if (connection != null && isEarly(handle)) {
                join(handle, player, connection);
            }
            return handle;
        }
    }

    /** The official entity behind one that is no player. It is made when a plugin asks for the first time. */
    synchronized Object entityOf(HostEntity entity) {
        Object handle = entity.official();
        if (handle == null) {
            Object kind = Constants.entityType(entity.getType());
            handle = call(Official.get(kind, "factory"), "create", kind, levels.of(entity.getWorld()));
            call(handle, "setUUID", entity.getUniqueId());
            set(handle, "bukkitEntity", entity);
            Newcomers.inWorld(handle, !entity.isGone());
            MobMinds.adopt(handle, entity);
            entity.official(handle);
        }
        return handle;
    }

    /** Whether somebody asked for it before the player was in the game. */
    static boolean isEarly(Object handle) {
        return (boolean) Official.get(handle, "early");
    }

    private Object newPlayer(HostPlayer player) {
        Object handle = create(type("server.level.ServerPlayer"), server, levels.of(player.getWorld()), profileOf(player),
                callStatic(type("server.level.ClientInformation"), "createDefault"));
        Location at = player.getLocation();
        call(handle, "absSnapTo", at.getX(), at.getY(), at.getZ(), at.getYaw(), at.getPitch());
        set(handle, "bukkitEntity", player);
        PlayerAccess.clock(handle);
        Newcomers.inWorld(handle, true);
        PackAccess.connect(handle, player);
        ChunkSystem.connect(handle, player);
        return handle;
    }

    /** Like on a real server, there is no connection before the player joins. */
    private void join(Object handle, HostPlayer player, Object connection) {
        call(handle, "setId", player.getEntityId());
        if (connection == null) {
            set(handle, "early", true);
            return;
        }
        Object listener = Official.get(connection, "packetListener");
        if (!type("server.network.ServerGamePacketListenerImpl").isInstance(listener)) {
            listener = allocate(type("server.network.ServerGamePacketListenerImpl"));
            prepareListener(listener, connection, player.getUniqueId());
        }
        set(listener, "player", handle);
        set(handle, "connection", listener);
        VarHandle.releaseFence();
        set(handle, "early", false); // last, because other threads look at it without the lock
    }

    static Object profileOf(HostPlayer player) {
        return profileOf(player.getPlayerProfile());
    }

    static Object profileOf(PlayerProfile profile) {
        Class<?> propertyType = Official.named("com.mojang.authlib.properties.Property");
        ImmutableMultimap.Builder<String, Object> properties = ImmutableMultimap.builder();
        for (ProfileProperty property : profile.getProperties()) {
            properties.put(property.getName(),
                    create(propertyType, property.getName(), property.getValue(), property.getSignature()));
        }
        return newProfile(profile.getId(), profile.getName(), properties.build());
    }

    /** A GameProfile, which is a record with a map of properties. */
    static Object newProfile(UUID id, String name, ImmutableMultimap<String, Object> properties) {
        return create(Official.named("com.mojang.authlib.GameProfile"), id, name,
                create(Official.named("com.mojang.authlib.properties.PropertyMap"), properties));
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
