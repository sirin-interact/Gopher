package gopher.extractor;

import static gopher.extractor.Reflect.allocate;
import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.callStatic;
import static gopher.extractor.Reflect.construct;
import static gopher.extractor.Reflect.game;
import static gopher.extractor.Reflect.gameOrNull;
import static gopher.extractor.Reflect.get;
import static gopher.extractor.Reflect.getStatic;
import static gopher.extractor.Reflect.hasField;
import static gopher.extractor.Reflect.read;
import static gopher.extractor.Reflect.set;
import static gopher.extractor.Reflect.stub;

import java.lang.reflect.Field;
import java.lang.reflect.RecordComponent;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;

/** A server level that was never constructed, with just enough state for entity and menu constructors. */
final class HollowLevel {
    final Object level;
    private final Game game;

    HollowLevel(Game game) {
        this.game = game;
        level = allocate(game("server.level.ServerLevel"));
        Object chunks = allocate(game("server.level.ServerChunkCache"));
        Object chunkMap = allocate(game("server.level.ChunkMap"));
        Object data = stub(game("world.level.storage.ServerLevelData"), Map.of());
        set(level, "registryAccess", game.access);
        set(level, "dimensionTypeRegistration", firstHolder("dimension_type"));
        set(level, "random", Game.newRandom());
        set(level, "dimension", getStatic(game("world.level.Level"), "OVERWORLD"));
        set(level, "damageSources", construct(game("world.damagesource.DamageSources"), game.access));
        set(level, "levelData", data);
        set(level, "serverLevelData", data);
        set(level, "chunkSource", chunks);
        set(chunks, "chunkMap", chunkMap);
        List.of(level, chunks, chunkMap).forEach(HollowLevel::fillCollections);
        if (hasField(level.getClass(), "thread")) {
            set(level, "thread", Thread.currentThread());
        }
        set(level, "server", hollowServer());
        set(level, "environmentAttributes", call(callStatic(game("world.attribute.EnvironmentAttributeSystem"), "builder"), "build"));
        set(chunkMap, "worldGenContext", worldGenContext());
        addBiomes();
    }

    private Object firstHolder(String registry) {
        return ((Optional<?>) call(game.registry(registry), "get", 0)).orElseThrow();
    }

    private void addBiomes() {
        Class<?> source = gameOrNull("world.level.biome.BiomeManager$NoiseBiomeSource");
        if (source != null) {
            Object biomes = stub(source, Map.of("getNoiseBiome", firstHolder("worldgen/biome")));
            set(level, "biomeManager", construct(game("world.level.biome.BiomeManager"), biomes, 0L));
        }
    }

    private static Object worldGenContext() {
        Class<?> type = game("world.level.chunk.status.WorldGenContext");
        Class<?> generator = game("world.level.chunk.ChunkGenerator");
        RecordComponent[] components = type.getRecordComponents();
        Object[] arguments = new Object[components.length];
        for (int i = 0; i < arguments.length; i++) {
            if (components[i].getType() == generator) {
                arguments[i] = allocate(game("world.level.levelgen.DebugLevelSource"));
            }
        }
        return construct(type, arguments);
    }

    private static Object hollowServer() {
        Object server = allocate(game("gametest.framework.GameTestServer"));
        fillCollections(server);
        Class<?> debugSubscribers = gameOrNull("util.debug.ServerDebugSubscribers");
        if (debugSubscribers != null) {
            set(server, "debugSubscribers", construct(debugSubscribers, server));
        }
        set(server, "worldData", stub(game("world.level.storage.WorldData"), Map.of("enabledFeatures", Game.allFeatures())));
        set(server, "scoreboard", construct(game("server.ServerScoreboard"), server));
        Object recipes = allocate(game("world.item.crafting.RecipeManager"));
        fillCollections(recipes);
        Object managers = allocate(game("server.ReloadableServerResources"));
        set(managers, "recipes", recipes);
        set(server, "resources", construct(game("server.MinecraftServer$ReloadableResources"), null, managers));
        return server;
    }

    private static void fillCollections(Object target) {
        for (Class<?> type = target.getClass(); type != Object.class; type = type.getSuperclass()) {
            for (Field field : type.getDeclaredFields()) {
                if (Reflect.isStatic(field.getModifiers()) || field.getType().isPrimitive() || read(field, target) != null) {
                    continue;
                }
                Object empty = emptyCollection(field.getType());
                if (empty != null) {
                    write(field, target, empty);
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
        if (!name.startsWith("it.unimi.dsi.fastutil") && !name.startsWith("java.util.")) {
            return null;
        }
        String concrete = type.isInterface() ? name.replaceAll("(Map|Set)$", "OpenHash$1").replaceAll("List$", "ArrayList") : name;
        try {
            return Class.forName(concrete).getConstructor().newInstance();
        } catch (ReflectiveOperationException e) {
            return null;
        }
    }

    private static void write(Field field, Object target, Object value) {
        try {
            field.set(target, value);
        } catch (IllegalAccessException e) {
            throw new IllegalStateException(e);
        }
    }

    Object instantiate(Object entityType) {
        Object factory = get(entityType, "factory");
        return Reflect.invoke(Reflect.methods(factory.getClass(), "create", 2, false).getFirst(), factory, entityType, level);
    }

    /** A server player that owns an inventory, enough to open every menu. */
    Object playerInventory() {
        Object player = allocate(game("server.level.ServerPlayer"));
        set(player, "level", level);
        set(player, "random", Game.newRandom());
        Object inventory = construct(game("world.entity.player.Inventory"), player, construct(game("world.entity.EntityEquipment")));
        set(player, "inventory", inventory);
        return inventory;
    }
}
