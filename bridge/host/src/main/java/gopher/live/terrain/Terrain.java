package gopher.live.terrain;

import gopher.gen.Events;
import gopher.live.Registries;
import gopher.live.world.HostWorld;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Random;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.FutureTask;
import java.util.concurrent.Semaphore;
import java.util.concurrent.TimeUnit;
import java.util.function.Supplier;
import org.bukkit.World;
import org.bukkit.block.Biome;
import org.bukkit.generator.BiomeProvider;
import org.bukkit.generator.BlockPopulator;
import org.bukkit.generator.ChunkGenerator;

/**
 * What a plugin makes of a world. Chunks are made on threads of their own. Populators may change the chunks around theirs, so what
 * they do is worked out for each chunk alone and laid over the bare land, whichever of the chunks is asked for first.
 */
public final class Terrain {
    private static final int AT_ONCE = 4;
    private static final long PATIENCE_SECONDS = 20;
    private static final int KEPT = 256;
    private static final int SIDE = 3;
    private static final int CELL = 4;
    private static final long SEED_X = 341873128712L;
    private static final long SEED_Z = 132897987541L;

    private final ChunkGenerator generator;
    private final Semaphore turns = new Semaphore(AT_ONCE);
    private final Map<Long, FutureTask<Draft>> bare = kept();
    private final Map<Long, FutureTask<Decoration[]>> decorated = kept();
    private BiomeProvider biomes;
    private HostWorld world;
    private int defaultBiome;
    private volatile boolean old = true;

    /** One of both may be null. */
    Terrain(ChunkGenerator generator, BiomeProvider biomes) {
        this.generator = generator;
        this.biomes = biomes;
    }

    private static <T> Map<Long, FutureTask<T>> kept() {
        return new LinkedHashMap<>(KEPT, 0.75f, true) {
            @Override
            protected boolean removeEldestEntry(Map.Entry<Long, FutureTask<T>> eldest) {
                return size() > KEPT;
            }
        };
    }

    /** The one of a world about which nobody says more. */
    public static Biome usualBiome(World.Environment environment) {
        return switch (environment) {
            case NETHER -> Biome.NETHER_WASTES;
            case THE_END -> Biome.THE_END;
            default -> Biome.PLAINS;
        };
    }

    void settle(HostWorld world) {
        this.world = world;
        defaultBiome = Registries.BIOMES.of(usualBiome(world.getEnvironment()));
        if (biomes == null && generator != null) {
            biomes = generator.getDefaultBiomeProvider(world);
        }
    }

    /** Drops the chunks that were kept for their neighbours. Plugins may hold a world long after it is gone. */
    public void forget() {
        for (Map<Long, ?> kept : List.of(bare, decorated)) {
            synchronized (kept) {
                kept.clear();
            }
        }
    }

    public ChunkGenerator generator() {
        return generator;
    }

    public BiomeProvider biomes() {
        return biomes;
    }

    /** Never on the server thread. A plugin that hangs keeps no more than a few threads. */
    public void make(Events.ChunkGenerate e) {
        try {
            if (!turns.tryAcquire(PATIENCE_SECONDS, TimeUnit.SECONDS)) {
                throw new IllegalStateException("The generator of " + world.getName() + " has hung up on other chunks");
            }
        } catch (InterruptedException interrupted) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException(interrupted);
        }
        try {
            Draft draft = finished(e);
            int minY = world.getMinHeight();
            e.sections(draft.packedStates());
            e.biomes(draft.packedBiomes());
            e.tiles(draft.packedTiles(e.x() << 4, minY, e.z() << 4));
            e.entities(draft.packedEntities());
            e.blockTicks(draft.blockTicks);
            e.fluidTicks(draft.fluidTicks);
        } finally {
            turns.release();
        }
    }

    private Draft finished(Events.ChunkGenerate e) {
        List<BlockPopulator> populators = world.getPopulators();
        if (!e.sections().isEmpty()) {
            Draft draft = new Draft(height(), defaultBiome);
            draft.take(e.sections(), e.biomes(), e.tiles(), e.entities(), world.getMinHeight());
            build(draft, e.x(), e.z());
            if (!populators.isEmpty()) {
                alone(draft, e.x(), e.z(), populators);
            }
            return draft;
        }
        if (populators.isEmpty()) {
            Draft draft = new Draft(height(), defaultBiome);
            build(draft, e.x(), e.z());
            return draft;
        }
        Draft draft = bareAt(e.x(), e.z()).copy();
        for (int i = 0; i < HostRegion.CHUNKS; i++) {
            int x = e.x() + i % SIDE - 1;
            int z = e.z() + i / SIDE - 1;
            Decoration[] around = shared(decorated, x, z, () -> decorate(x, z, populators));
            around[HostRegion.CHUNKS - 1 - i].applyTo(draft);
        }
        return draft;
    }

    private int height() {
        return world.getMaxHeight() - world.getMinHeight();
    }

    /** The core only knows what is underneath of this chunk, so the populators find nothing around it. */
    private void alone(Draft draft, int x, int z, List<BlockPopulator> populators) {
        Draft[] land = new Draft[HostRegion.CHUNKS];
        for (int i = 0; i < land.length; i++) {
            land[i] = i == land.length / 2 ? draft.copy() : new Draft(height(), defaultBiome);
        }
        populate(x, z, land, populators)[land.length / 2].applyTo(draft);
    }

    private Draft bareAt(int x, int z) {
        return shared(bare, x, z, () -> {
            Draft draft = new Draft(height(), defaultBiome);
            build(draft, x, z);
            return draft;
        });
    }

    private Decoration[] decorate(int x, int z, List<BlockPopulator> populators) {
        Draft[] land = new Draft[HostRegion.CHUNKS];
        for (int i = 0; i < land.length; i++) {
            land[i] = bareAt(x + i % SIDE - 1, z + i / SIDE - 1);
        }
        return populate(x, z, land, populators);
    }

    private Decoration[] populate(int x, int z, Draft[] land, List<BlockPopulator> populators) {
        HostRegion region = HostRegion.around(world, x, z, land);
        Random random = decorating(world.getSeed(), x, z);
        try {
            for (BlockPopulator populator : populators) {
                Runnable back = region.mark();
                try {
                    populator.populate(world, random, x, z, region);
                } catch (RuntimeException | LinkageError e) {
                    back.run();
                    Populating.failed(populator, world, x, z, e);
                }
            }
        } finally {
            region.settle();
        }
        return region.changes();
    }

    static Random decorating(long seed, int x, int z) {
        Random random = new Random(seed);
        long perX = random.nextLong() / 2 * 2 + 1;
        long perZ = random.nextLong() / 2 * 2 + 1;
        random.setSeed(x * perX + z * perZ ^ seed);
        return random;
    }

    /** Whoever comes second waits for the first. A failure is not kept. */
    private static <T> T shared(Map<Long, FutureTask<T>> known, int x, int z, Supplier<T> make) {
        long key = (long) z << 32 | x & 0xFFFFFFFFL;
        FutureTask<T> mine = new FutureTask<>(make::get);
        FutureTask<T> first;
        synchronized (known) {
            first = known.putIfAbsent(key, mine);
        }
        if (first == null) {
            first = mine;
            mine.run();
        }
        try {
            return first.get();
        } catch (ExecutionException e) {
            synchronized (known) {
                known.remove(key, first);
            }
            throw e.getCause() instanceof RuntimeException failure ? failure : new IllegalStateException(e.getCause());
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException(e);
        }
    }

    private void build(Draft draft, int x, int z) {
        int minY = world.getMinHeight();
        if (biomes != null) {
            for (int y = 0; y < draft.height(); y += CELL) {
                for (int cell = 0; cell < CELL * CELL; cell++) {
                    int cellX = cell % CELL * CELL;
                    int cellZ = cell / CELL * CELL;
                    draft.biomeCell(cellX, y, cellZ, Registries.BIOMES.of(biomes.getBiome(
                            world, (x << 4) + cellX, minY + y, (z << 4) + cellZ, Climate.UNKNOWN)));
                }
            }
        }
        if (generator == null) {
            return;
        }
        HostChunkData data = HostChunkData.of(draft, minY);
        generator.generateNoise(world, random(x, z), x, z, data);
        generator.generateSurface(world, random(x, z), x, z, data);
        generator.generateBedrock(world, random(x, z), x, z, data);
        generator.generateCaves(world, random(x, z), x, z, data);
        if (old) {
            buildAtOnce(draft, x, z);
        }
    }

    private static Random random(int x, int z) {
        return new Random(x * SEED_X + z * SEED_Z);
    }

    /** Generators from before 1.17 fill a chunk in one go, and say so by not refusing it. */
    @SuppressWarnings("deprecation")
    private void buildAtOnce(Draft draft, int x, int z) {
        HostBiomeGrid grid = HostBiomeGrid.of(draft, world.getMinHeight());
        ChunkGenerator.ChunkData made;
        try {
            if (generator.isParallelCapable()) {
                made = generator.generateChunkData(world, random(x, z), x, z, grid);
            } else {
                synchronized (generator) {
                    made = generator.generateChunkData(world, random(x, z), x, z, grid);
                }
            }
        } catch (UnsupportedOperationException newer) {
            old = false;
            return;
        }
        if (!(made instanceof HostChunkData data)) {
            throw new IllegalStateException("The generator of " + world.getName() + " has to use createChunkData, but it returned " + made);
        }
        draft.takeBlocks(data.draft());
    }

    /** An empty chunk for generators that fill it in one go. */
    public static ChunkGenerator.ChunkData blank(World world) {
        return HostChunkData.of(new Draft(world.getMaxHeight() - world.getMinHeight(), 0), world.getMinHeight());
    }
}
