package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.callStatic;
import static gopher.helper.Reflect.construct;
import static gopher.helper.Reflect.game;
import static gopher.helper.Reflect.getStatic;
import static gopher.helper.Reflect.type;

import java.io.ByteArrayOutputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.reflect.Constructor;
import java.lang.reflect.InvocationHandler;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Proxy;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.function.Predicate;

/** Has the game put something into copies of saved chunks, and tells in what they are different then. The world itself stays as it is. */
final class Painter {
    static final byte FEATURE = 0;
    static final byte STRUCTURE = 1;

    /**
     * What a jigsaw starts with is given by its target, and how far it goes by its depth. Other things have neither.
     *
     * @param written the definition of a feature that has no name, or nothing
     */
    record Order(byte kind, String name, int x, int y, int z, long seed, String target, int depth, boolean keeps, byte[] written) {
    }

    private static final byte FAILED = 0;
    private static final byte PAINTED = 1;
    private static final byte UNLOADED = 2;
    private static final byte MISREAD = 3;
    private static final int SIDE = 16;
    private static final int REACH = 80; // blocks that a jigsaw may be away from its start
    private static final int EVERYBODY = 3; // flags of a change

    /** The chunk is not on the disk, or not finished. */
    private static final class Unsaved extends RuntimeException {
    }

    /** What the game has against a definition. */
    private static final class Misread extends RuntimeException {
        Misread(String why) {
            super(why);
        }
    }

    private record Copy(Object chunk, Object[] before) {
    }

    private final Object level;
    private final Object registries;
    private final Regions saved;
    private final Object sections;
    private final Object region;
    private final Object random;
    private final Order order;
    private final Map<Long, Copy> copies = new LinkedHashMap<>();
    private final Map<Object, Object> tiles = new HashMap<>();
    private final MethodHandle stateAt;
    private final int low;
    private final int high;
    private final Class<?> withTiles = game("world.level.block.EntityBlock");

    Painter(Object level, Object registries, Regions saved, Order order) {
        this.level = level;
        this.registries = registries;
        this.saved = saved;
        this.order = order;
        sections = callStatic(game("world.level.chunk.PalettedContainerFactory"), "create", registries);
        random = callStatic(game("util.RandomSource"), "create", order.seed);
        low = (Integer) call(level, "getMinY");
        high = low + (Integer) call(level, "getHeight");
        Class<?> type = game("world.level.WorldGenLevel");
        region = Proxy.newProxyInstance(type.getClassLoader(), new Class<?>[]{type}, this::answer);
        Class<?> section = game("world.level.chunk.LevelChunkSection");
        try {
            stateAt = MethodHandles.lookup().unreflect(section.getMethod("getBlockState", int.class, int.class, int.class))
                .asType(MethodType.methodType(Object.class, Object.class, int.class, int.class, int.class));
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    byte[] paint() throws IOException {
        boolean done;
        try {
            copy(order.x >> 4, order.z >> 4);
            done = switch (order.kind) {
                case FEATURE -> feature();
                case STRUCTURE -> structure();
                default -> jigsaw();
            };
        } catch (Unsaved e) {
            return new byte[]{UNLOADED};
        } catch (Misread e) {
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            out.write(MISREAD);
            out.writeBytes(e.getMessage().getBytes(StandardCharsets.UTF_8));
            return out.toByteArray();
        }
        return done ? changes() : new byte[]{FAILED};
    }

    // ---- what to put down ----

    private Object position(int x, int y, int z) {
        return construct(game("core.BlockPos"), x, y, z);
    }

    private Object registry(String... names) {
        Class<?> all = game("core.registries.Registries");
        for (String name : names) {
            if (Reflect.hasField(all, name)) {
                return call(registries, "lookupOrThrow", getStatic(all, name));
            }
        }
        throw new Reflect.Missing(String.join(" or ", names));
    }

    private static Object name(String text) {
        return callStatic(game("resources.Identifier"), "parse", text);
    }

    private Object generator() {
        return call(call(level, "getChunkSource"), "getGenerator");
    }

    private boolean feature() {
        Object feature = order.written.length > 0 ? written() : call(registry("CONFIGURED_FEATURE", "FEATURE"), "getValue", name(order.name));
        return feature != null && (Boolean) call(feature, "place", region, generator(), random, position(order.x, order.y, order.z));
    }

    /** Reads the definition with the codec that also writes features with a name as compounds. */
    private Object written() {
        Object nbt = getStatic(game("nbt.NbtOps"), "INSTANCE");
        Object ops = callStatic(game("resources.RegistryOps"), "create", nbt, registries);
        Object definition = Nbt.read(order.written);
        Object known = call(registry("FEATURE"), "getValue", name("oak"));
        for (Object codec : Reflect.constants(known.getClass(), type("com.mojang.serialization.Codec"))) {
            Object example;
            try {
                example = ((Optional<?>) call(call(codec, "encodeStart", ops, known), "result")).orElse(null);
            } catch (ClassCastException e) { // it is for something else
                continue;
            }
            if (definition.getClass().isInstance(example)) {
                Object read = call(codec, "parse", ops, definition);
                return ((Optional<?>) call(read, "result")).orElseThrow(() -> new Misread((String) call(((Optional<?>) call(read, "error")).orElseThrow(), "message")));
            }
        }
        throw new Reflect.Missing("a codec for features");
    }

    /** Puts what the game needs to plan something where its parameters want it, because versions have different ones. */
    private Object[] planned(Class<?>[] wanted, Object holder) {
        Object chunks = call(level, "getChunkSource");
        Object state = call(chunks, "randomState");
        Object sampler = Reflect.has(state.getClass(), "sampler", 0)
            ? call(state, "sampler")
            : call(state, "createClimateSampler", getStatic(game("world.level.levelgen.densityfunction.SamplerContext"), "EMPTY_UNCACHED"));
        Object templates = Reflect.has(level.getClass(), "getStructureTemplateManager", 0)
            ? call(level, "getStructureTemplateManager") : call(level, "getStructureManager");
        Object chunk = construct(game("world.level.ChunkPos"), order.x >> 4, order.z >> 4);
        Predicate<Object> anywhere = biome -> true;
        Object[] known = {holder, registries, call(level, "dimension"), generator(), call(generator(), "getBiomeSource"), sampler, state, templates,
            (Long) call(level, "getSeed"), chunk, 0, level, anywhere};
        Object[] found = new Object[wanted.length];
        for (int i = 0; i < wanted.length; i++) {
            Class<?> type = MethodType.methodType(wanted[i]).wrap().returnType();
            for (Object each : known) {
                if (found[i] == null && type.isInstance(each)) {
                    found[i] = each;
                }
            }
            if (found[i] == null) {
                return null;
            }
        }
        return found;
    }

    private boolean structure() {
        Object holder = ((Optional<?>) call(registry("STRUCTURE"), "get", name(order.name))).orElse(null);
        if (holder == null) {
            return false;
        }
        Object structure = call(holder, "value");
        Object start = null;
        for (Method method : game("world.level.levelgen.structure.Structure").getMethods()) {
            if (method.getName().equals("generate")) {
                start = call(structure, "generate", planned(method.getParameterTypes(), holder));
            }
        }
        if (start == null || Reflect.has(start.getClass(), "isValid", 0) && !(Boolean) call(start, "isValid")) { // which newer versions leave out
            return false;
        }
        Object box = call(start, "getBoundingBox");
        int fromX = (Integer) call(box, "minX") >> 4;
        int toX = (Integer) call(box, "maxX") >> 4;
        int fromZ = (Integer) call(box, "minZ") >> 4;
        int toZ = (Integer) call(box, "maxZ") >> 4;
        for (int x = fromX; x <= toX; x++) {
            for (int z = fromZ; z <= toZ; z++) {
                copy(x, z);
            }
        }
        // Random numbers are drawn on the way, so the order counts. Commands of the game go along x first.
        for (int z = fromZ; z <= toZ; z++) {
            for (int x = fromX; x <= toX; x++) {
                Object part = construct(game("world.level.levelgen.structure.BoundingBox"), x << 4, low, z << 4, (x << 4) + SIDE - 1, high, (z << 4) + SIDE - 1);
                call(start, "placeInChunk", region, call(level, "structureManager"), generator(), random, part, construct(game("world.level.ChunkPos"), x, z));
            }
        }
        return true;
    }

    private boolean jigsaw() {
        Object pool = ((Optional<?>) call(registry("TEMPLATE_POOL"), "get", name(order.name))).orElse(null);
        if (pool == null) {
            return false;
        }
        Object context = null;
        for (Constructor<?> made : game("world.level.levelgen.structure.Structure$GenerationContext").getConstructors()) {
            Object[] parts = planned(made.getParameterTypes(), pool);
            if (context == null && parts != null) {
                context = construct(made.getDeclaringClass(), parts);
            }
        }
        String structures = "world.level.levelgen.structure.";
        Object start = position(order.x, order.y, order.z);
        Optional<?> plan = (Optional<?>) callStatic(game(structures + "pools.JigsawPlacement"), "addPieces", context, pool, Optional.of(name(order.target)),
            order.depth, start, false, Optional.empty(), construct(game(structures + "structures.JigsawStructure$MaxDistance"), REACH),
            getStatic(game(structures + "pools.alias.PoolAliasLookup"), "EMPTY"), getStatic(game(structures + "pools.DimensionPadding"), "ZERO"),
            getStatic(game(structures + "templatesystem.LiquidSettings"), "APPLY_WATERLOGGING"));
        if (plan.isEmpty()) {
            return false;
        }
        Object pieces = call(call(plan.get(), "getPiecesBuilder"), "build");
        for (Object piece : (List<?>) call(pieces, "pieces")) {
            call(piece, "place", region, call(level, "structureManager"), generator(), random, callStatic(game(structures + "BoundingBox"), "infinite"),
                start, order.keeps);
        }
        return true;
    }

    // ---- the chunks ----

    private Copy copy(int x, int z) {
        Copy known = copies.get((long) x << 32 | z & 0xffffffffL);
        if (known != null) {
            return known;
        }
        Object tag;
        try {
            tag = saved.read(x, z);
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
        if (tag == null || !Fixers.wasFinished(tag)) {
            throw new Unsaved();
        }
        int count = (Integer) call(level, "getSectionsCount");
        int lowest = (Integer) call(level, "getMinSectionY");
        Class<?> type = game("world.level.chunk.LevelChunkSection");
        Object[] now = (Object[]) java.lang.reflect.Array.newInstance(type, count);
        Object[] before = new Object[count];
        Object data = callStatic(game("world.level.chunk.storage.SerializableChunkData"), "parse", level, sections, tag);
        for (Object section : (List<?>) call(data, "sectionData")) {
            int at = (Integer) call(section, "y") - lowest;
            Object content = call(section, "chunkSection");
            if (at >= 0 && at < count && content != null) {
                now[at] = content;
            }
        }
        for (int i = 0; i < count; i++) {
            if (now[i] == null) {
                now[i] = construct(type, sections);
            }
            before[i] = call(now[i], "copy");
        }
        Class<?> ticks = game("world.ticks.ProtoChunkTicks");
        Object chunk = construct(game("world.level.chunk.ProtoChunk"), construct(game("world.level.ChunkPos"), x, z), getStatic(game("world.level.chunk.UpgradeData"), "EMPTY"),
            now, construct(ticks), construct(ticks), level, sections, null);
        call(chunk, "setPersistedStatus", getStatic(game("world.level.chunk.status.ChunkStatus"), "FEATURES"));
        Copy made = new Copy(chunk, before);
        copies.put((long) x << 32 | z & 0xffffffffL, made);
        return made;
    }

    private Object chunkAt(Object position) {
        return copy((Integer) call(position, "getX") >> 4, (Integer) call(position, "getZ") >> 4).chunk;
    }

    private Object stateAt(Object position) {
        return call(chunkAt(position), "getBlockState", position);
    }

    private boolean put(Object position, Object state, int flags) {
        int y = (Integer) call(position, "getY");
        if (y < low || y >= high) {
            return false;
        }
        Object at = call(position, "immutable");
        call(chunkAt(at), "setBlockState", at, state, flags);
        tiles.remove(at);
        Object block = call(state, "getBlock");
        if (withTiles.isInstance(block)) {
            Object tile = call(block, "newBlockEntity", at, state);
            if (tile != null) {
                tiles.put(at, tile);
            }
        }
        return true;
    }

    private Object rest(Object position) {
        return call(call(stateAt(position), "getFluidState"), "createLegacyBlock");
    }

    /** What the game asks the region that it paints in. Everything about the world in general the level answers. */
    @SuppressWarnings("unchecked")
    private Object answer(Object proxy, Method method, Object[] arguments) throws Throwable {
        int count = arguments == null ? 0 : arguments.length;
        switch (method.getName()) {
            case "getBlockState" -> {
                return stateAt(arguments[0]);
            }
            case "getFluidState" -> {
                return call(stateAt(arguments[0]), "getFluidState");
            }
            case "isStateAtPosition" -> {
                return ((Predicate<Object>) arguments[1]).test(stateAt(arguments[0]));
            }
            case "isFluidAtPosition" -> {
                return ((Predicate<Object>) arguments[1]).test(call(stateAt(arguments[0]), "getFluidState"));
            }
            case "setBlock" -> {
                return put(arguments[0], arguments[1], (Integer) arguments[2]);
            }
            case "removeBlock", "destroyBlock" -> {
                return put(arguments[0], rest(arguments[0]), EVERYBODY);
            }
            case "getBlockEntity" -> {
                Object tile = tiles.get(call(arguments[0], "immutable"));
                return count == 1 ? tile : Optional.ofNullable(tile != null && call(tile, "getType") == arguments[1] ? tile : null);
            }
            case "getChunk" -> {
                if (count == 4) {
                    return copy((Integer) arguments[0], (Integer) arguments[1]).chunk;
                }
            }
            case "hasChunk" -> {
                return true;
            }
            case "getHeight" -> {
                if (count == 3) {
                    int x = (Integer) arguments[1];
                    int z = (Integer) arguments[2];
                    return (Integer) call(copy(x >> 4, z >> 4).chunk, "getHeight", arguments[0], x & 15, z & 15) + 1;
                }
            }
            case "getHeightmapPos" -> {
                int x = (Integer) call(arguments[1], "getX");
                int z = (Integer) call(arguments[1], "getZ");
                return position(x, (Integer) call(copy(x >> 4, z >> 4).chunk, "getHeight", arguments[0], x & 15, z & 15) + 1, z);
            }
            case "addFreshEntity" -> {
                call(chunkAt(call(arguments[0], "blockPosition")), "addEntity", arguments[0]);
                return true;
            }
            case "getEntities", "players" -> {
                return List.of();
            }
            case "getBlockTicks", "getFluidTicks" -> {
                return callStatic(game("world.ticks.BlackholeTickAccess"), "emptyLevelList");
            }
            case "getRandom" -> {
                return random;
            }
            case "playSound", "addParticle", "levelEvent", "gameEvent" -> {
                return null;
            }
            default -> { }
        }
        if (method.isDefault()) {
            return InvocationHandler.invokeDefault(proxy, method, arguments);
        }
        try {
            return method.getDeclaringClass() == Object.class && method.getName().equals("equals") ? proxy == arguments[0] : method.invoke(level, arguments);
        } catch (InvocationTargetException e) {
            throw e.getCause();
        }
    }

    // ---- the answer ----

    private byte[] changes() throws IOException {
        ByteArrayOutputStream list = new ByteArrayOutputStream(1 << 16);
        DataOutputStream out = new DataOutputStream(list);
        Class<?> block = game("world.level.block.Block");
        int lowest = (Integer) call(level, "getMinY");
        int count = 0;
        Object entities = construct(game("nbt.ListTag"));
        for (Copy copy : copies.values()) {
            Object at = call(copy.chunk, "getPos");
            int baseX = (Integer) call(at, "getMinBlockX");
            int baseZ = (Integer) call(at, "getMinBlockZ");
            Object[] now = (Object[]) call(copy.chunk, "getSections");
            for (int i = 0; i < now.length; i++) {
                for (int place = 0; place < SIDE * SIDE * SIDE; place++) {
                    int x = place & 15;
                    int z = place >> 4 & 15;
                    int y = place >> 8;
                    Object state = state(now[i], x, y, z);
                    if (state != state(copy.before[i], x, y, z)) {
                        out.writeInt(baseX + x);
                        out.writeInt(lowest + (i << 4) + y);
                        out.writeInt(baseZ + z);
                        out.writeInt((Integer) callStatic(block, "getId", state));
                        count++;
                    }
                }
            }
            for (Object entity : (List<?>) call(copy.chunk, "getEntities")) {
                call(entities, "add", entity);
            }
        }
        Object rest = construct(game("nbt.CompoundTag"));
        Object described = construct(game("nbt.ListTag"));
        for (Map.Entry<Object, Object> tile : tiles.entrySet()) {
            if (game("world.level.block.EntityBlock").isInstance(call(stateAt(tile.getKey()), "getBlock"))) {
                call(described, "add", call(tile.getValue(), "saveWithFullMetadata", registries));
            }
        }
        call(rest, "put", "tiles", described);
        call(rest, "put", "entities", entities);
        ByteArrayOutputStream all = new ByteArrayOutputStream(list.size() + (1 << 12));
        DataOutputStream answer = new DataOutputStream(all);
        answer.writeByte(PAINTED);
        answer.writeInt(count);
        list.writeTo(answer);
        answer.write(Nbt.write(rest));
        return all.toByteArray();
    }

    private Object state(Object section, int x, int y, int z) {
        try {
            return stateAt.invokeExact(section, x, y, z);
        } catch (Throwable e) {
            throw new IllegalStateException(e);
        }
    }
}
