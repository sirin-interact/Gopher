package gopher.live.world;

import gopher.boot.FeatureFlags;
import gopher.boot.HostContext;
import gopher.boot.LegacyGameRule;
import gopher.gen.Box;
import gopher.gen.Crowd;
import gopher.gen.Err;
import gopher.gen.Hit;
import gopher.gen.Loc;
import gopher.gen.OpException;
import gopher.gen.Vec;
import gopher.gen.WorldCounts;
import gopher.gen.WorldInfo;
import gopher.link.SharedSection;
import gopher.live.Live;
import gopher.live.Metadata;
import gopher.live.Registries;
import gopher.live.entity.Entities;
import gopher.live.entity.Spawner;
import gopher.live.terrain.Terrain;
import gopher.live.terrain.UsualBiomes;
import gopher.live.world.state.BlockStates;
import gopher.value.Values;
import gopher.value.block.BlockForms;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import gopher.value.persistent.DataContainer;
import io.papermc.paper.math.Position;
import io.papermc.paper.world.MoonPhase;
import java.io.File;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Random;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.concurrent.ThreadLocalRandom;
import java.util.function.Consumer;
import java.util.function.Predicate;
import java.util.function.Supplier;
import java.util.logging.Level;
import java.util.stream.Collectors;
import net.kyori.adventure.audience.Audience;
import net.kyori.adventure.identity.Identity;
import net.kyori.adventure.pointer.Pointers;
import org.bukkit.BlockChangeDelegate;
import org.bukkit.Bukkit;
import org.bukkit.Chunk;
import org.bukkit.ChunkSnapshot;
import org.bukkit.Difficulty;
import org.bukkit.Effect;
import org.bukkit.FeatureFlag;
import org.bukkit.FluidCollisionMode;
import org.bukkit.GameEvent;
import org.bukkit.GameRule;
import org.bukkit.HeightMap;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Particle;
import org.bukkit.Sound;
import org.bukkit.SoundCategory;
import org.bukkit.Tag;
import org.bukkit.TreeType;
import org.bukkit.World;
import org.bukkit.WorldBorder;
import org.bukkit.WorldType;
import org.bukkit.block.Biome;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.block.data.BlockData;
import org.bukkit.entity.AbstractArrow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.FallingBlock;
import org.bukkit.entity.Item;
import org.bukkit.entity.LightningStrike;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason;
import org.bukkit.generator.BiomeProvider;
import org.bukkit.generator.BlockPopulator;
import org.bukkit.generator.ChunkGenerator;
import org.bukkit.inventory.ItemStack;
import org.bukkit.material.MaterialData;
import org.bukkit.metadata.MetadataValue;
import org.bukkit.persistence.PersistentDataContainer;
import org.bukkit.plugin.Plugin;
import org.bukkit.util.BoundingBox;
import org.bukkit.util.RayTraceResult;
import org.bukkit.util.Vector;

/** A loaded world. Only what never changes is kept here. */
public abstract class HostWorld implements World {
    private static final int DAY = 24000;
    /** The darkness from which on it is no longer day. */
    private static final int DUSK = 4;
    private static final double SCATTER = 0.0075;
    private static final int ON_SERVER_CLOCK = -1;
    private static final int OPEN_SKY = 0xF0;
    private static final Environment[] ENVIRONMENTS =
            {Environment.NORMAL, Environment.NETHER, Environment.THE_END, Environment.CUSTOM};

    private static final Map<GameRule<?>, Boolean> RULES = new ConcurrentHashMap<>();

    private final Map<Plugin, Set<Long>> tickets = new ConcurrentHashMap<>();
    private final Metadata blockMetadata = new Metadata();
    /** Where the spawn was when somebody asked last. */
    private Location spawn;
    private ChunkData chunkData;
    private Supplier<HostBlock> blocks;
    private Supplier<HostChunk> chunks;
    private static final WorldCounts EMPTY_COUNTS = new WorldCounts(0, 0);
    private WorldCounts counted;
    private long countedAt;
    private WorldInfo info;
    private NamespacedKey key;
    private HostBorder border;
    private DataContainer data;
    private int outside;
    private final List<BlockPopulator> populators = new CopyOnWriteArrayList<>();
    /** Null when no plugin makes the chunks. */
    private volatile Terrain terrain;
    private UsualBiomes usualBiomes;
    private volatile Compound dimension;
    /** The tick in the upper half, and how dark it is then. Threads of plugins may ask, too. */
    private volatile long darkness = -1L << 32;
    /** What stands for it on the side of the server internals. It lasts as long as this object. */
    private volatile Object official;

    void describe(WorldInfo info) {
        this.info = info;
        key = NamespacedKey.fromString(info.key());
        border = HostBorder.of(this);
        chunkData = new ChunkData(this);
        outside = Values.current().blocks().of(Material.VOID_AIR).defaultState();
        var synthesizer = HostContext.current().synthesizer();
        blocks = synthesizer.factory(synthesizer.load(HostBlock.CLASS));
        chunks = synthesizer.factory(synthesizer.load(HostChunk.CLASS));
    }

    /** The number of this world in the core. */
    public int id() {
        return info.w();
    }

    public boolean isOpen() {
        return Live.worlds().byId(id()) == this;
    }

    public Object official() {
        return official;
    }

    public void official(Object official) {
        this.official = official;
    }

    @Override
    public String getName() {
        return info.name();
    }

    @Override
    public UUID getUID() {
        return info.uuid();
    }

    @Override
    public NamespacedKey getKey() {
        return key;
    }

    @Override
    public Environment getEnvironment() {
        return ENVIRONMENTS[info.env()];
    }

    @Override
    public Set<FeatureFlag> getFeatureFlags() {
        return FeatureFlags.ofWorld(dimension().list("features"));
    }

    @Override
    public long getSeed() {
        return info.seed();
    }

    @Override
    public int getMinHeight() {
        return info.minY();
    }

    @Override
    public int getMaxHeight() {
        return info.maxY();
    }

    @Override
    public int getLogicalHeight() {
        return dimension().integer("logical", getEnvironment() == Environment.NETHER ? 128 : getMaxHeight() - getMinHeight());
    }

    @Override
    public int getSeaLevel() {
        return info.sea();
    }

    /** Plugins often keep a world that is closed. Like on a real server it answers, but nothing that they do to it matters. */
    final <T> T ask(Supplier<T> question, T gone) {
        HostWorld now = Live.worlds().byId(id());
        if (now != null && now != this) {
            return gone; // its number belongs to another one
        }
        try {
            return question.get();
        } catch (OpException e) {
            Live.requireGone(e);
            return gone;
        }
    }

    private void tell(Runnable order) {
        ask(() -> {
            order.run();
            return null;
        }, null);
    }

    public final Object field(String name) {
        return ask(() -> NbtReader.network(Live.core().worldGet(id(), name)), Compound.EMPTY);
    }

    final long number(String name) {
        return field(name) instanceof Number number ? number.longValue() : 0;
    }

    public final void field(String name, Object value) {
        tell(() -> Live.core().worldSet(id(), name, NbtWriter.network(value)));
    }

    /** What the type of the dimension and the settings of the world say. It is empty for a world that was closed before somebody asked. */
    private Compound dimension() {
        Compound known = dimension;
        if (known == null) {
            known = field("dimension") instanceof Compound told ? told : Compound.EMPTY;
            if (!known.isEmpty()) {
                dimension = known;
            }
        }
        return known;
    }

    /** Unlike that of mobs, which come back with a world that is opened again, it goes with this object. */
    final Metadata blockMetadata() {
        return blockMetadata;
    }

    ChunkData chunkData() {
        return chunkData;
    }

    // ---- blocks ----

    public int stateAt(int x, int y, int z) {
        return y < info.minY() || y >= info.maxY() ? outside : SectionCache.current().get(info.w(), x, y, z);
    }

    public void setState(int x, int y, int z, int state, boolean physics) {
        if (y >= info.minY() && y < info.maxY()) {
            try {
                SectionCache blocks = SectionCache.current();
                blocks.set(info.w(), x, y, z, state, physics && !blocks.isUnnoticed(info, x, y, z, state));
            } catch (OpException e) {
                Live.requireGone(e);
            }
        }
    }

    /** Like {@link #setState} without physics, but what a container holds goes with it. */
    public void setSealed(int x, int y, int z, int state) {
        if (y >= info.minY() && y < info.maxY()) {
            if (Live.onServerThread() && BlockStates.hasEntity(stateAt(x, y, z))) {
                SectionCache.current().setSealed(info.w(), x, y, z, state);
            } else {
                setState(x, y, z, state, false);
            }
        }
    }

    @Override
    public HostBlock getBlockAt(int x, int y, int z) {
        return blocks.get().at(this, x, y, z);
    }

    @Override
    public Material getType(int x, int y, int z) {
        return Values.current().blocks().ofState(stateAt(x, y, z)).material();
    }

    @Override
    public BlockData getBlockData(int x, int y, int z) {
        return BlockForms.of(stateAt(x, y, z));
    }

    @Override
    public BlockState getBlockState(int x, int y, int z) {
        return getBlockAt(x, y, z).getState();
    }

    @Override
    public void setBlockData(int x, int y, int z, BlockData block) {
        setState(x, y, z, BlockForms.stateOf(block), true);
    }

    @Override
    public Biome getBiome(int x, int y, int z) {
        int inside = Math.clamp(y, info.minY(), info.maxY() - 1);
        int known = SectionCache.current().biome(info.w(), x, inside, z);
        if (known != SharedSection.UNKNOWN) {
            return Registries.BIOMES.get(known);
        }
        return ask(() -> Registries.BIOMES.get(Live.core().blockView(id(), x, inside, z).biome()), Terrain.usualBiome(getEnvironment()));
    }

    /** That of the sky is in the upper half. In a closed world nothing is left that could throw a shadow. */
    int lightAt(int x, int y, int z) {
        int known = SectionCache.current().light(info.w(), x, y, z);
        if (known != SharedSection.UNKNOWN) {
            return known;
        }
        return ask(() -> Live.core().blockView(id(), x, y, z).light(), hasSkyLight() ? OPEN_SKY : 0);
    }

    /** What night and weather take away from the light of the sky in this tick. Plugins ask for the light of many blocks at once. */
    int darkness() {
        int tick = Live.tick();
        long known = darkness;
        if ((int) (known >> 32) != tick) {
            known = (long) tick << 32 | number("darkness");
            darkness = known;
        }
        return (int) known;
    }

    @Override
    public Biome getComputedBiome(int x, int y, int z) {
        return getBiome(x, y, z);
    }

    @Override
    public void setBiome(int x, int y, int z, Biome biome) {
        getBlockAt(x, y, z).setBiome(biome);
    }

    @Override
    public void setBiome(int x, int z, Biome biome) {
        for (int y = info.minY(); y < info.maxY(); y++) {
            setBiome(x, y, z, biome);
        }
    }

    @Override
    public int getHighestBlockYAt(int x, int z) {
        return getHighestBlockYAt(x, z, HeightMap.MOTION_BLOCKING);
    }

    @Override
    public int getHighestBlockYAt(Location location) {
        return getHighestBlockYAt(location, HeightMap.MOTION_BLOCKING);
    }

    @Override
    public int getHighestBlockYAt(Location location, HeightMap map) {
        return getHighestBlockYAt(location.getBlockX(), location.getBlockZ(), map);
    }

    @Override
    public int getHighestBlockYAt(int x, int z, HeightMap map) {
        return ask(() -> Live.core().worldHighest(id(), x, z, map.ordinal()), info.minY() - 1);
    }

    /** All editor heights of one chunk, relative to the bottom of this world. */
    public final int[] heights(int chunkX, int chunkZ, HeightMap map) {
        int[] answer = ask(() -> Live.core().worldHeightMap(id(), chunkX, chunkZ, map.ordinal()), null);
        return answer != null ? answer : new int[256];
    }

    // ---- chunks ----

    static long pack(int x, int z) {
        return (long) z << 32 | x & 0xFFFFFFFFL;
    }

    private HostChunk chunk(long packed) {
        return chunk((int) packed, (int) (packed >> 32));
    }

    private HostChunk chunk(int x, int z) {
        return chunks.get().at(this, x, z);
    }

    private long[] packed(String name) {
        return field(name) instanceof long[] chunks ? chunks : new long[0];
    }

    /** Like a block, the object only names a place. Nothing is loaded before somebody looks inside. */
    @Override
    public HostChunk getChunkAt(int x, int z) {
        return chunk(x, z);
    }

    @Override
    public HostChunk getChunkAt(int x, int z, boolean generate) {
        if (generate) {
            loadChunk(x, z, true);
        }
        return chunk(x, z);
    }

    @Override
    public HostChunk getChunkAt(Block block) {
        return chunk(block.getX() >> 4, block.getZ() >> 4);
    }

    @Override
    public boolean isChunkLoaded(int x, int z) {
        return LoadedChunks.has(id(), x, z);
    }

    @Override
    public boolean isChunkLoaded(Chunk chunk) {
        return isChunkLoaded(chunk.getX(), chunk.getZ());
    }

    @Override
    public boolean isChunkInUse(int x, int z) {
        return isChunkLoaded(x, z);
    }

    @Override
    public boolean isChunkGenerated(int x, int z) {
        return isChunkLoaded(x, z) || number("generated:" + x + ',' + z) != 0;
    }

    @Override
    public Chunk[] getLoadedChunks() {
        return Arrays.stream(packed("loadedChunks")).mapToObj(this::chunk).toArray(Chunk[]::new);
    }

    private long reportedCounts() {
        return Live.onServerThread() && isOpen() ? Live.region().worldCounts(id()) : -1;
    }

    private WorldCounts counts() {
        boolean local = Live.onServerThread();
        long now = local ? Live.core().moment() : 0;
        if (local && countedAt == now && counted != null && isOpen()) {
            return counted;
        }
        WorldCounts found = ask(() -> Live.core().worldCounts(id()), EMPTY_COUNTS);
        if (local && found != EMPTY_COUNTS && now == Live.core().moment() && isOpen()) {
            counted = found;
            countedAt = now;
        }
        return found;
    }

    @Override
    public int getChunkCount() {
        long pair = reportedCounts();
        return pair < 0 ? counts().chunks() : (int) pair;
    }

    @Override
    public int getTileEntityCount() {
        return (int) number("blockEntities");
    }

    @Override
    public int getTickableTileEntityCount() {
        return (int) number("tickingBlocks");
    }

    @Override
    public void loadChunk(Chunk chunk) {
        loadChunk(chunk.getX(), chunk.getZ(), true);
    }

    @Override
    public boolean loadChunk(int x, int z, boolean generate) {
        return (generate || isChunkGenerated(x, z)) && ask(() -> Live.core().worldChunk(id(), x, z, true), false);
    }

    @Override
    public boolean unloadChunk(int x, int z, boolean save) {
        return ask(() -> Live.core().worldChunk(id(), x, z, false), false);
    }

    @Override
    public boolean unloadChunkRequest(int x, int z) {
        return unloadChunk(x, z, true);
    }

    @Override
    public void getChunkAtAsync(
            int x, int z, boolean generate, boolean urgent, Consumer<? super Chunk> then) {
        if (Live.onServerThread() && isChunkLoaded(x, z)) {
            then.accept(chunk(x, z));
            return;
        }
        Live.pending().start(token -> Live.core().worldChunkAsync(id(), x, z, generate, token))
                .whenComplete((loaded, failure) -> call(() -> then.accept(Boolean.TRUE.equals(loaded) ? chunk(x, z) : null)));
    }

    @Override
    public void getChunksAtAsync(int minX, int minZ, int maxX, int maxZ, boolean urgent, Runnable then) {
        List<CompletableFuture<Boolean>> all = new ArrayList<>();
        for (int x = minX; x <= maxX; x++) {
            for (int z = minZ; z <= maxZ; z++) {
                int chunkX = x;
                int chunkZ = z;
                all.add(Live.pending().start(token ->
                        Live.core().worldChunkAsync(id(), chunkX, chunkZ, true, token)));
            }
        }
        CompletableFuture.allOf(all.toArray(CompletableFuture[]::new))
                .thenRun(() -> call(then));
    }

    /** The future would keep to itself what a plugin throws in it. */
    private void call(Runnable then) {
        try {
            then.run();
        } catch (Throwable e) {
            Live.logger().log(Level.SEVERE, "A plugin that waited for chunks of " + getName() + " failed when they came", e);
        }
    }

    @Override
    public boolean refreshChunk(int x, int z) {
        if (!isChunkLoaded(x, z)) {
            return false;
        }
        field("refresh", pack(x, z));
        return true;
    }

    @Override
    public boolean isChunkForceLoaded(int x, int z) {
        return number(forced(x, z)) != 0;
    }

    @Override
    public void setChunkForceLoaded(int x, int z, boolean forced) {
        field(forced(x, z), (byte) (forced ? 1 : 0));
    }

    private static String forced(int x, int z) {
        return "forced:" + x + ',' + z;
    }

    @Override
    public Collection<Chunk> getForceLoadedChunks() {
        return Arrays.stream(packed("forcedChunks")).<Chunk>mapToObj(this::chunk).toList();
    }

    @Override
    public Pointers pointers() {
        return Pointers.builder().withDynamic(Identity.NAME, this::getName).withDynamic(Identity.UUID, this::getUID).build();
    }

    @Override
    public boolean addPluginChunkTicket(int x, int z, Plugin plugin) {
        if (!plugin.isEnabled()) {
            throw new IllegalStateException(plugin.getName() + " is not enabled");
        }
        boolean added = ask(() -> Live.core().worldTickets(id(), x, z, plugin.getName(), true), false);
        tickets.computeIfAbsent(plugin, ignored -> ConcurrentHashMap.newKeySet()).add(pack(x, z));
        return added;
    }

    @Override
    public boolean removePluginChunkTicket(int x, int z, Plugin plugin) {
        Set<Long> held = tickets.get(plugin);
        return held != null && held.remove(pack(x, z))
                && ask(() -> Live.core().worldTickets(id(), x, z, plugin.getName(), false), false);
    }

    @Override
    public void removePluginChunkTickets(Plugin plugin) {
        for (long chunk : Set.copyOf(tickets.getOrDefault(plugin, Set.of()))) {
            removePluginChunkTicket((int) chunk, (int) (chunk >> 32), plugin);
        }
        tickets.remove(plugin);
    }

    @Override
    public Collection<Plugin> getPluginChunkTickets(int x, int z) {
        return tickets.entrySet().stream().filter(entry -> entry.getValue().contains(pack(x, z)))
                .map(Map.Entry::getKey).toList();
    }

    @Override
    public Map<Plugin, Collection<Chunk>> getPluginChunkTickets() {
        Map<Plugin, Collection<Chunk>> all = new HashMap<>();
        tickets.forEach((plugin, chunks) -> all.put(plugin, chunks.stream().<Chunk>map(this::chunk).toList()));
        return all;
    }

    @Override
    public Collection<Player> getPlayersSeeingChunk(int x, int z) {
        return Live.players().of(ask(() -> Live.core().worldTrackedBy(id(), x, z), new int[0]));
    }

    @Override
    public Collection<Player> getPlayersSeeingChunk(Chunk chunk) {
        return getPlayersSeeingChunk(chunk.getX(), chunk.getZ());
    }

    @Override
    public Collection<Chunk> getIntersectingChunks(BoundingBox box) {
        List<Chunk> found = new ArrayList<>();
        for (int x = (int) Math.floor(box.getMinX()) >> 4; x <= (int) Math.floor(box.getMaxX()) >> 4; x++) {
            for (int z = (int) Math.floor(box.getMinZ()) >> 4; z <= (int) Math.floor(box.getMaxZ()) >> 4; z++) {
                if (isChunkLoaded(x, z)) {
                    found.add(chunk(x, z));
                }
            }
        }
        return found;
    }

    // ---- entities ----

    List<Entity> entitiesIn(Box box) {
        return entities(() -> Live.core().worldEntities(id(), box));
    }

    /** What stands in a chunk, wherever else it reaches. */
    List<Entity> entitiesIn(int x, int z) {
        return entities(() -> Live.core().worldChunkEntities(id(), x, z));
    }

    private List<Entity> entities(Supplier<Crowd> question) {
        Crowd found = ask(question, new Crowd(new int[0], List.of()));
        found.fresh().forEach(Live.entities()::of);
        return Live.entities().all(found.all());
    }

    private <T> List<T> entitiesOf(Class<T> type) {
        return entitiesIn(null).stream().filter(type::isInstance).map(type::cast).collect(Collectors.toList());
    }

    @Override
    public List<Entity> getEntities() {
        return entitiesIn(null);
    }

    @Override
    public int getEntityCount() {
        long pair = reportedCounts();
        return pair < 0 ? counts().entities() : (int) (pair >>> 32);
    }

    @Override
    public List<LivingEntity> getLivingEntities() {
        return entitiesOf(LivingEntity.class);
    }

    @Override
    public <T extends Entity> Collection<T> getEntitiesByClass(Class<T> type) {
        return entitiesOf(type);
    }

    @Override
    @SafeVarargs
    @SuppressWarnings("unchecked")
    public final <T extends Entity> Collection<T> getEntitiesByClass(Class<T>... types) {
        return (Collection<T>) getEntitiesByClasses(types);
    }

    @Override
    public Collection<Entity> getEntitiesByClasses(Class<?>... types) {
        return entitiesIn(null).stream()
                .filter(entity -> Arrays.stream(types).anyMatch(type -> type.isInstance(entity)))
                .collect(Collectors.toList());
    }

    @Override
    public List<Player> getPlayers() {
        return ask(() -> Live.players().in(this), List.of());
    }

    @Override
    public int getPlayerCount() {
        return Live.players().count(this);
    }

    @Override
    public Entity getEntity(UUID id) {
        Entity entity = Live.entities().byUuid(id);
        return entity != null && entity.getWorld() == this ? entity : null;
    }

    @Override
    public Collection<Entity> getNearbyEntities(
            Location center, double x, double y, double z, Predicate<? super Entity> filter) {
        return getNearbyEntities(BoundingBox.of(center, x, y, z), filter);
    }

    @Override
    public Collection<Entity> getNearbyEntities(BoundingBox box, Predicate<? super Entity> filter) {
        List<Entity> found = entitiesIn(new Box(new Vec(box.getMinX(), box.getMinY(), box.getMinZ()),
                new Vec(box.getMaxX(), box.getMaxY(), box.getMaxZ())));
        if (filter != null) {
            found.removeIf(filter.negate());
        }
        return found;
    }

    @Override
    public <T extends Entity> T spawn(Location at, Class<T> type, Consumer<? super T> change, SpawnReason reason) {
        return Spawner.spawn(at, type, true, change, reason);
    }

    @Override
    public <T extends Entity> T spawn(Location at, Class<T> type, boolean randomise, Consumer<? super T> change) {
        return Spawner.spawn(at, type, randomise, change, SpawnReason.CUSTOM);
    }

    @Override
    public <T extends LivingEntity> T spawn(
            Location at, Class<T> type, SpawnReason reason, boolean randomise, Consumer<? super T> change) {
        return Spawner.spawn(at, type, randomise, change, reason);
    }

    @Override
    public Entity spawnEntity(Location at, EntityType type, boolean randomise) {
        return Spawner.spawn(at, type, randomise, null, SpawnReason.CUSTOM);
    }

    @Override
    public <T extends Entity> T createEntity(Location at, Class<T> type) {
        return type.cast(Spawner.make(at, Spawner.typeOf(type), Compound.EMPTY));
    }

    @Override
    public <T extends Entity> T addEntity(T entity) {
        Spawner.add(entity, SpawnReason.CUSTOM);
        return entity;
    }

    @Override
    public Item dropItem(Location at, ItemStack item, Consumer<? super Item> change) {
        return Spawner.drop(at, item, false, change);
    }

    @Override
    public Item dropItemNaturally(Location at, ItemStack item, Consumer<? super Item> change) {
        return Spawner.drop(at, item, true, change);
    }

    @Override
    public LightningStrike strikeLightning(Location at) {
        return (LightningStrike) Spawner.spawn(at, EntityType.LIGHTNING_BOLT, Compound.EMPTY, null, SpawnReason.CUSTOM);
    }

    @Override
    public LightningStrike strikeLightningEffect(Location at) {
        return (LightningStrike) Spawner.spawn(at, EntityType.LIGHTNING_BOLT,
                Compound.of("visualOnly", Nbt.flag(true)), null, SpawnReason.CUSTOM);
    }

    @Override
    public FallingBlock spawnFallingBlock(Location at, BlockData block) {
        return (FallingBlock) Spawner.spawn(at, EntityType.FALLING_BLOCK,
                Compound.of("BlockState", BlockForms.stateOf(block)), null, SpawnReason.DEFAULT);
    }

    @Override
    @SuppressWarnings("deprecation")
    public FallingBlock spawnFallingBlock(Location at, MaterialData block) {
        return spawnFallingBlock(at, Bukkit.getUnsafe().fromLegacy(block).createBlockData());
    }

    @Override
    public FallingBlock spawnFallingBlock(Location at, Material material, byte data) {
        return spawnFallingBlock(at, new MaterialData(material, data));
    }

    @Override
    public boolean createExplosion(double x, double y, double z, float power, boolean fire, boolean breaks,
            Entity source) {
        return createExplosion(new Location(this, x, y, z), power, fire, breaks, source);
    }

    @Override
    public boolean createExplosion(Location at, float power, boolean fire, boolean breaks, Entity source) {
        return Live.core().worldExplode(Places.toWire(at), power, fire, breaks, Entities.idOf(source));
    }

    @Override
    public <T extends AbstractArrow> T spawnArrow(
            Location at, Vector direction, float speed, float spread, Class<T> type) {
        Random random = ThreadLocalRandom.current();
        double scatter = SCATTER * spread;
        Vector way = direction.clone().normalize().add(new Vector(random.nextGaussian() * scatter,
                random.nextGaussian() * scatter, random.nextGaussian() * scatter)).multiply(speed);
        return spawn(at.clone().setDirection(way), type, arrow -> arrow.setVelocity(way), SpawnReason.CUSTOM);
    }

    // ---- trees ----

    @Override
    public boolean generateTree(Location at, TreeType species) {
        return Trees.grow(this, at, null, species);
    }

    @Override
    @SuppressWarnings("deprecation")
    public boolean generateTree(Location at, TreeType species, BlockChangeDelegate receiver) {
        return Trees.grow(this, at, species, receiver);
    }

    @Override
    public boolean generateTree(Location at, Random random, TreeType species) {
        return Trees.grow(this, at, random, species);
    }

    @Override
    public boolean generateTree(Location at, Random random, TreeType species, Consumer<? super BlockState> change) {
        return change == null ? generateTree(at, random, species) : Trees.growChanged(this, at, random, species, change);
    }

    @Override
    public boolean generateTree(Location at, Random random, TreeType species, Predicate<? super BlockState> wanted) {
        return wanted == null ? generateTree(at, random, species) : Trees.grow(this, at, random, species, wanted);
    }

    @Override
    public boolean hasCollisionsIn(BoundingBox box) {
        return Collisions.withBlocks(box, (x, y, z) -> getBlockAt(x, y, z).getCollisionShape().getBoundingBoxes());
    }

    // ---- climate and creatures ----

    @Override
    public double getTemperature(int x, int z) {
        return getTemperature(x, getSeaLevel(), z);
    }

    @Override
    public double getTemperature(int x, int y, int z) {
        return Weathers.temperature(getBiome(x, y, z));
    }

    @Override
    public double getHumidity(int x, int z) {
        return getHumidity(x, getSeaLevel(), z);
    }

    @Override
    public double getHumidity(int x, int y, int z) {
        return Weathers.humidity(getBiome(x, y, z));
    }

    @Override
    public ChunkSnapshot getEmptyChunkSnapshot(int x, int z, boolean withBiomes, boolean withTemperature) {
        return HostChunkSnapshot.empty(this, x, z, withBiomes || withTemperature);
    }

    @Override
    public boolean hasBonusChest() {
        return dimension().flag("bonusChest", false);
    }

    @Override
    public void sendGameEvent(Entity source, GameEvent event, Vector at) {
        field("noise", Compound.builder().put("event", Registries.GAME_EVENTS.of(event)).put("by", Entities.idOf(source))
                .put("x", at.getX()).put("y", at.getY()).put("z", at.getZ()).build());
    }

    @Override
    public Collection<Material> getInfiniburn() {
        String tag = dimension().string("infiniburn");
        Tag<Material> blocks = tag == null || tag.isEmpty() ? null
                : Bukkit.getTag(Tag.REGISTRY_BLOCKS, NamespacedKey.fromString(tag), Material.class);
        return blocks == null ? Set.of() : blocks.getValues();
    }

    /**
     * Where worlds have clocks, one without days always has a full moon, although a clock goes on in the end. Before that
     * its time counted.
     */
    @Override
    public MoonPhase getMoonPhase() {
        return isFixedTime() && field("defaultClock") instanceof String
                ? MoonPhase.FULL_MOON : MoonPhase.getPhase(getFullTime() / DAY);
    }

    @Override
    public RayTraceResult rayTraceBlocks(Position start, Vector direction, double distance,
            FluidCollisionMode fluids, boolean ignorePassable, Predicate<? super Block> filter) {
        Vector step = direction.clone().normalize();
        Vector from = new Vector(start.x(), start.y(), start.z());
        double left = distance;
        while (left > 0) {
            Hit hit = Live.core().worldRayTrace(new Loc(id(), from.getX(), from.getY(), from.getZ(), 0, 0),
                    step.getX(), step.getY(), step.getZ(), left, fluids.ordinal(), ignorePassable, false);
            if (hit == null) {
                return null;
            }
            Block block = getBlockAt(hit.p().x(), hit.p().y(), hit.p().z());
            Vector at = new Vector(hit.at().x(), hit.at().y(), hit.at().z());
            if (filter == null || filter.test(block)) {
                return new RayTraceResult(at, block, Places.face(hit.face()));
            }
            double through = Rays.leaves(at, step, block.getX(), block.getY(), block.getZ());
            left -= from.distance(at) + through;
            from = at.add(step.clone().multiply(through));
        }
        return null;
    }

    @Override
    public RayTraceResult rayTraceEntities(Position start, Vector direction, double distance,
            double size, Predicate<? super Entity> filter) {
        Vector from = new Vector(start.x(), start.y(), start.z());
        BoundingBox area = BoundingBox.of(from, from).expandDirectional(
                direction.clone().normalize().multiply(distance)).expand(size);
        return Rays.nearest(from, direction, distance, size, getNearbyEntities(area, filter));
    }

    @Override
    public RayTraceResult rayTrace(Position start, Vector direction, double distance,
            FluidCollisionMode fluids, boolean ignorePassable, double size, Predicate<? super Entity> entities,
            Predicate<? super Block> blocks) {
        RayTraceResult block = rayTraceBlocks(start, direction, distance, fluids, ignorePassable, blocks);
        Vector from = new Vector(start.x(), start.y(), start.z());
        double reach = block == null ? distance : from.distance(block.getHitPosition());
        RayTraceResult entity = rayTraceEntities(start, direction, reach, size, entities);
        return entity == null ? block : entity;
    }

    @Override
    public boolean lineOfSightExists(Location from, Location to) {
        Vector way = to.toVector().subtract(from.toVector());
        return way.lengthSquared() == 0
                || rayTraceBlocks(from, way, way.length(), FluidCollisionMode.NEVER, true) == null;
    }

    // ---- time, weather and rules ----

    @Override
    public Location getSpawnLocation() {
        Location now = ask(() -> Places.toJava(Live.core().worldSpawnPoint(id())), null);
        spawn = now == null ? spawn : now.clone();
        return now != null ? now : spawn == null ? new Location(this, 0, 0, 0) : spawn.clone();
    }

    @Override
    public boolean setSpawnLocation(Location at) {
        field("spawn", Compound.builder()
                .put("pos", new int[] {at.getBlockX(), at.getBlockY(), at.getBlockZ()})
                .put("yaw", at.getYaw()).put("pitch", at.getPitch()).build());
        return true;
    }

    @Override
    public boolean setSpawnLocation(int x, int y, int z, float yaw) {
        return setSpawnLocation(new Location(this, x, y, z, yaw, 0));
    }

    @Override
    public long getFullTime() {
        return ask(() -> Live.core().worldTime(id()), 0L);
    }

    /** Some worlds, such as the nether, have no clock that could be set. */
    @Override
    public void setFullTime(long time) {
        try {
            tell(() -> Live.core().worldSetTime(id(), ON_SERVER_CLOCK, time));
        } catch (OpException e) {
            if (e.code != Err.STATE) {
                throw e;
            }
        }
    }

    @Override
    public long getTime() {
        return Math.floorMod(getFullTime(), DAY);
    }

    /** Time only goes forward, so that the number of days stays right. */
    @Override
    public void setTime(long time) {
        long now = getFullTime();
        setFullTime(now + Math.floorMod(time - now, DAY));
    }

    @Override
    public long getGameTime() {
        return number("gameTime");
    }

    /** Rain makes the day a little shorter, and a thunderstorm is none. What somebody has just set counts from the next tick on. */
    @Override
    public boolean isDayTime() {
        return !isFixedTime() && darkness() < DUSK;
    }

    @Override
    public boolean hasStorm() {
        return number("rain") != 0;
    }

    @Override
    public void setStorm(boolean storm) {
        field("rain", Nbt.flag(storm));
    }

    @Override
    public int getWeatherDuration() {
        return (int) number("rainTicks");
    }

    @Override
    public void setWeatherDuration(int ticks) {
        field("rainTicks", ticks);
    }

    @Override
    public boolean isThundering() {
        return number("thunder") != 0;
    }

    @Override
    public void setThundering(boolean thundering) {
        field("thunder", Nbt.flag(thundering));
    }

    @Override
    public int getThunderDuration() {
        return (int) number("thunderTicks");
    }

    @Override
    public void setThunderDuration(int ticks) {
        field("thunderTicks", ticks);
    }

    @Override
    public boolean isClearWeather() {
        return !hasStorm() && !isThundering();
    }

    @Override
    public int getClearWeatherDuration() {
        return (int) number("clearTicks");
    }

    @Override
    public void setClearWeatherDuration(int ticks) {
        field("clearTicks", ticks);
    }

    @Override
    public Difficulty getDifficulty() {
        return Difficulty.values()[(int) number("difficulty")];
    }

    @Override
    public void setDifficulty(Difficulty difficulty) {
        field("difficulty", difficulty.ordinal());
    }

    @Override
    public boolean isHardcore() {
        return number("hardcore") != 0;
    }

    @Override
    public void setHardcore(boolean hardcore) {
        field("hardcore", Nbt.flag(hardcore));
    }

    @Override
    public boolean getPVP() {
        return number("pvp") != 0;
    }

    @Override
    public void setPVP(boolean pvp) {
        field("pvp", Nbt.flag(pvp));
    }

    @Override
    public boolean isAutoSave() {
        return number("autoSave") != 0;
    }

    @Override
    public void setAutoSave(boolean save) {
        field("autoSave", Nbt.flag(save));
    }

    @Override
    public void save(boolean flush) {
        tell(() -> Live.core().worldSave(id(), flush));
    }

    @Override
    public int getViewDistance() {
        return (int) number("viewDistance");
    }

    @Override
    public void setViewDistance(int distance) {
        field("viewDistance", distance);
    }

    @Override
    public int getSimulationDistance() {
        return (int) number("simulationDistance");
    }

    @Override
    public void setSimulationDistance(int distance) {
        field("simulationDistance", distance);
    }

    @Override
    public int getSendViewDistance() {
        return (int) number("sendViewDistance");
    }

    @Override
    public String[] getGameRules() {
        return Arrays.stream(GameRule.values()).filter(HostWorld::has).map(rule -> rule.getKey().getKey()).toArray(String[]::new);
    }

    /** Rules of experiments are part of the API, but no world without the experiment has them. */
    private static boolean has(GameRule<?> rule) {
        return RULES.computeIfAbsent(rule, asked -> {
            try {
                Live.core().worldRule(0, asked.getKey().toString());
                return true;
            } catch (OpException e) {
                if (e.code != Err.ARGUMENT) {
                    throw e;
                }
                return false;
            }
        });
    }

    @Override
    public boolean isGameRule(String rule) {
        return GameRule.getByName(rule) != null;
    }

    @Override
    public String getGameRuleValue(String rule) {
        GameRule<?> known = GameRule.getByName(rule);
        return known == null ? null : String.valueOf(getGameRuleValue(known));
    }

    @Override
    @SuppressWarnings("unchecked")
    public <T> T getGameRuleValue(GameRule<T> rule) {
        LegacyGameRule view = LegacyGameRule.of(rule);
        if (view != null) {
            return (T) view.toLegacy().apply(getGameRuleValue(view.modern()));
        }
        if (!has(rule)) {
            throw new IllegalArgumentException("No world has the game rule " + rule.getKey());
        }
        String value = ask(() -> Live.core().worldRule(id(), rule.getKey().toString()), null);
        return value == null ? getGameRuleDefault(rule) : read(rule, value);
    }

    @SuppressWarnings("unchecked")
    private static <T> T read(GameRule<T> rule, String value) {
        return (T) (rule.getType() == Boolean.class ? (Object) Boolean.valueOf(value) : Integer.valueOf(value));
    }

    @Override
    @SuppressWarnings("unchecked")
    public <T> T getGameRuleDefault(GameRule<T> rule) {
        LegacyGameRule view = LegacyGameRule.of(rule);
        if (view != null) {
            return (T) view.toLegacy().apply(getGameRuleDefault(view.modern()));
        }
        if (!has(rule)) {
            throw new IllegalArgumentException("No world has the game rule " + rule.getKey());
        }
        return read(rule, Live.core().serverRuleDefault(rule.getKey().toString()));
    }

    private boolean setRule(GameRule<?> rule, String value) {
        return ask(() -> Live.core().worldSetRule(id(), rule.getKey().toString(), value), false);
    }

    @Override
    public boolean setGameRuleValue(String rule, String value) {
        GameRule<?> known = GameRule.getByName(rule);
        return known != null && has(known) && setRule(known, value);
    }

    @Override
    public <T> boolean setGameRule(GameRule<T> rule, T value) {
        LegacyGameRule view = LegacyGameRule.of(rule);
        Object stored = view == null ? value : view.toModern().apply(value);
        return has(rule) && setRule(rule, stored.toString());
    }

    @Override
    public WorldBorder getWorldBorder() {
        return border;
    }

    // ---- sounds and effects ----

    @Override
    public void playSound(Location at, Sound sound, SoundCategory category, float volume, float pitch) {
        Effects.sound(at, Effects.nameOf(sound), category, volume, pitch, null, Effects.EVERYBODY);
    }

    @Override
    public void playSound(Location at, String sound, SoundCategory category, float volume, float pitch) {
        Effects.sound(at, sound, category, volume, pitch, null, Effects.EVERYBODY);
    }

    @Override
    public void playSound(Location at, Sound sound, SoundCategory category, float volume, float pitch, long seed) {
        Effects.sound(at, Effects.nameOf(sound), category, volume, pitch, seed, Effects.EVERYBODY);
    }

    @Override
    public void playSound(Location at, String sound, SoundCategory category, float volume, float pitch, long seed) {
        Effects.sound(at, sound, category, volume, pitch, seed, Effects.EVERYBODY);
    }

    @Override
    public void playSound(Entity at, Sound sound, SoundCategory category, float volume, float pitch) {
        playSound(at.getLocation(), sound, category, volume, pitch);
    }

    @Override
    public void playSound(Entity at, String sound, SoundCategory category, float volume, float pitch) {
        playSound(at.getLocation(), sound, category, volume, pitch);
    }

    @Override
    public void playSound(Entity at, Sound sound, SoundCategory category, float volume, float pitch, long seed) {
        playSound(at.getLocation(), sound, category, volume, pitch, seed);
    }

    @Override
    public void playSound(Entity at, String sound, SoundCategory category, float volume, float pitch, long seed) {
        playSound(at.getLocation(), sound, category, volume, pitch, seed);
    }

    @Override
    public void playEffect(Location at, Effect effect, int data, int radius) {
        Effects.play(at, effect, data, Effects.around(at, radius));
    }

    @Override
    public <T> void playEffect(Location at, Effect effect, T data, int radius) {
        Effects.play(at, effect, Effects.dataOf(effect, data), Effects.around(at, radius));
    }

    @Override
    public <T> void spawnParticle(Particle particle, List<Player> receivers, Player source, double x, double y,
            double z, int count, double offsetX, double offsetY, double offsetZ, double speed, T data, boolean force) {
        Effects.particles(new Location(this, x, y, z), particle, count, new Vector(offsetX, offsetY, offsetZ),
                speed, data, force, receivers == null ? Effects.EVERYBODY : Entities.idsOf(receivers));
    }

    // ---- everything else ----

    @Override
    public Path getWorldPath() {
        Path folder = HostContext.current().serverFolder().resolve(field("folder") instanceof String path ? path : getName());
        Path known = HostContext.fromHere(folder);
        Path container = Bukkit.getWorldContainer().toPath();
        return known.isAbsolute() || known.startsWith(container) ? known : container.resolve(known);
    }

    @Override
    public File getWorldFolder() {
        return getWorldPath().toFile();
    }

    @Override
    public WorldType getWorldType() {
        return field("type") instanceof String type ? WorldType.valueOf(type.toUpperCase(Locale.ROOT)) : WorldType.NORMAL;
    }

    @Override
    public ChunkGenerator getGenerator() {
        return terrain == null ? null : terrain.generator();
    }

    @Override
    public BiomeProvider getBiomeProvider() {
        return terrain == null ? null : terrain.biomes();
    }

    @Override
    public synchronized UsualBiomes vanillaBiomeProvider() {
        if (usualBiomes == null) {
            usualBiomes = new UsualBiomes(this);
        }
        return usualBiomes;
    }

    @Override
    public List<BlockPopulator> getPopulators() {
        return populators;
    }

    public Terrain terrain() {
        return terrain;
    }

    public void terrain(Terrain maker) {
        terrain = maker;
    }

    @Override
    public boolean canGenerateStructures() {
        return dimension().flag("structures", true);
    }

    @Override
    public boolean isNatural() {
        return getEnvironment() == Environment.NORMAL;
    }

    @Override
    public boolean isBedWorks() {
        return getEnvironment() == Environment.NORMAL;
    }

    @Override
    public boolean hasSkyLight() {
        return dimension().flag("sky", getEnvironment() != Environment.NETHER);
    }

    @Override
    public boolean hasCeiling() {
        return dimension().flag("ceiling", getEnvironment() == Environment.NETHER);
    }

    @Override
    public boolean isRespawnAnchorWorks() {
        return dimension().flag("anchors", getEnvironment() == Environment.NETHER);
    }

    @Override
    public boolean isPiglinSafe() {
        return !dimension().flag("zombifies", getEnvironment() != Environment.NETHER);
    }

    @Override
    public boolean isUltraWarm() {
        return dimension().flag("hot", getEnvironment() == Environment.NETHER);
    }

    @Override
    public boolean hasRaids() {
        return dimension().flag("raids", getEnvironment() != Environment.NETHER);
    }

    @Override
    public double getCoordinateScale() {
        return dimension().decimal("scale", getEnvironment() == Environment.NETHER ? 8 : 1);
    }

    @Override
    public boolean isFixedTime() {
        return dimension().flag("still", getEnvironment() != Environment.NORMAL);
    }

    @Override
    public Spigot spigot() {
        return new Spigot() {
            @Override
            public LightningStrike strikeLightning(Location at, boolean silent) {
                return HostWorld.this.strikeLightning(at);
            }

            @Override
            public LightningStrike strikeLightningEffect(Location at, boolean silent) {
                return HostWorld.this.strikeLightningEffect(at);
            }
        };
    }

    @Override
    public synchronized PersistentDataContainer getPersistentDataContainer() {
        if (data == null) {
            data = DataContainer.of(field("data") instanceof Compound stored ? stored : Compound.EMPTY)
                    .onChange(changed -> field("data", changed));
        }
        return data;
    }

    @Override
    public Iterable<? extends Audience> audiences() {
        return getPlayers();
    }

    @Override
    public void sendPluginMessage(Plugin plugin, String channel, byte[] message) {
        getPlayers().forEach(player -> player.sendPluginMessage(plugin, channel, message));
    }

    @Override
    public Set<String> getListeningPluginChannels() {
        Set<String> channels = new HashSet<>();
        getPlayers().forEach(player -> channels.addAll(player.getListeningPluginChannels()));
        return channels;
    }

    @Override
    public void setMetadata(String name, MetadataValue value) {
        Live.metadata().set(getUID(), name, value);
    }

    @Override
    public List<MetadataValue> getMetadata(String name) {
        return Live.metadata().get(getUID(), name);
    }

    @Override
    public boolean hasMetadata(String name) {
        return Live.metadata().has(getUID(), name);
    }

    @Override
    public void removeMetadata(String name, Plugin plugin) {
        Live.metadata().remove(getUID(), name, plugin);
    }

    @Override
    public String toString() {
        return "CraftWorld{name=" + getName() + "}";
    }
}
