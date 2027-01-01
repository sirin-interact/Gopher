package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.get;
import static gopher.nms.Official.named;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import ca.spottedleaf.concurrentutil.lock.ReentrantAreaLock;
import gopher.live.player.HostPlayer;
import gopher.value.nbt.Compound;
import it.unimi.dsi.fastutil.longs.LongIterator;
import it.unimi.dsi.fastutil.longs.LongIterators;
import it.unimi.dsi.fastutil.longs.LongOpenHashSet;
import java.util.Map;
import java.util.function.LongConsumer;
import java.util.function.Consumer;
import org.bukkit.World;

/** The way in which plugins that draw maps ask the server for chunks. Theirs come from the core like all others. */
public final class ChunkSystem {
    private static final String PLACE = "ca.spottedleaf.moonrise.patches.chunk_system.scheduling.";
    private static final String LEVEL = "level";

    private ChunkSystem() {}

    static void connect(Object handle, HostPlayer player) {
        Object loader = create(named("ca.spottedleaf.moonrise.patches.chunk_system.player.RegionizedPlayerChunkLoader$PlayerChunkLoaderData"));
        set(loader, "sentChunks", new SentChunks(player));
        set(handle, "chunkLoader", loader);
    }

    /** The core owns the set. Read it only when a plugin actually needs the list, never on a tick. */
    private static final class SentChunks extends LongOpenHashSet {
        private final HostPlayer player;

        SentChunks(HostPlayer player) {
            super(0);
            this.player = player;
        }

        @Override
        public boolean contains(long key) {
            return player.isChunkSent(key);
        }

        @Override
        public long[] toLongArray() {
            return player.order("sent", Compound.EMPTY) instanceof long[] sent ? sent : new long[0];
        }

        @Override
        public LongIterator iterator() {
            return LongIterators.wrap(toLongArray());
        }

        @Override
        public int size() {
            return toLongArray().length;
        }

        @Override
        public boolean isEmpty() {
            return size() == 0;
        }

        @Override
        public void forEach(LongConsumer action) {
            for (long key : toLongArray()) {
                action.accept(key);
            }
        }
    }

    /** Each level gets one when a plugin asks for the first time. */
    public static Object scheduler(Object level) {
        synchronized (level) {
            Object known = get(level, "chunkSystem");
            if (known == null) {
                Object holders = create(named(PLACE + "ChunkHolderManager"));
                set(holders, LEVEL, level);
                known = create(named(PLACE + "ChunkTaskScheduler"));
                set(known, "schedulingLockArea", new ReentrantAreaLock());
                set(known, "chunkHolderManager", holders);
                set(level, "chunkSystem", known);
            }
            return known;
        }
    }

    /** There is one for every place, so nobody has to read the files, which the core is writing. */
    public static Object holder(Object manager, int x, int z) {
        Object holder = create(named(PLACE + "NewChunkHolder"));
        set(holder, LEVEL, get(manager, LEVEL));
        set(holder, "chunkX", x);
        set(holder, "chunkZ", z);
        return holder;
    }

    public static Object present(Object holder, Object status) {
        return LevelChunks.loadedIn(get(holder, LEVEL), (int) get(holder, "chunkX"), (int) get(holder, "chunkZ"));
    }

    public static Object hooks() {
        Stand.Reply load = ChunkSystem::load;
        return Stand.in(named("ca.spottedleaf.moonrise.common.PlatformHooks"), Map.of("scheduleChunkLoad", load));
    }

    /** Chunks that do not exist are only made for those who want a complete one. The others get null. */
    @SuppressWarnings("unchecked")
    private static Object load(Object[] arguments) {
        World world = LevelAccess.world(arguments[0]);
        int x = (int) arguments[1];
        int z = (int) arguments[2];
        boolean makes = arguments[3] == constant(type("world.level.chunk.status.ChunkStatus"), "FULL");
        Consumer<Object> then = (Consumer<Object>) arguments[6];
        world.getChunkAtAsync(x, z, makes, chunk ->
                Hollow.attempt(() -> then.accept(chunk == null ? null : LevelChunks.at(world, x, z))));
        return null;
    }
}
