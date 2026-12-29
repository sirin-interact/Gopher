package gopher.helper;

import static gopher.helper.Reflect.allocate;
import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.callStatic;
import static gopher.helper.Reflect.construct;
import static gopher.helper.Reflect.game;
import static gopher.helper.Reflect.get;
import static gopher.helper.Reflect.getStatic;
import static gopher.helper.Reflect.implement;
import static gopher.helper.Reflect.set;

import java.util.Collection;
import java.util.List;
import java.util.Optional;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.Executor;

/**
 * The classes of the official server with the settings of one world. The server object only holds what the levels ask for:
 * it is never started, has no port and no tick.
 */
final class Game {
    private static final String LEVEL = "terrain";

    final Object server;
    final Object registries;
    final Object access;

    /** Must run on the thread that will also run the levels. */
    Game(World world) {
        Bootstrap.run();
        callStatic(game("world.level.chunk.storage.RegionFileVersion"), "configure", "lz4"); // for our own files, which nobody else reads
        access = call(callStatic(game("world.level.storage.LevelStorageSource"), "createDefault", world.scratch()), "createAccess", LEVEL);
        Object packs = callStatic(game("server.packs.repository.ServerPacksSource"), "createPackRepository", world.datapacks(),
            call(call(access, "parent"), "getWorldDirValidator"));
        call(packs, "reload");
        Object stem = load(world, packs);
        Class<?> type = game("gametest.framework.GameTestServer");
        server = Reflect.accepts(type, 6)
            ? construct(type, Thread.currentThread(), access, packs, stem, Optional.empty(), false)
            : construct(type, Thread.currentThread(), access, packs, stem, Optional.empty(), false, 1);
        Object players = allocate(game("server.dedicated.DedicatedPlayerList"));
        set(players, "players", List.of()); // whom the game tells about the rules of a debug world
        set(server, "playerList", players);
        registries = call(get(server, "registries"), "compositeAccess");
        call(server, "createLevels");
    }

    private static Object load(World world, Object packs) {
        Object nbt = getStatic(game("nbt.NbtOps"), "INSTANCE");
        Object config = parse(getStatic(game("world.level.WorldDataConfiguration"), "CODEC"), nbt, world.level());
        Object init = construct(game("server.WorldLoader$InitConfig"),
            construct(game("server.WorldLoader$PackConfig"), packs, config, false, false),
            getStatic(game("commands.Commands$CommandSelection"), "DEDICATED"),
            getStatic(game("server.permissions.LevelBasedPermissionSet"), "OWNER"));
        Object settings = implement(game("server.WorldLoader$WorldDataSupplier"), arguments -> settings(arguments[0], config, nbt, world));
        Class<?> stem = game("server.WorldStem");
        Object result = implement(game("server.WorldLoader$ResultFactory"), arguments -> construct(stem, arguments));
        Executor background = (Executor) callStatic(game("util.Util"), "backgroundExecutor");
        Executor here = Runnable::run;
        return ((CompletableFuture<?>) callStatic(game("server.WorldLoader"), "load", init, settings, result, background, here)).join();
    }

    private static Object settings(Object context, Object config, Object nbt, World world) {
        String loaded = Reflect.has(context.getClass(), "datapackWorldgen", 0) ? "datapackWorldgen" : "datapackWorldRegistries";
        Object ops = callStatic(game("resources.RegistryOps"), "create", nbt, call(context, loaded));
        Object generation = parse(getStatic(game("world.level.levelgen.WorldGenSettings"), "CODEC"), ops, world.settings());
        Object stems = call(call(context, "datapackDimensions"), "lookupOrThrow", getStatic(game("core.registries.Registries"), "LEVEL_STEM"));
        Object dimensions = call(call(generation, "dimensions"), "bake", stems);
        Object special = call(dimensions, "specialWorldProperty");
        Object stability = call(dimensions, "lifecycle");
        Object survival = getStatic(game("world.level.GameType"), "SURVIVAL");
        Class<?> levelSettings = game("world.level.LevelSettings");
        Class<?> levelData = game("world.level.storage.PrimaryLevelData");
        Object data;
        Object cookie;
        if (Reflect.hasGame("world.level.LevelSettings$DifficultySettings")) {
            Object difficulty = getStatic(game("world.level.LevelSettings$DifficultySettings"), "DEFAULT");
            data = construct(levelData, construct(levelSettings, LEVEL, survival, difficulty, false, config), special, stability);
            cookie = construct(game("world.level.storage.LevelDataAndDimensions$WorldDataAndGenSettings"), data, generation);
        } else {
            Object rules = construct(game("world.level.gamerules.GameRules"), call(config, "enabledFeatures"));
            Object normal = getStatic(game("world.Difficulty"), "NORMAL");
            Object named = construct(levelSettings, LEVEL, survival, false, normal, false, rules, config);
            data = construct(levelData, named, call(generation, "options"), special, stability);
            cookie = data;
        }
        call(data, "setInitialized", true);
        return construct(game("server.WorldLoader$DataLoadOutput"), cookie, call(dimensions, "dimensionsRegistryAccess"));
    }

    private static Object parse(Object codec, Object ops, Object nbt) {
        return call(call(codec, "parse", ops, nbt), "getOrThrow");
    }

    List<?> levels() {
        return List.copyOf((Collection<?>) call(get(server, "levels"), "values"));
    }

    static String nameOf(Object level) {
        return call(call(level, "dimension"), "identifier").toString();
    }

    /** Gives the files of a world free that is not needed any more. */
    void close() {
        for (Object level : levels()) {
            call(level, "close");
        }
        call(access, "close");
    }

    Object level(String dimension) {
        return levels().stream().filter(l -> nameOf(l).equals(dimension)).findAny().orElseThrow();
    }

    int[] origin(String dimension) {
        Object level = level(dimension);
        Object chunks = call(level, "getChunkSource");
        Object generator = call(chunks, "getGenerator");
        Object random = call(chunks, "randomState");
        if (Reflect.has(generator.getClass(), "getOrigin", 1)) {
            Object chunk = call(generator, "getOrigin", random);
            return new int[]{(Integer) get(chunk, "x"), (Integer) get(chunk, "z")};
        }
        Object block = call(call(random, "sampler"), "findSpawnPosition");
        return new int[]{(Integer) call(block, "getX") >> 4, (Integer) call(block, "getZ") >> 4};
    }
}
