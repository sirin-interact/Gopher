package gopher.live.terrain;

import gopher.gen.Events;
import gopher.live.Registries;
import gopher.live.world.HostWorld;
import java.util.ArrayList;
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Random;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.Future;
import java.util.concurrent.FutureTask;
import java.util.concurrent.Semaphore;
import java.util.concurrent.TimeUnit;
import java.util.function.IntFunction;
import java.util.function.Supplier;
import java.util.stream.Stream;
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
    /** In seconds as well. The chunks around may have to be made first, and a chunk that misses its turn never gets its ores. */
    private static final long WILD_PATIENCE = 60;
    private static final int KEPT = 256;
    private static final int WILD_KEPT = 1024;
    /** Changes of a world that are kept for the chunks around, each of about 70 bytes. */
    private static final int MOST_CHANGES = 1 << 20;
    private static final int SIDE = 3;
    private static final int CELL = 4;
    private static final long SEED_X = 341873128712L;
    private static final long SEED_Z = 132897987541L;

    private final ChunkGenerator generator;
    private final boolean natural;
    private final Turns turns = new Turns();
    private final Turns naming = new Turns();
    private final Map<Long, FutureTask<Draft>> bare = kept(KEPT);
    private final Map<Long, FutureTask<Decoration[]>> decorated;
    /** Only where the game makes the land. */
    private Wild wild;
    private BiomeProvider biomes;
    private HostWorld world;
    private int defaultBiome;
    private volatile boolean old = true;
    /** The game puts its own things on what the generator makes. Then the core asks twice: for the bare land, and for what the populators add. */
    private boolean continued;

    /** One of both may be null. */
    Terrain(ChunkGenerator generator, BiomeProvider biomes) {
        this(generator, biomes, false);
    }

    private Terrain(ChunkGenerator generator, BiomeProvider biomes, boolean natural) {
        this.generator = generator;
        this.biomes = biomes;
        this.natural = natural;
        decorated = kept(natural ? WILD_KEPT : KEPT);
    }

    /** That of a world to which plugins only add something, and whose biomes they may choose. */
    static Terrain ofTheGame(BiomeProvider biomes) {
        return new Terrain(null, biomes, true);
    }

    static <T> Map<Long, T> kept(int most) {
        return new LinkedHashMap<>(most, 0.75f, true) {
            @Override
            protected boolean removeEldestEntry(Map.Entry<Long, T> eldest) {
                return size() > most;
            }
        };
    }

    static long place(int x, int z) {
        return (long) z << 32 | x & 0xFFFFFFFFL;
    }

    static int x(long place) {
        return (int) place;
    }

    static int z(long place) {
        return (int) (place >> 32);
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
        if (natural) {
            wild = new Wild(world, this::rename);
        }
    }

    /** What the game makes of this world. */
    void leave(int parts) {
        continued = parts != 0 && (parts & 1 << Parts.NOISE.ordinal()) == 0;
    }

    boolean hasWork() {
        return !natural || biomes != null || !Populating.inRegions(world.getPopulators()).isEmpty();
    }

    /** Drops the chunks that were kept for their neighbours. Plugins may hold a world long after it is gone. */
    public void forget() {
        for (Map<Long, ?> kept : List.of(bare, decorated)) {
            synchronized (kept) {
                kept.clear();
            }
        }
        if (wild != null) {
            wild.forget();
        }
    }

    public ChunkGenerator generator() {
        return generator;
    }

    public BiomeProvider biomes() {
        return biomes;
    }

    /** Never on the server thread. */
    public void make(Events.ChunkGenerate e) {
        if (natural) {
            add(e);
            return;
        }
        turns.take(PATIENCE_SECONDS);
        try {
            write(e, finished(e));
        } finally {
            turns.done();
        }
    }

    /** So that a plugin that hangs keeps no more than a few threads. */
    private final class Turns {
        private final Semaphore free = new Semaphore(AT_ONCE);
        /** Nobody has had a turn for as long as somebody waits for one. */
        private volatile boolean hung;

        void take(long seconds) {
            try {
                hung = !free.tryAcquire(seconds, TimeUnit.SECONDS);
            } catch (InterruptedException interrupted) {
                Thread.currentThread().interrupt();
                throw new IllegalStateException(interrupted);
            }
            if (hung) {
                throw new IllegalStateException("What makes the chunks of " + world.getName() + " has hung up on other chunks");
            }
        }

        /** Of those who have waited in vain only the first one does so. */
        void takeSoon(long seconds) {
            take(hung ? 0 : seconds);
        }

        void done() {
            free.release();
        }
    }

    private void write(Events.ChunkGenerate e, Draft draft) {
        e.sections(draft.packedStates());
        e.biomes(draft.packedBiomes());
        e.tiles(draft.packedTiles(e.x() << 4, world.getMinHeight(), e.z() << 4));
        e.entities(draft.packedEntities());
        e.blockTicks(draft.blockTicks);
        e.fluidTicks(draft.fluidTicks);
    }

    /** What plugins add to a chunk of the game, which stays as it is when that is nothing. */
    private void add(Events.ChunkGenerate e) {
        List<BlockPopulator> populators = Populating.inRegions(world.getPopulators());
        if (biomes == null && populators.isEmpty()) {
            return;
        }
        Draft draft = new Draft(height(), defaultBiome);
        draft.take(e.sections(), e.biomes(), e.tiles(), e.entities(), world.getMinHeight());
        rename(draft, e.x(), e.z());
        if (!populators.isEmpty()) {
            Draft own = draft;
            wild.keep(place(e.x(), e.z()), own);
            wild.at(undecorated(e.x(), e.z())); // before the turn, because it takes its time
            turns.takeSoon(WILD_PATIENCE);
            try {
                draft = decorated(own, e.x(), e.z(), populators);
            } finally {
                turns.done();
            }
            if (biomes == null && draft == own) {
                return;
            }
        }
        write(e, draft);
    }

    /** Gives land of the game the biomes of a plugin. */
    private void rename(Draft draft, int x, int z) {
        if (biomes == null) {
            return;
        }
        naming.takeSoon(PATIENCE_SECONDS);
        try {
            build(draft, x, z);
        } finally {
            naming.done();
        }
    }

    /** The chunks around whose populators have not run yet. */
    private List<Long> undecorated(int x, int z) {
        List<Long> places = new ArrayList<>();
        synchronized (decorated) {
            for (int i = 0; i < HostRegion.CHUNKS; i++) {
                long place = place(x + i % SIDE - 1, z + i / SIDE - 1);
                if (!decorated.containsKey(place)) {
                    places.add(place);
                }
            }
        }
        return places;
    }

    private Draft finished(Events.ChunkGenerate e) {
        List<BlockPopulator> populators = world.getPopulators();
        if (!e.sections().isEmpty()) {
            Draft draft = new Draft(height(), defaultBiome);
            draft.take(e.sections(), e.biomes(), e.tiles(), e.entities(), world.getMinHeight());
            if (!continued) {
                build(draft, e.x(), e.z());
            }
            if (!populators.isEmpty()) {
                alone(draft, e.x(), e.z(), populators);
            }
            return draft;
        }
        if (continued || populators.isEmpty()) {
            Draft draft = new Draft(height(), defaultBiome);
            build(draft, e.x(), e.z());
            return draft;
        }
        return decorated(bareAt(e.x(), e.z()), e.x(), e.z(), populators);
    }

    /** A copy of a chunk with everything that the populators there and around put into it, or the same one when that is nothing. */
    private Draft decorated(Draft bare, int centerX, int centerZ, List<BlockPopulator> populators) {
        Draft draft = bare;
        for (int i = 0; i < HostRegion.CHUNKS; i++) {
            int x = centerX + i % SIDE - 1;
            int z = centerZ + i / SIDE - 1;
            Decoration part = shared(decorated, x, z, () -> populate(x, z,
                    chunk -> bareAt(x + chunk % SIDE - 1, z + chunk / SIDE - 1), populators))[HostRegion.CHUNKS - 1 - i];
            if (part.size() > 0) {
                draft = draft == bare ? bare.copy() : draft;
                part.applyTo(draft);
            }
        }
        thin();
        return draft;
    }

    /** Populators that change most of a chunk would fill the memory of the plugins. What is dropped is worked out again when it is needed. */
    private void thin() {
        synchronized (decorated) {
            long all = decorated.values().stream().mapToLong(Terrain::weight).sum();
            for (Iterator<FutureTask<Decoration[]>> eldest = decorated.values().iterator(); all > MOST_CHANGES && eldest.hasNext();) {
                long weight = weight(eldest.next());
                if (weight > 0) {
                    eldest.remove();
                    all -= weight;
                }
            }
        }
    }

    private static long weight(FutureTask<Decoration[]> made) {
        return made.state() == Future.State.SUCCESS ? Stream.of(made.resultNow()).mapToLong(Decoration::size).sum() : 0;
    }

    private int height() {
        return world.getMaxHeight() - world.getMinHeight();
    }

    /** The core only knows what is underneath of this chunk, so the populators find nothing around it. */
    private void alone(Draft draft, int x, int z, List<BlockPopulator> populators) {
        int center = HostRegion.CHUNKS / 2;
        Draft own = draft.copy();
        populate(x, z, chunk -> chunk == center ? own : new Draft(height(), defaultBiome), populators)[center].applyTo(draft);
    }

    private Draft bareAt(int x, int z) {
        if (natural) {
            return wild.at(List.of(place(x, z))).getFirst();
        }
        return shared(bare, x, z, () -> {
            Draft draft = new Draft(height(), defaultBiome);
            build(draft, x, z);
            return draft;
        });
    }

    private Decoration[] populate(int x, int z, IntFunction<Draft> land, List<BlockPopulator> populators) {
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
        long key = place(x, z);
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

    static Random random(int x, int z) {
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
