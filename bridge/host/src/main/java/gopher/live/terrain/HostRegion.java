package gopher.live.terrain;

import gopher.boot.HostContext;
import gopher.gen.BlockSet;
import gopher.gen.Border;
import gopher.gen.OpException;
import gopher.gen.Pos;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.entity.Spawner;
import gopher.live.world.Collisions;
import gopher.live.world.Fluids;
import gopher.live.world.HostBorder;
import gopher.live.world.HostWorld;
import gopher.live.world.Rays;
import gopher.live.world.Trees;
import gopher.live.world.state.BlockStates;
import gopher.live.world.state.HostBlockState;
import gopher.value.Values;
import gopher.value.block.BlockForms;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import io.papermc.paper.block.fluid.FluidData;
import io.papermc.paper.world.MoonPhase;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.List;
import java.util.Random;
import java.util.Set;
import java.util.function.Consumer;
import java.util.function.IntFunction;
import java.util.function.Predicate;
import java.util.stream.Stream;
import org.bukkit.FeatureFlag;
import org.bukkit.HeightMap;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.TreeType;
import org.bukkit.block.Biome;
import org.bukkit.block.BlockState;
import org.bukkit.block.data.BlockData;
import org.bukkit.entity.Boat;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Mob;
import org.bukkit.entity.Shulker;
import org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason;
import org.bukkit.generator.LimitedRegion;
import org.bukkit.util.BoundingBox;

/** A chunk with those around it, as populators see them before they are in the world. */
public abstract class HostRegion implements LimitedRegion {
    static final String CLASS = "org.bukkit.craftbukkit.generator.CraftLimitedRegion";
    static final int CHUNKS = 9;
    private static final int SIDE = 3;
    private static final int BUFFER = 16;

    private HostWorld world;
    private int centerX;
    private int centerZ;
    private int minY;
    private int height;
    /** By rows from the north west, each null until somebody looks there. Somebody else may read them too. */
    private Draft[] land;
    private IntFunction<Draft> source;
    private Decoration[] changes;
    private Object official;
    private Runnable atEnd;
    /** As it was when somebody first asked, or null. */
    private Border border;

    @Override
    public MoonPhase getMoonPhase() {
        return world.getMoonPhase();
    }

    static HostRegion around(HostWorld world, int centerX, int centerZ, IntFunction<Draft> source) {
        HostRegion region = HostContext.current().synthesizer().create(CLASS);
        region.world = world;
        region.centerX = centerX;
        region.centerZ = centerZ;
        region.minY = world.getMinHeight();
        region.height = world.getMaxHeight() - region.minY;
        region.land = new Draft[CHUNKS];
        region.source = source;
        region.beings = new ArrayList<>();
        region.changes = new Decoration[CHUNKS];
        for (int i = 0; i < CHUNKS; i++) {
            region.changes[i] = new Decoration();
        }
        return region;
    }

    Decoration[] changes() {
        return changes;
    }

    private Draft land(int chunk) {
        Draft known = land[chunk];
        if (known == null) {
            land[chunk] = known = source.apply(chunk);
        }
        return known;
    }

    /** What a populator does later can be taken back by running the answer. */
    Runnable mark() {
        Decoration[] before = Stream.of(changes).map(Decoration::copy).toArray(Decoration[]::new);
        int known = beings.size();
        return () -> {
            changes = before;
            List<Entity> later = beings.subList(Math.min(known, beings.size()), beings.size());
            later.forEach(HostRegion::taken);
            later.clear();
        };
    }

    /** What getHandle returns. Only plugins that use server internals set it. */
    public Object official() {
        return official;
    }

    /** The work is done once the last populator is over. */
    public void official(Object official, Runnable atEnd) {
        this.official = official;
        this.atEnd = atEnd;
    }

    private int chunkAt(int x, int z) {
        return ((z >> 4) - centerZ + 1) * SIDE + (x >> 4) - centerX + 1;
    }

    private void check(int x, int y, int z) {
        if (!isInRegion(x, y, z)) {
            throw new IllegalArgumentException("Coordinates " + x + ", " + y + ", " + z + " are not in the region");
        }
    }

    private int state(int x, int y, int z) {
        int chunk = chunkAt(x, z);
        Integer changed = changes[chunk].state(Decoration.key(x, y - minY, z));
        return changed == null ? land(chunk).get(x & 15, y - minY, z & 15) : changed;
    }

    @Override
    public HostWorld getWorld() {
        return world;
    }

    @Override
    public NamespacedKey getKey() {
        return world.getKey();
    }

    @Override
    public Set<FeatureFlag> getFeatureFlags() {
        return world.getFeatureFlags();
    }

    @Override
    public int getBuffer() {
        return BUFFER;
    }

    @Override
    public int getCenterChunkX() {
        return centerX;
    }

    @Override
    public int getCenterChunkZ() {
        return centerZ;
    }

    @Override
    public boolean isInRegion(Location at) {
        return isInRegion(at.getBlockX(), at.getBlockY(), at.getBlockZ());
    }

    @Override
    public boolean isInRegion(int x, int y, int z) {
        return Math.abs((x >> 4) - centerX) <= 1 && Math.abs((z >> 4) - centerZ) <= 1
                && y >= minY && y < minY + height;
    }

    @Override
    public Material getType(int x, int y, int z) {
        check(x, y, z);
        return Values.current().blocks().ofState(state(x, y, z)).material();
    }

    @Override
    public BlockData getBlockData(int x, int y, int z) {
        check(x, y, z);
        return BlockForms.of(state(x, y, z));
    }

    @Override
    public FluidData getFluidData(int x, int y, int z) {
        check(x, y, z);
        return Fluids.of(state(x, y, z));
    }

    @Override
    public boolean lineOfSightExists(Location from, Location to) {
        check(from.getBlockX(), from.getBlockY(), from.getBlockZ());
        check(to.getBlockX(), to.getBlockY(), to.getBlockZ());
        return Rays.free(from.toVector(), to.toVector(), this::shape);
    }

    @Override
    public void setBlockData(int x, int y, int z, BlockData block) {
        check(x, y, z);
        changes[chunkAt(x, z)].state(Decoration.key(x, y - minY, z), BlockForms.stateOf(block));
    }

    private Compound tileAt(int x, int y, int z) {
        int chunk = chunkAt(x, z);
        int key = Decoration.key(x, y - minY, z);
        Compound tile = changes[chunk].tile(key);
        return tile == null && changes[chunk].state(key) == null ? land(chunk).tile(x & 15, y - minY, z & 15) : tile;
    }

    @Override
    public BlockState getBlockState(int x, int y, int z) {
        BlockData data = getBlockData(x, y, z);
        Compound tile = tileAt(x, y, z);
        int chunk = chunkAt(x, z);
        int key = Decoration.key(x, y - minY, z);
        HostBlockState state = (HostBlockState) BlockStates.loose(data, tile);
        state.at(x, y, z);
        state.home(new HostBlockState.Home() {
            @Override
            public HostWorld world() {
                return world;
            }

            @Override
            public boolean update(boolean force) {
                boolean same = force || getType(x, y, z) == state.getType();
                if (same) {
                    setBlockState(x, y, z, state);
                }
                return same;
            }

            @Override
            public Compound tile() {
                return tileAt(x, y, z);
            }

            @Override
            public void tile(Compound now) {
                changes[chunk].state(key, state(x, y, z));
                changes[chunk].tile(key, now);
            }
        });
        return state;
    }

    @Override
    public void setBlockState(int x, int y, int z, BlockState block) {
        setBlockData(x, y, z, block.getBlockData());
        Compound tile = BlockStates.tileOf(block);
        if (tile != null) {
            changes[chunkAt(x, z)].tile(Decoration.key(x, y - minY, z), tile);
        }
    }

    @Override
    public List<BlockState> getTileEntities() {
        List<BlockState> found = new ArrayList<>();
        for (int i = 0; i < CHUNKS; i++) {
            int cornerX = centerX - 1 + i % SIDE << 4;
            int cornerZ = centerZ - 1 + i / SIDE << 4;
            land(i).tiles().keySet().forEach(key ->
                    found.add(getBlockState(cornerX + (key & 15), minY + (key >> 8), cornerZ + (key >> 4 & 15))));
        }
        return found;
    }

    @Override
    public Biome getBiome(int x, int y, int z) {
        check(x, y, z);
        int chunk = chunkAt(x, z);
        Integer changed = changes[chunk].biome(cell(x, y, z));
        return Registries.BIOMES.get(changed == null ? land(chunk).biome(x & 15, y - minY, z & 15) : changed);
    }

    @Override
    public Biome getComputedBiome(int x, int y, int z) {
        return getBiome(x, y, z);
    }

    @Override
    public void setBiome(int x, int y, int z, Biome biome) {
        check(x, y, z);
        changes[chunkAt(x, z)].biome(cell(x, y, z), Registries.BIOMES.of(biome));
    }

    /** What has the same biome as a block has the same key. */
    private int cell(int x, int y, int z) {
        int corner = Draft.isFine() ? -1 : -4;
        return Decoration.key(x & corner, y - minY & corner, z & corner);
    }

    // ---- updates and beings ----

    private static final Compound VARIED = Compound.of("varied", 2);

    /** Those in the core are only there for as long as populators change them. The saved form goes into the chunk. */
    private List<Entity> beings;

    @Override
    public void scheduleBlockUpdate(int x, int y, int z) {
        check(x, y, z);
        changes[chunkAt(x, z)].blockTicks.add(new Pos(x, y, z));
    }

    @Override
    public void scheduleFluidUpdate(int x, int y, int z) {
        check(x, y, z);
        changes[chunkAt(x, z)].fluidTicks.add(new Pos(x, y, z));
    }

    void settle() {
        if (atEnd != null) {
            atEnd.run();
        }
        for (Entity being : beings) {
            Compound saved = taken(being);
            Location at = being.getLocation();
            if (saved != null && isInRegion(at)) {
                changes[chunkAt(at.getBlockX(), at.getBlockZ())].entities.add(saved);
            }
        }
        beings.clear();
    }

    /** Null for one that the populator has removed again. */
    private static Compound taken(Entity being) {
        try {
            return (Compound) NbtReader.network(Live.core().landTake(being.getEntityId()));
        } catch (OpException e) {
            Live.requireGone(e);
            return null;
        }
    }

    private Entity make(Location at, EntityType type, boolean varied) {
        check(at.getBlockX(), at.getBlockY(), at.getBlockZ());
        Location place = at.clone();
        place.setWorld(world);
        boolean mob = type.getEntityClass() != null && Mob.class.isAssignableFrom(type.getEntityClass());
        return Spawner.make(place, type, varied && mob ? VARIED : Compound.EMPTY);
    }

    @Override
    public Entity spawnEntity(Location at, EntityType type, boolean varied) {
        return addEntity(make(at, type, varied));
    }

    @Override
    public <T extends Entity> T createEntity(Location at, Class<T> type) {
        return type.cast(make(at, Spawner.typeOf(type), false));
    }

    @Override
    public <T extends Entity> T addEntity(T entity) {
        beings.add(entity);
        return entity;
    }

    private <T extends Entity> T bring(Location at, Class<T> type, boolean varied, Consumer<? super T> change) {
        T entity = addEntity(type.cast(make(at, Spawner.typeOf(type), varied)));
        if (change != null) {
            change.accept(entity);
        }
        return entity;
    }

    @Override
    public <T extends Entity> T spawn(Location at, Class<T> type, Consumer<? super T> change, SpawnReason reason) {
        return bring(at, type, true, change);
    }

    @Override
    public <T extends Entity> T spawn(Location at, Class<T> type, boolean varied, Consumer<? super T> change) {
        return bring(at, type, varied, change);
    }

    /** What the populators of this chunk have brought in so far. */
    @Override
    public List<Entity> getEntities() {
        return List.copyOf(beings);
    }

    @Override
    public List<LivingEntity> getLivingEntities() {
        return List.copyOf(getEntitiesByClass(LivingEntity.class));
    }

    @Override
    public <T extends Entity> Collection<T> getEntitiesByClass(Class<T> type) {
        return beings.stream().filter(type::isInstance).map(type::cast).toList();
    }

    @Override
    public Collection<Entity> getEntitiesByClasses(Class<?>... types) {
        return beings.stream().filter(being -> Arrays.stream(types).anyMatch(type -> type.isInstance(being))).toList();
    }

    /** Only what is in this region counts, because no chunk may be loaded for it. */
    private Collection<BoundingBox> shape(int x, int y, int z) {
        return isInRegion(x, y, z) ? getBlockData(x, y, z).getCollisionShape(new Location(world, x, y, z)).getBoundingBoxes() : List.of();
    }

    @Override
    public boolean hasCollisionsIn(BoundingBox box) {
        return Collisions.withBlocks(box, this::shape)
                || beings.stream().anyMatch(being -> (being instanceof Boat || being instanceof Shulker) && being.getBoundingBox().overlaps(box))
                || HostBorder.crosses(border(), box);
    }

    /** Populators look into many boxes, and the server answers other threads only now and then. */
    private Border border() {
        if (border == null) {
            border = ((HostBorder) world.getWorldBorder()).current();
        }
        return border;
    }

    // ---- trees ----

    private static final int REACH = 15;
    private static final int DEPTH = 5;
    private static final int TALL = 48;
    private static final int NOWHERE = 0xFFFF;

    /** The blocks around a place as the core reads them. It does not know this land. Nothing but air at the end is left out. */
    private byte[] around(int x, int y, int z, int top) {
        int side = 2 * REACH + 1;
        int corner = y - DEPTH;
        byte[] states = new byte[side * side * (Math.min(y + TALL, top) - corner) * 2];
        int air = Values.current().blocks().of(Material.AIR).defaultState();
        int at = 0;
        int end = 0;
        for (int dy = corner; dy < Math.min(y + TALL, top); dy++) {
            for (int dz = z - REACH; dz <= z + REACH; dz++) {
                for (int dx = x - REACH; dx <= x + REACH; dx++) {
                    int state = isInRegion(dx, dy, dz) ? state(dx, dy, dz) : NOWHERE;
                    states[at++] = (byte) (state >> 8);
                    states[at++] = (byte) state;
                    if (state != air) {
                        end = at;
                    }
                }
            }
        }
        return Arrays.copyOf(states, end);
    }

    @Override
    public boolean generateTree(Location at, Random random, TreeType species) {
        return generateTree(at, random, species, (Predicate<? super BlockState>) null);
    }

    @Override
    public boolean generateTree(Location at, Random random, TreeType species, Consumer<? super BlockState> change) {
        return generateTree(at, random, species, state -> {
            if (change != null) {
                change.accept(state);
            }
            return true;
        });
    }

    @Override
    public boolean generateTree(Location at, Random random, TreeType species, Predicate<? super BlockState> wanted) {
        int x = at.getBlockX();
        int y = at.getBlockY();
        int z = at.getBlockZ();
        check(x, y, z);
        int top = minY + height;
        List<BlockSet> blocks = Trees.grown(() -> Live.core().landTree(
                x, y, z, Trees.number(species), random.nextLong(), REACH, DEPTH, top, around(x, y, z, top)));
        for (BlockSet block : blocks) {
            if (!isInRegion(block.x(), block.y(), block.z())) {
                continue;
            }
            BlockState state = BlockStates.loose(BlockForms.of(block.s()), null);
            if (wanted == null || wanted.test(state)) {
                setBlockState(block.x(), block.y(), block.z(), state);
            }
        }
        return !blocks.isEmpty();
    }

    @Override
    public int getHighestBlockYAt(int x, int z) {
        return getHighestBlockYAt(x, z, HeightMap.MOTION_BLOCKING);
    }

    @Override
    public int getHighestBlockYAt(Location at) {
        return getHighestBlockYAt(at.getBlockX(), at.getBlockZ());
    }

    @Override
    public int getHighestBlockYAt(Location at, HeightMap map) {
        return getHighestBlockYAt(at.getBlockX(), at.getBlockZ(), map);
    }

    /** As on Paper this is the place above the highest block, one more than in a world. Two of the maps do not know what populators change. */
    @Override
    public int getHighestBlockYAt(int x, int z, HeightMap map) {
        check(x, minY, z);
        boolean early = map == HeightMap.OCEAN_FLOOR_WG || map == HeightMap.WORLD_SURFACE_WG;
        return minY + Heights.above(map, height, y -> early ? land(chunkAt(x, z)).get(x & 15, y, z & 15) : state(x, minY + y, z));
    }
}
