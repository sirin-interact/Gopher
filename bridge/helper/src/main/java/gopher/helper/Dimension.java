package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.callStatic;
import static gopher.helper.Reflect.construct;
import static gopher.helper.Reflect.copy;
import static gopher.helper.Reflect.game;
import static gopher.helper.Reflect.get;
import static gopher.helper.Reflect.getStatic;
import static gopher.helper.Reflect.implement;
import static gopher.helper.Reflect.set;

import gopher.helper.ChunkForm.Finished;
import gopher.helper.Shaper.Shape;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Deque;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Queue;
import java.util.Set;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.concurrent.Executor;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import java.util.function.BooleanSupplier;
import java.util.function.Function;
import java.util.function.Supplier;

/**
 * Finishes chunks of one dimension with the chunk map of the game. Its methods belong to the thread that runs the levels, unless they say otherwise.
 *
 * <p>Chunks around the finished ones are only begun and hold parts of trees and other features that cross the border. They are kept in files of
 * our own, because the core owns those of the world, and must be found again when the world grows there.
 */
final class Dimension implements Source {
    private static final int KEPT = 256;
    private static final int LET_GO = 16; // in one tick, when memory is short
    private static final int BACKLOG = 128; // chunks on their way to the disk, which take more memory there than before
    private static final long KEPT_FOR = TimeUnit.SECONDS.toNanos(60);
    private static final String REGION = "region";
    /** Steps after which a chunk still holds nothing of its neighbours. */
    private static final Set<String> ALONE = Set.of("minecraft:empty", "minecraft:structure_starts", "minecraft:structure_references",
        "minecraft:noise_biomes", "minecraft:biomes", "minecraft:noise", "minecraft:surface");

    /** So far around a finished chunk the others get blocks as well, which take most of the memory. */
    private static final int RICH = 3;
    private static final long BARE_SIZE = 15L << 10;
    private static final long RICH_SIZE = 105L << 10; // on top of that
    private static final long GOING_SIZE = 30L << 10; // of those that are packed for the disk, whatever they are
    private static final long PACKED_SIZE = 105L << 10; // until they are written
    private static final long WRITTEN = TimeUnit.SECONDS.toNanos(30); // after which a chunk is on the disk for sure

    /** The chunks that the game needs for all wanted ones together. It reads those on the disk with all their blocks, however far away they are. */
    final class Surroundings {
        private record Gone(Object number, long since) {
        }

        private final int radius;
        /** For how many wanted chunks each of them is there. */
        private final Map<Long, Integer> chunks = new HashMap<>();
        private final Set<Long> rich = new HashSet<>();
        /** Rich ones that nobody wants any more. The game may still have them, and the files may not show them yet. */
        private final Map<Long, Gone> gone = new HashMap<>();
        private int held; // of those that are gone

        Surroundings(int radius) {
            this.radius = radius;
        }

        void add(int x, int z) {
            for (int i = x - radius; i <= x + radius; i++) {
                for (int k = z - radius; k <= z + radius; k++) {
                    Long key = key(i, k);
                    if (chunks.merge(key, 1, Integer::sum) == 1 && isSaved(i, k) || isNear(i - x, k - z)) {
                        rich.add(key);
                        gone.remove(key);
                    }
                }
            }
        }

        void remove(int x, int z) {
            long now = System.nanoTime();
            for (int i = x - radius; i <= x + radius; i++) {
                for (int k = z - radius; k <= z + radius; k++) {
                    Long key = key(i, k);
                    if (chunks.merge(key, -1, (a, b) -> a + b == 0 ? null : a + b) == null && rich.remove(key)) {
                        gone.put(key, new Gone(number(position(i, k)), now));
                    }
                }
            }
        }

        /** Returns how much memory another wanted chunk would take, or anything above most if it is more than that. */
        long growth(int x, int z, long most) {
            long size = 0;
            for (int i = x - radius; i <= x + radius; i++) {
                for (int k = z - radius; k <= z + radius; k++) {
                    size += chunks.containsKey(key(i, k)) ? 0 : BARE_SIZE;
                }
            }
            for (int i = x - radius; i <= x + radius && size <= most; i++) {
                for (int k = z - radius; k <= z + radius; k++) {
                    Long key = key(i, k);
                    if (!rich.contains(key) && (isNear(i - x, k - z) || !chunks.containsKey(key) && isSaved(i, k))) {
                        size += RICH_SIZE;
                    }
                }
            }
            return size;
        }

        private static boolean isNear(int x, int z) {
            return Math.max(Math.abs(x), Math.abs(z)) <= RICH;
        }

        private boolean isSaved(int x, int z) {
            return gone.containsKey(key(x, z)) || !isNew(x, z);
        }

        void forget(long now) {
            held = 0;
            gone.values().removeIf(chunk -> {
                boolean there = isHeld(chunk.number);
                held += there ? 1 : 0;
                return !there && now - chunk.since > WRITTEN;
            });
        }

        long size() {
            return Math.max(chunks.size(), Dimension.this.size()) * BARE_SIZE + (rich.size() + held) * RICH_SIZE;
        }
    }

    /** A chunk that somebody has asked for. It stays for a while, since its neighbours usually follow. */
    private static final class Wanted {
        final int x;
        final int z;
        final Object position;
        final Object number;
        final CompletableFuture<Finished> finished = new CompletableFuture<>();
        final long askedAt = System.currentTimeMillis() / 1000;
        boolean old;
        List<Shape> shapes;
        long since;

        Wanted(int x, int z, Object position) {
            this.x = x;
            this.z = z;
            this.position = position;
            number = number(position);
        }
    }

    final ChunkForm form;
    private final Object chunks;
    private final Object map;
    private final Object storage;
    private final Function<Object, Object> tickets;
    private final Object ticket;
    private Object shapeTicket; // with which a chunk gets no further than its shape
    /** For how many wanted chunks each one is held until it has the shape of somebody else. */
    private final Map<Long, Integer> held = new HashMap<>();
    private final Object lastStep;
    private final Executor background;
    private final Executor files;
    private final Regions world;
    private final Regions own;
    private final ExecutorService writer = Executors.newSingleThreadExecutor(Thread.ofPlatform().daemon().name("writer").factory());
    /** When chunks were written to our own files, until their tables say so. */
    private final Map<Long, Integer> stored = new ConcurrentHashMap<>();
    private final Executor later;
    private final Map<Long, CompletableFuture<Object>> leaving = new ConcurrentHashMap<>();
    private final Map<Long, Wanted> wanted = new HashMap<>();
    private final Deque<Wanted> done = new ArrayDeque<>();
    /** Released chunks that the game still has because of others. It would not make them again. */
    private final Map<Long, Wanted> released = new HashMap<>();
    private final Surroundings surroundings;
    /** Chunks whose surroundings have the shape that somebody else wants. */
    private final Queue<Wanted> shaped = new ConcurrentLinkedQueue<>();
    private final Supplier<Shaper> shapers;
    private volatile Shaper shaper; // from the first such chunk on

    Dimension(Object level, Object registries, Object access, Path folder) {
        form = new ChunkForm(level, registries);
        chunks = call(level, "getChunkSource");
        map = get(chunks, "chunkMap");
        background = (Executor) callStatic(game("util.Util"), "backgroundExecutor");
        files = (Executor) callStatic(game("util.Util"), "ioPool");
        shapers = () -> new Shaper(level, registries, background);
        later = CompletableFuture.delayedExecutor(2, TimeUnit.SECONDS, background);
        lastStep = getStatic(game("world.level.chunk.status.ChunkStatus"), "SPAWN");
        Class<?> kind = game("server.level.TicketType");
        Class<?> levels = game("server.level.ChunkLevel");
        int distance = (Integer) callStatic(levels, "byStatus", lastStep);
        surroundings = new Surroundings((Integer) getStatic(levels, "MAX_LEVEL") - distance);
        tickets = step -> construct(game("server.level.Ticket"), construct(kind, getStatic(kind, "NO_TIMEOUT"), getStatic(kind, "FLAG_LOADING")),
            callStatic(levels, "byStatus", step));
        ticket = tickets.apply(lastStep);

        Path scratch = ((Path) call(access, "getDimensionPath", call(level, "dimension"))).resolve(REGION);
        world = new Regions(folder.resolve(REGION));
        own = new Regions(scratch);
        Object before = get(map, "worker");
        storage = Storage.create(Storage.infoOf(before), scratch, this);
        set(map, "worker", storage);
        lookForStructuresIn(storage, get(level, "structureCheck"));
        call(before, "close");
        disconnect(level);
    }

    /** Keeps finished chunks out of the parts of the level that only a running server empties again. */
    private void disconnect(Object level) {
        set(map, "chunkStatusListener", implement(game("world.level.entity.ChunkStatusUpdateListener"), arguments -> null));
        Object ignored = implement(game("world.level.chunk.LevelChunk$UnsavedListener"), arguments -> null);
        set(map, "worldGenContext", copy(get(map, "worldGenContext"), Map.of("unsavedListener", ignored)));
    }

    private static void lookForStructuresIn(Object storage, Object check) {
        if (Reflect.hasField(check.getClass(), "storageScanner")) {
            set(check, "storageScanner", copy(get(check, "storageScanner"), Map.of("storageAccess", storage)));
        } else {
            set(check, "storageAccess", storage);
        }
    }

    private static long key(int x, int z) {
        return (long) x << 32 | z & 0xffffffffL;
    }

    private static Object number(Object position) {
        return call(position, Reflect.has(position.getClass(), "pack", 0) ? "pack" : "toLong");
    }

    private static Object position(int x, int z) {
        return construct(game("world.level.ChunkPos"), x, z);
    }

    /** Puts something into copies of the chunks in the files of the world. */
    byte[] paint(Object level, Object registries, Painter.Order order) throws IOException {
        return new Painter(level, registries, world, order).paint();
    }

    /** An old chunk was finished in an earlier version, so the files of the world have it already. */
    CompletableFuture<Finished> request(int x, int z, boolean old, List<Shape> shapes) {
        Wanted known = wanted.getOrDefault(key(x, z), released.get(key(x, z)));
        if (known != null) {
            return known.finished;
        }
        Wanted chunk = new Wanted(x, z, position(x, z));
        chunk.old = old;
        surroundings.add(x, z);
        wanted.put(key(x, z), chunk);
        if (shapes.isEmpty()) {
            finish(chunk);
        } else {
            shape(chunk, shapes);
        }
        return chunk.finished;
    }

    private CompletableFuture<?> made(int x, int z, Object step) {
        return (CompletableFuture<?>) call(chunks, "getChunkFutureMainThread", x, z, step, true);
    }

    private void finish(Wanted chunk) {
        call(chunks, "addTicket", ticket, chunk.position);
        made(chunk.x, chunk.z, lastStep).whenComplete((result, problem) -> finish(chunk, result, problem));
    }

    /** Lets the game shape the chunks of which a finished one holds something, and changes them before it goes on with any. */
    private void shape(Wanted chunk, List<Shape> shapes) {
        if (shaper == null) {
            shaper = shapers.get();
            shapeTicket = tickets.apply(shaper.step);
        }
        for (Shape shape : shapes) {
            if (held.merge(key(shape.x(), shape.z()), 1, Integer::sum) == 1) {
                call(chunks, "addTicket", shapeTicket, position(shape.x(), shape.z()));
            }
        }
        chunk.shapes = shapes;
        CompletableFuture<?>[] all = new CompletableFuture<?>[shapes.size()];
        for (int i = 0; i < all.length; i++) {
            Shape shape = shapes.get(i);
            all[i] = made(shape.x(), shape.z(), shaper.step).thenCompose(result -> {
                Object begun = call(result, "orElse", (Object) null);
                return begun == null || stored.containsKey(key(shape.x(), shape.z())) || !isNew(shape.x(), shape.z())
                    ? CompletableFuture.completedFuture(null) : shaper.shape(key(shape.x(), shape.z()), begun, shape);
            });
        }
        CompletableFuture.allOf(all).whenComplete((nothing, problem) -> {
            if (problem != null) {
                chunk.finished.completeExceptionally(problem);
            }
            shaped.add(chunk);
        });
    }

    private void letGo(List<Shape> shapes) {
        for (Shape shape : shapes) {
            if (held.merge(key(shape.x(), shape.z()), -1, (a, b) -> a + b == 0 ? null : a + b) == null) {
                call(get(chunks, "ticketStorage"), "removeTicket", shapeTicket, position(shape.x(), shape.z()));
            }
        }
    }

    /** Returns how much memory the game would need for one more chunk and those around it, besides what it needs anyway, or anything above most. */
    long needs(int x, int z, long most) {
        return surroundings.growth(x, z, most);
    }

    /** Returns how much memory the chunks take that are there or soon will be. */
    long load() {
        int going = ((Map<?, ?>) get(map, "pendingUnloads")).size() + leaving.size();
        return surroundings.size() + going * GOING_SIZE + writes() * PACKED_SIZE;
    }

    /** Runs on any thread, but always before the game makes the chunk a part of the level. */
    private static void finish(Wanted chunk, Object result, Throwable problem) {
        Object made = result == null ? null : call(result, "orElse", (Object) null);
        if (made == null || game("world.level.chunk.ImposterProtoChunk").isInstance(made)) {
            String reason = made == null ? "the game gave it up" : "it is finished already";
            chunk.finished.completeExceptionally(new IOException("chunk " + chunk.x + "," + chunk.z + ": " + reason, problem));
            return;
        }
        List<?> entities = (List<?>) call(made, "getEntities");
        Finished finished = new Finished(made, List.copyOf(entities));
        entities.clear(); // otherwise the level would take them in
        chunk.finished.complete(finished);
    }

    boolean poll() {
        Wanted chunk = shaped.poll();
        if (chunk != null) {
            if (!chunk.finished.isDone()) {
                finish(chunk);
            }
            letGo(chunk.shapes);
        }
        return (Boolean) call(chunks, "pollTask") || chunk != null;
    }

    /** Lets go of old chunks, and with them of everything around them. */
    void tick(boolean closing, boolean crowded) throws IOException {
        long now = System.nanoTime();
        int most = closing ? 0 : crowded ? Math.min(KEPT, Math.max(done.size() - LET_GO, 0)) : KEPT;
        for (Wanted chunk : List.copyOf(wanted.values())) {
            if (chunk.finished.isCompletedExceptionally()) {
                release(chunk);
            } else if (chunk.since == 0 && chunk.finished.isDone()) {
                chunk.since = now;
                done.add(chunk);
            }
        }
        boolean flowing = closing || leaving.size() + writes() < BACKLOG;
        while (flowing && (done.size() > most || !done.isEmpty() && now - done.peek().since > KEPT_FOR)) {
            release(done.remove());
        }
        BooleanSupplier always = () -> true;
        call(chunks, "tick", always, false);
        released.values().removeIf(chunk -> !isHeld(chunk.number));
        surroundings.forget(now);
        forgetPointsOfInterest();
    }

    /** The core finds them by itself, and the game would keep them until its end. */
    private void forgetPointsOfInterest() {
        Object interests = get(map, "poiManager");
        Class<?> storage = game("world.level.chunk.storage.SectionStorage");
        for (String name : List.of("dirtyChunks", "storage", "loadedChunks")) {
            call(Reflect.get(storage, interests, name), "clear");
        }
    }

    /** Reports whether the game works on a chunk. */
    boolean isBusy() {
        for (Wanted chunk : wanted.values()) {
            if (chunk.since == 0) {
                return true;
            }
        }
        return false;
    }

    /** Reports whether chunks are going to leave the memory without another request. */
    boolean willLetGo() {
        return !wanted.isEmpty();
    }

    /** Saves what is begun, in case that this process or the core ends without a farewell. */
    void keep() {
        Class<?> begun = game("world.level.chunk.ProtoChunk");
        Class<?> finished = game("world.level.chunk.ImposterProtoChunk");
        for (Object holder : List.copyOf(((Map<?, ?>) get(map, "visibleChunkMap")).values())) {
            Object chunk = call(holder, "getLatestChunk");
            if (begun.isInstance(chunk) && !finished.isInstance(chunk) && !ALONE.contains(call(chunk, "getPersistedStatus").toString())) {
                call(map, "save", chunk);
            }
        }
    }

    /** Counts the chunks in memory, whatever their state. */
    int size() {
        return (Integer) call(map, "size");
    }

    private int writes() {
        return (Integer) call(get(storage, "pendingWrites"), "size");
    }

    private boolean isHeld(Object number) {
        return ((Map<?, ?>) get(map, "updatingChunkMap")).containsKey(number) || ((Map<?, ?>) get(map, "pendingUnloads")).containsKey(number);
    }

    /** Reports whether the game has let go of all chunks. It saves one only when nobody works on it or its neighbours any more. */
    boolean isEmpty() {
        return size() == 0 && ((Map<?, ?>) get(map, "pendingUnloads")).isEmpty();
    }

    private void release(Wanted chunk) throws IOException {
        wanted.remove(key(chunk.x, chunk.z));
        surroundings.remove(chunk.x, chunk.z);
        if (!chunk.finished.isCompletedExceptionally()) {
            released.put(key(chunk.x, chunk.z), chunk);
            Object holder = call(map, "getUpdatingChunkIfPresent", chunk.number);
            call(call(holder, "getLatestChunk"), "tryMarkSaved"); // in our files it would come back without its entities
            if (!chunk.old && world.saved(chunk.x, chunk.z) < chunk.askedAt) {
                store(storage, chunk.position, chunk.finished.thenApplyAsync(form::unfinished, background)::join);
            } else if (own.saved(chunk.x, chunk.z) != 0) {
                remove(chunk.position);
            }
        }
        call(get(chunks, "ticketStorage"), "removeTicket", ticket, chunk.position);
    }

    private void remove(Object position) {
        stored.remove(key(x(position), z(position)));
        writer.execute(() -> Storage.own(storage, "store", position, (Supplier<?>) () -> null));
    }

    /** Removes chunks from our files that the core has saved since. It must run before the game opens them. */
    void sweep() throws IOException {
        for (Map.Entry<Path, List<Regions.Place>> file : own.all().entrySet()) {
            List<Regions.Place> saved = new ArrayList<>();
            for (Regions.Place place : file.getValue()) {
                if (world.saved(place.x(), place.z()) >= place.saved()) {
                    saved.add(place);
                }
            }
            if (saved.size() == file.getValue().size()) {
                Files.delete(file.getKey());
            } else {
                saved.forEach(place -> remove(position(place.x(), place.z())));
            }
        }
    }

    /** Waits until everything is on the disk. */
    void flush() {
        CompletableFuture.runAsync(() -> { }, writer).join();
        ((CompletableFuture<?>) call(storage, "synchronize", true)).join();
    }

    /** Runs after the level is closed, which closes the storage. */
    void close() {
        writer.shutdown();
    }

    @Override
    public CompletableFuture<Object> load(Object storage, Object position) {
        CompletableFuture<Object> last = leaving.get(key(x(position), z(position)));
        return (last != null ? last : existing(position)).thenCompose(tag -> tag == null
            ? Storage.own(storage, "loadAsync", position).thenApply(Dimension::reopened)
            : CompletableFuture.completedFuture(Optional.of(tag)));
    }

    /** Our files have held finished chunks once, whose entities are lost. */
    private static Object reopened(Object found) {
        ((Optional<?>) found).ifPresent(Fixers::reopen);
        return found;
    }

    @Override
    public CompletableFuture<Object> scan(Object storage, Object position, Object visitor) {
        CompletableFuture<Object> last = leaving.get(key(x(position), z(position)));
        return (last != null ? last : existing(position)).thenCompose(tag -> {
            if (tag == null) {
                return Storage.own(storage, "scanChunk", position, visitor);
            }
            call(tag, "acceptAsRoot", visitor);
            return CompletableFuture.completedFuture(null);
        });
    }

    /**
     * The storage of the game has one thread, which would wait here until the chunk is packed, and everybody who loads one with it. So it gets
     * the chunk when it is ready. New chunks that hold nothing of their neighbours yet come out the same again and are not kept.
     */
    @Override
    public CompletableFuture<Object> store(Object storage, Object position, Supplier<?> tag) {
        int x = x(position);
        int z = z(position);
        long key = key(x, z);
        boolean fresh = !stored.containsKey(key) && isNew(x, z);
        boolean bare = shaper != null && shaper.forget(key);
        Integer now = (int) (System.currentTimeMillis() / 1000);
        stored.put(key, now);
        CompletableFuture<Object> content = new CompletableFuture<>();
        leaving.put(key, content);
        return CompletableFuture.supplyAsync(() -> {
            try {
                Object packed = tag.get();
                if (Fixers.wasFinished(packed)) { // which the game writes after us and without the entities
                    content.complete(existing(position).join());
                    return CompletableFuture.<Object>completedFuture(null);
                }
                String status = Fixers.status(packed);
                Object kept = fresh && (ALONE.contains(status) || bare && status.equals(shaper.step.toString())) ? null : packed;
                content.complete(kept);
                if (kept == null) {
                    return CompletableFuture.<Object>completedFuture(null); // our files have nothing of it
                }
                return Storage.own(storage, "store", position, (Supplier<?>) () -> kept);
            } catch (Throwable e) {
                content.completeExceptionally(e);
                throw e;
            } finally {
                leaving.remove(key, content);
            }
        }, writer).thenCompose(written -> written).whenComplete((nothing, problem) -> later.execute(() -> stored.remove(key, now)));
    }

    private boolean isNew(int x, int z) {
        try {
            return world.saved(x, z) == 0 && own.saved(x, z) == 0;
        } catch (IOException e) {
            return false;
        }
    }

    private static int x(Object position) {
        return (Integer) get(position, "x");
    }

    private static int z(Object position) {
        return (Integer) get(position, "z");
    }

    /** Finds a chunk in the files of the world, or null when ours has a newer state of it or when it is new. */
    private CompletableFuture<Object> existing(Object position) {
        int x = x(position);
        int z = z(position);
        try {
            if (world.saved(x, z) == 0) {
                return CompletableFuture.completedFuture(null);
            }
        } catch (IOException e) {
            return CompletableFuture.failedFuture(e);
        }
        return CompletableFuture.supplyAsync(() -> {
            try {
                Integer last = stored.get(key(x, z));
                boolean newer = world.saved(x, z) >= (last != null ? last : own.saved(x, z));
                Object tag = world.read(x, z);
                if (tag == null || !newer && !Fixers.wasFinished(tag)) {
                    return null;
                }
                Fixers.place(tag, x, z);
                return tag;
            } catch (IOException e) {
                return null; // the game would begin the chunk anew as well, after a long report about the machine each time that it reads it
            }
        }, files);
    }
}
