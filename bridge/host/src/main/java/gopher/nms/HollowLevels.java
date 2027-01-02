package gopher.nms;

import static gopher.nms.Official.allocate;
import static gopher.nms.Official.call;
import static gopher.nms.Official.callStatic;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import com.google.common.base.Suppliers;
import gopher.live.Live;
import gopher.live.LiveUnsafe;
import gopher.live.world.HostWorld;
import java.lang.reflect.Field;
import java.lang.reflect.RecordComponent;
import java.util.AbstractList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.Supplier;
import net.kyori.adventure.key.Key;
import org.bukkit.World;
import org.bukkit.WorldBorder;

/**
 * Levels in which nothing lives. They let plugins make entities, which then exist only for the packets that describe
 * them.
 */
final class HollowLevels {
    /** Entities that exist only for plugins must not have the number of one in the core, which counts from 1. */
    static final int FIRST_ENTITY = 1 << 30;

    private final OfficialData data;
    private final Object server;
    private final Object store;
    private final Supplier<Object> containers;

    private record Crowd(int tick, long revision, List<Object> players) {}

    private record Fence(int tick, Object border) {}

    /** All that belongs to a world. The world has it, because plugins may keep and ask one that has been closed. */
    private static final class Land {
        private Object level;
        private volatile Crowd crowd;
        private volatile Fence fence;
    }

    private static synchronized Land landOf(World world) {
        HostWorld host = (HostWorld) world;
        if (host.official() instanceof Land land) {
            return land;
        }
        Land land = new Land();
        host.official(land);
        return land;
    }

    HollowLevels(OfficialData data, Object server, Object store) {
        for (String owner : List.of("world.entity.Entity", "world.level.Level", "server.level.ServerLevel", "server.MinecraftServer")) {
            if (Official.hasField(type(owner), "ENTITY_COUNTER")) {
                LiveUnsafe.entityCounter((AtomicInteger) constant(type(owner), "ENTITY_COUNTER"));
            }
        }
        this.data = data;
        // The factory fixes the bit width of direct palettes. Wait for the first world so
        // the calculation includes the states registered by bootstrappers.
        containers = Suppliers.memoize(() ->
                callStatic(type("world.level.chunk.PalettedContainerFactory"), "create", data.access));
        this.server = server;
        this.store = store;
    }

    /** What makes the sections of chunks. */
    Object containers() {
        return containers.get();
    }

    synchronized Object of(World world) {
        Land land = landOf(world);
        if (land.level == null) {
            land.level = build(world);
        }
        return land.level;
    }

    /** Plugins ask often, also from their own threads, so one answer has to do for a tick. No lock is held meanwhile. */
    List<Object> players(World world) {
        int now = Live.tick();
        long revision = Live.region().rosterRevision();
        Land land = landOf(world);
        Crowd known = land.crowd;
        if (known == null || known.tick != now || known.revision != revision) {
            known = new Crowd(now, revision, world.getPlayers().stream().map(Handles::player).toList());
            land.crowd = known;
        }
        return known.players;
    }

    /** Nobody may stay in memory because somebody has asked for all players once. */
    void playerLeft() {
        Live.worlds().all().forEach(world -> landOf(world).crowd = null);
    }

    /** Those who draw a map ask for every block. What plugins do to it lasts until the next tick. */
    Object border(World world) {
        int now = Live.tick();
        Land land = landOf(world);
        Fence known = land.fence;
        if (known != null && known.tick == now) {
            return known.border;
        }
        WorldBorder ours = world.getWorldBorder();
        Object border = known == null ? create(type("world.level.border.WorldBorder")) : known.border;
        call(border, "setCenter", ours.getCenter().getX(), ours.getCenter().getZ());
        call(border, "setSize", ours.getSize());
        land.fence = new Fence(now, border);
        return border;
    }

    private Object build(World world) {
        Object level = allocate(type("server.level.ServerLevel"));
        Object chunks = allocate(type("server.level.ServerChunkCache"));
        Object chunkMap = allocate(type("server.level.ChunkMap"));
        Hollow.fillCollections(level);
        Hollow.fillCollections(chunks);
        Hollow.fillCollections(chunkMap);
        Stand.Reply time = none -> world.getGameTime();
        Stand.Reply hardness = none -> difficulty(world);
        Stand.Reply spawn = none -> LevelAccess.spawn(level);
        Object levelData = Stand.in(type("world.level.storage.ServerLevelData"), Map.of("getLevelName", world.getName(),
                "getGameTime", time, "getDifficulty", hardness, "getRespawnData", spawn));
        set(level, "server", server);
        set(level, "capturedBlockStates", new LinkedHashMap<>());
        set(level, "thread", Official.get(server, "serverThread"));
        set(level, "registryAccess", data.access);
        set(level, "dimension", dimensionKey(world.key()));
        set(level, "dimensionTypeRegistration", dimensionType(world));
        set(level, "random", callStatic(type("util.RandomSource"), "create"));
        set(level, "waypointManager", create(type("server.waypoints.ServerWaypointManager")));
        set(level, "damageSources", create(type("world.damagesource.DamageSources"), data.access));
        set(level, "levelData", levelData);
        setLevelData(level, levelData);
        if (Official.hasField(level.getClass(), "levelStorageAccess")) {
            set(level, "levelStorageAccess", Official.get(server, "storageSource"));
        }
        set(level, "palettedContainerFactory", containers());
        set(level, "pathTypesByPosCache", create(type("world.level.pathfinder.PathTypeCache")));
        set(level, "chunkSource", chunks);
        set(level, "bukkitWorld", world);
        set(level, "uuid", world.getUID());
        set(level, "spigotConfig", Ranges.of(world));
        set(level, "players", new AbstractList<>() {
            @Override
            public Object get(int index) {
                return players(world).get(index);
            }

            @Override
            public int size() {
                return players(world).size();
            }
        });
        set(level, "environmentAttributes",
                call(callStatic(type("world.attribute.EnvironmentAttributeSystem"), "builder"), "build"));
        set(chunks, "chunkMap", chunkMap);
        set(chunks, "level", level);
        set(chunks, "lightEngine", LevelLight.engine(level));
        set(chunks, Official.hasField(chunks.getClass(), "savedDataStorage") ? "savedDataStorage" : "dataStorage", store);
        set(chunkMap, "level", level);
        set(chunkMap, "worldGenContext", worldGenContext(level));
        set(level, "entityManager", Newcomers.manager(level));
        set(level, "waypointManager", create(type("server.waypoints.ServerWaypointManager")));
        addBiomes(level, world);
        set(world, "worldBorder", world.getWorldBorder());
        set(world, "world", level);
        return level;
    }

    /** Paper has a field of the same name, with a type of its own. */
    private static void setLevelData(Object level, Object levelData) {
        for (Field field : level.getClass().getDeclaredFields()) {
            if (field.getName().equals("serverLevelData")) {
                field.setAccessible(true);
                Object data = levelData;
                if (!field.getType().isInstance(levelData)) {
                    data = allocate(field.getType());
                    set(data, "level", level);
                }
                Official.write(field, level, data);
            }
        }
    }

    /** Some mobs ask the generator how deep the sea is. */
    private static Object worldGenContext(Object level) {
        Class<?> generator = type("world.level.chunk.ChunkGenerator");
        RecordComponent[] components = type("world.level.chunk.status.WorldGenContext").getRecordComponents();
        Object[] arguments = new Object[components.length];
        for (int i = 0; i < arguments.length; i++) {
            if (components[i].getType() == generator) {
                arguments[i] = allocate(type("world.level.levelgen.DebugLevelSource"));
            } else if (components[i].getType().isInstance(level)) {
                arguments[i] = level;
            }
        }
        return create(type("world.level.chunk.status.WorldGenContext"), arguments);
    }

    private static Object difficulty(World world) {
        return constant(type("world.Difficulty"), world.getDifficulty().name());
    }

    private static Object dimensionKey(Key key) {
        return callStatic(type("resources.ResourceKey"), "create",
                constant(type("core.registries.Registries"), "DIMENSION"), Bridges.toOfficial(key));
    }

    private Object dimensionType(World world) {
        String name = switch (world.getEnvironment()) {
            case NETHER -> "the_nether";
            case THE_END -> "the_end";
            default -> "overworld";
        };
        return holder("DIMENSION_TYPE", Key.key(name));
    }

    private Object holder(String registry, Key key) {
        Object entries = call(data.access, "lookupOrThrow", constant(type("core.registries.Registries"), registry));
        return ((Optional<?>) call(entries, "get", Bridges.toOfficial(key))).orElseThrow();
    }

    private static void addBiomes(Object level, World world) {
        Class<?> managerType = type("world.level.biome.BiomeManager");
        Class<?> source = managerType.getConstructors()[0].getParameterTypes()[0];
        Stand.Reply biome = at -> LevelAccess.biome(level, (int) at[0], (int) at[1], (int) at[2]);
        Map<String, Object> answers = Map.of("getNoiseBiome", biome);
        Object manager = create(managerType, Stand.in(source, answers), world.getSeed());
        for (String field : new String[] {"biomeManager", "uncachedBiomeResolver"}) {
            if (Official.hasField(level.getClass(), field)) {
                Class<?> kind = Official.field(level.getClass(), field).getType();
                set(level, field, kind.isInstance(manager) ? manager : Stand.in(kind, answers));
            }
        }
    }
}
