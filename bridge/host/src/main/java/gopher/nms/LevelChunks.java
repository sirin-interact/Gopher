package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.get;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import com.google.common.base.Suppliers;
import com.google.common.cache.Cache;
import com.google.common.cache.CacheBuilder;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.world.HostChunk;
import gopher.live.world.HostWorld;
import gopher.live.world.Sections;
import gopher.value.Values;
import gopher.value.nbt.Compound;
import gopher.value.persistent.DataContainer;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodType;
import java.util.BitSet;
import java.util.Collection;
import java.util.HashMap;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.TimeUnit;
import java.util.function.Predicate;
import org.bukkit.Chunk;
import org.bukkit.HeightMap;
import org.bukkit.Location;
import org.bukkit.World;
import org.bukkit.block.Biome;
import org.bukkit.block.Block;
import org.bukkit.entity.Player;

/**
 * Official chunks of worlds in the core. Plugins read copies of its sections there, and what they change block by block happens in
 * the world. Changes in the arrays of a section stay in the copy.
 */
public final class LevelChunks {
    private static final int KEPT = 2048;
    private static final int KEPT_MINUTES = 1;
    private static final int SIDE = 16;
    private static final int NEVER = -1;
    private static final int BIOMES = 64;

    private static final Class<?> CHUNK = type("world.level.chunk.LevelChunk");
    private static final Class<?> SECTION = type("world.level.chunk.LevelChunkSection");
    private static final Class<?> STATE = type("world.level.block.state.BlockState");
    private static final Class<?> HEIGHTS = type("world.level.levelgen.Heightmap");
    private static final MethodHandle RAISE = Official.handle(HEIGHTS, "setHeight", int.class, int.class, int.class);
    private static final MethodHandle PUT_BIOME =
            Official.handle(type("world.level.chunk.PalettedContainer"), "set", int.class, int.class, int.class, Object.class);
    private static final MethodHandle PUT =
            Official.handle(SECTION, Grafts.REPLACED + "setBlockState", int.class, int.class, int.class, STATE, boolean.class);
    private static final MethodHandle SECTIONS = Official.getter(type("world.level.chunk.ChunkAccess"), "sections")
            .asType(MethodType.methodType(Object[].class, Object.class));
    private static final MethodHandle HOME = Official.getter(type("world.level.chunk.ChunkAccess"), "lentWorld");
    private static final MethodHandle PLACE = Official.getter(SECTION, "lentPlace");
    private static final Map<Object, BitSet> SOLID = new ConcurrentHashMap<>();

    private static final Cache<Spot, Object> CHUNKS =
            CacheBuilder.newBuilder().maximumSize(KEPT).expireAfterAccess(KEPT_MINUTES, TimeUnit.MINUTES).build();

    private record Spot(World world, int x, int z) {}

    /** Where a section belongs, and how often it had changed when it was copied. */
    private record Place(HostWorld world, int x, int y, int z, int revision) {}

    private LevelChunks() {}

    static void forget(World world) {
        CHUNKS.asMap().keySet().removeIf(spot -> spot.world.equals(world));
    }

    // ---- where plugins get them ----

    static Object at(World world, int x, int z) {
        Spot spot = new Spot(world, x, z);
        Object known = CHUNKS.getIfPresent(spot);
        if (known == null) {
            Object made = create(CHUNK, Internals.hollow().levels().of(world), create(type("world.level.ChunkPos"), x, z));
            set(made, "lentWorld", world);
            place(made, world, x, z);
            set(made, "isLightCorrect", true);
            known = world instanceof HostWorld open && open.isOpen() ? CHUNKS.asMap().putIfAbsent(spot, made) : null;
            known = known == null ? made : known;
        }
        return known;
    }

    static void place(Object chunk, World world, int x, int z) {
        set(chunk, "locX", x);
        set(chunk, "locZ", z);
        // Plugins read the field directly. Borrow the shared container only on first access,
        // so a plugin looking at sections does not have to fetch chunk data from the core.
        var data = Suppliers.memoize(() -> (DataContainer) world.getChunkAt(x, z).getPersistentDataContainer());
        set(chunk, "persistentDataContainer", DataContainer.of(Compound.EMPTY)
                .follow(() -> data.get().toNbt()).onChange(entries -> data.get().replaceAll(entries)));
    }

    private static World worldOf(Object chunks) {
        return LevelAccess.world(get(chunks, "level"));
    }

    /** On the server thread the chunk is there afterwards. Others only name it, and it is read without them waiting for a tick. */
    public static Object chunk(Object chunks, int x, int z, Object status, boolean load) {
        World world = worldOf(chunks);
        if (!world.isChunkLoaded(x, z)) {
            if (!load) {
                return null;
            }
            if (Live.onServerThread()) {
                world.loadChunk(x, z);
            }
        }
        return at(world, x, z);
    }

    public static Object loaded(Object chunks, int x, int z) {
        return chunk(chunks, x, z, null, false);
    }

    public static Object loadedIn(Object level, int x, int z) {
        World world = LevelAccess.world(level);
        return world.isChunkLoaded(x, z) ? at(world, x, z) : null;
    }

    public static CompletableFuture<?> later(Object chunks, int x, int z, Object status, boolean load) {
        World world = worldOf(chunks);
        CompletableFuture<?> ready = world.isChunkLoaded(x, z) ? CompletableFuture.completedFuture(true)
                : load ? world.getChunkAtAsync(x, z) : CompletableFuture.completedFuture(null);
        Class<?> result = type("server.level.ChunkResult");
        return ready.thenApply(there -> there == null ? Official.callStatic(result, "error", "Unloaded chunk")
                : Official.callStatic(result, "of", at(world, x, z)));
    }

    public static void wrap(Object chunk, Object levelChunk) {
        HostWorld world = (HostWorld) LevelAccess.world(get(levelChunk, "level"));
        ((HostChunk) chunk).at(world, baseX(levelChunk) >> 4, baseZ(levelChunk) >> 4);
    }

    public static Object of(Object chunk, Object status) {
        Chunk place = (Chunk) chunk;
        return at(place.getWorld(), place.getX(), place.getZ());
    }

    // ---- blocks ----

    private static HostWorld home(Object chunk) {
        try {
            return (HostWorld) (Object) HOME.invokeExact(chunk);
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }

    private static LandAccess land(Object chunk) {
        return (LandAccess) get(chunk, "lentLand");
    }

    public static Object blockState(Object chunk, Object position) {
        if (land(chunk) instanceof LandAccess land) {
            return land.blockState(chunk, position);
        }
        return home(chunk) == null ? call(chunk, Grafts.REPLACED + "getBlockState", position)
                : LevelAccess.blockState(get(chunk, "level"), position);
    }

    public static Object fluidState(Object chunk, Object position) {
        return call(blockState(chunk, position), "getFluidState");
    }

    public static Object fluidState(Object chunk, int x, int y, int z) {
        if (land(chunk) != null) {
            return fluidState(chunk, create(type("core.BlockPos"), x, y, z));
        }
        return home(chunk) == null ? call(chunk, Grafts.REPLACED + "getFluidState", x, y, z)
                : call(Bridges.toOfficialState(home(chunk).stateAt(baseX(chunk) + (x & 15), y, baseZ(chunk) + (z & 15))), "getFluidState");
    }

    /** Answers what was there, or null when nothing has changed. Neighbours hear nothing of it. */
    public static Object setBlockState(Object chunk, Object position, Object state, int flags) {
        if (land(chunk) instanceof LandAccess land) {
            return land.setBlockState(chunk, position, state);
        }
        if (home(chunk) == null) {
            return call(chunk, Grafts.REPLACED + "setBlockState", position, state, flags);
        }
        Object level = get(chunk, "level");
        Object old = LevelAccess.blockState(level, position);
        if (old == state) {
            return null;
        }
        LevelAccess.block(level, position).setBlockData(Bridges.fromOfficialState(state), false);
        return old;
    }

    public static Object blockEntity(Object chunk, Object position, Object how) {
        if (land(chunk) instanceof LandAccess land) {
            return land.blockEntity(chunk, position);
        }
        return home(chunk) == null ? call(chunk, Grafts.REPLACED + "getBlockEntity", position, how)
                : TileAccess.at(get(chunk, "level"), position);
    }

    public static Object blockEntity(Object chunk, Object position) {
        if (land(chunk) instanceof LandAccess land) {
            return land.blockEntity(chunk, position);
        }
        return home(chunk) == null ? call(chunk, Grafts.REPLACED + "getBlockEntity", position) : TileAccess.at(get(chunk, "level"), position);
    }

    public static Map<?, ?> blockEntities(Object chunk) {
        HostWorld world = home(chunk);
        if (world == null) {
            return (Map<?, ?>) call(chunk, Grafts.REPLACED + "getBlockEntities");
        }
        Map<Object, Object> found = new HashMap<>();
        for (var at : Live.core().worldTiles(world.id(), baseX(chunk) >> 4, baseZ(chunk) >> 4)) {
            Object position = create(type("core.BlockPos"), at.x(), at.y(), at.z());
            Object tile = TileAccess.at(get(chunk, "level"), position);
            if (tile != null) {
                found.put(position, tile);
            }
        }
        return found;
    }

    /** The highest block, counted like in the API. */
    public static int height(Object chunk, Object kind, int x, int z) {
        if (land(chunk) instanceof LandAccess land) {
            return land.height(chunk, kind, x, z);
        }
        HostWorld world = home(chunk);
        return world == null ? (int) call(chunk, Grafts.REPLACED + "getHeight", kind, x, z)
                : world.getHighestBlockYAt(baseX(chunk) + (x & 15), baseZ(chunk) + (z & 15), HeightMap.valueOf(((Enum<?>) kind).name()));
    }

    /** A new one that is right at the moment, because in the core others are changing the world. */
    public static Object heightmap(Object chunk, Object kind) {
        HostWorld world = home(chunk);
        if (world == null) {
            return call(chunk, Grafts.REPLACED + "getOrCreateHeightmapUnprimed", kind);
        }
        Object map = create(HEIGHTS, chunk, kind);
        BitSet solid = SOLID.computeIfAbsent(kind, LevelChunks::solid);
        int[] heights = new int[SIDE * SIDE];
        int left = heights.length;
        int least = world.getMinHeight();
        for (int y = (world.getMaxHeight() >> 4) - 1; y >= least >> 4 && left > 0; y--) {
            char[] states = Sections.states(world.id(), baseX(chunk) >> 4, y, baseZ(chunk) >> 4);
            if (states.length == 1 && !solid.get(states[0])) {
                continue;
            }
            for (int i = Sections.VOLUME - 1; i >= 0 && left > 0; i--) {
                int column = i & heights.length - 1;
                if (heights[column] == 0 && solid.get(states[states.length == 1 ? 0 : i])) {
                    heights[column] = y * SIDE + (i >> 8) + 1 - least;
                    left--;
                }
            }
        }
        try {
            for (int i = 0; i < heights.length; i++) {
                RAISE.invoke(map, i & 15, i >> 4, heights[i] + least);
            }
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
        return map;
    }

    /** All kinds that a complete chunk has. */
    public static Collection<?> heightmaps(Object chunk) {
        Collection<?> known = (Collection<?>) call(chunk, Grafts.REPLACED + "getHeightmaps");
        return home(chunk) == null ? known : known.stream()
                .map(entry -> ((Map.Entry<?, ?>) entry).getKey()).map(kind -> Map.entry(kind, heightmap(chunk, kind))).toList();
    }

    public static Set<?> blockEntityPlaces(Object chunk) {
        return home(chunk) == null ? (Set<?>) call(chunk, Grafts.REPLACED + "getBlockEntitiesPos") : blockEntities(chunk).keySet();
    }

    /** What the file of a chunk would say. The files themselves belong to the core, and may be behind. */
    public static CompletableFuture<Optional<Object>> read(Object chunks, Object place) {
        Object level = get(chunks, "level");
        World world = LevelAccess.world(level);
        int x = (int) get(place, "x");
        int z = (int) get(place, "z");
        if (Live.onServerThread()) {
            return CompletableFuture.completedFuture(world.isChunkGenerated(x, z) && world.loadChunk(x, z, false)
                    ? Optional.of(data(level, at(world, x, z))) : Optional.empty());
        }
        return world.getChunkAtAsync(x, z, false)
                .thenApply(chunk -> chunk == null ? Optional.empty() : Optional.of(data(level, at(world, x, z))));
    }

    private static Object data(Object level, Object chunk) {
        return call(Official.callStatic(type("world.level.chunk.storage.SerializableChunkData"), "copyOf", level, chunk), "write");
    }

    /** The states that count for a kind of height. */
    @SuppressWarnings("unchecked")
    private static BitSet solid(Object kind) {
        Predicate<Object> counts = (Predicate<Object>) call(kind, "isOpaque");
        int states = Values.current().blocks().states().count();
        BitSet solid = new BitSet(states);
        for (int i = 0; i < states; i++) {
            solid.set(i, counts.test(Bridges.toOfficialState(i)));
        }
        return solid;
    }

    private static int baseX(Object chunk) {
        return (int) call(call(chunk, "getPos"), "getMinBlockX");
    }

    private static int baseZ(Object chunk) {
        return (int) call(call(chunk, "getPos"), "getMinBlockZ");
    }

    /** Clients see a block as it is in the world. */
    public static void show(Object chunks, Object position) {
        Block block = LevelAccess.block(get(chunks, "level"), position);
        Location at = block.getLocation();
        for (Player player : block.getWorld().getPlayersSeeingChunk(block.getX() >> 4, block.getZ() >> 4)) {
            player.sendBlockChange(at, block.getBlockData());
        }
    }

    // ---- sections ----

    public static Object sections(Object chunk) {
        Object[] sections = stored(chunk);
        HostWorld world = home(chunk);
        if (world != null) {
            for (int i = 0; i < sections.length; i++) {
                refresh(chunk, world, sections, i);
            }
        }
        return sections;
    }

    public static Object section(Object chunk, int index) {
        Object[] sections = stored(chunk);
        HostWorld world = home(chunk);
        if (world != null) {
            refresh(chunk, world, sections, index);
        }
        return sections[index];
    }

    private static Object[] stored(Object chunk) {
        try {
            return (Object[]) SECTIONS.invokeExact(chunk);
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }

    /** Somebody may still read the last copy, so there is a new one after every change. */
    private static void refresh(Object chunk, HostWorld world, Object[] sections, int index) {
        try {
            Place known = (Place) (Object) PLACE.invokeExact(sections[index]);
            Place place = known;
            if (place == null) {
                Object position = call(chunk, "getPos");
                place = new Place(world, (int) call(position, "getMinBlockX") >> 4, (world.getMinHeight() >> 4) + index,
                        (int) call(position, "getMinBlockZ") >> 4, NEVER);
            }
            int revision = Live.region().sectionRevision(world.id(), place.x, place.y, place.z);
            if (known == null || revision != known.revision) {
                sections[index] = copy(new Place(world, place.x, place.y, place.z, revision));
            }
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }

    private static Object copy(Place place) throws Throwable {
        Object section = create(SECTION, Internals.hollow().levels().containers());
        char[] states = Sections.states(place.world.id(), place.x, place.y, place.z);
        for (int i = 0; i < Sections.VOLUME; i++) {
            char state = states[states.length == 1 ? 0 : i];
            if (state != 0) { // which is air, like everything in a new section
                Object old = (Object) PUT.invokeExact(section, i & 15, i >> 8, i >> 4 & 15, Bridges.toOfficialState(state), false);
            }
        }
        char[] biomes = Sections.biomes(place.world.id(), place.x, place.y, place.z);
        Object container = call(section, "getBiomes");
        for (int i = 0; i < BIOMES; i++) {
            Object biome = Constants.holderOf(Registries.BIOMES.get(biomes[Sections.biomeIndex(biomes, (i & 3) << 2, i >> 4 << 2, (i >> 2 & 3) << 2)]));
            Object old = (Object) PUT_BIOME.invoke(container, i & 3, i >> 4, i >> 2 & 3, biome);
        }
        set(section, "lentPlace", place);
        return section;
    }

    /** What plugins put into a section of a chunk happens in the world as well. */
    public static Object put(Object section, int x, int y, int z, Object state, boolean locks) {
        try {
            Place place = (Place) (Object) PLACE.invokeExact(section);
            if (place != null) {
                place.world.getBlockAt(place.x * SIDE + (x & 15), place.y * SIDE + (y & 15), place.z * SIDE + (z & 15))
                        .setBlockData(Bridges.fromOfficialState(state), false);
            }
            return (Object) PUT.invokeExact(section, x, y, z, state, locks);
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }

    /** The numbers count blocks of four by four by four. Those beside the chunk mean the same places as in it. */
    public static void setBiome(Object chunk, int x, int y, int z, Object biome) {
        if (land(chunk) instanceof LandAccess land) {
            land.setBiome(chunk, x, y, z, biome);
            return;
        }
        if (get(chunk, "lentWorld") instanceof World world) {
            Biome known = Constants.biome(biome);
            if (known != null) {
                world.setBiome(((int) get(chunk, "locX") << 4) + ((x & 3) << 2), y << 2, ((int) get(chunk, "locZ") << 4) + ((z & 3) << 2),
                        known);
            }
            return;
        }
        Object section = call(chunk, "getSection", call(chunk, "getSectionIndex", y << 2));
        call(get(section, "biomes"), "set", x & 3, y & 3, z & 3, biome);
    }
}
