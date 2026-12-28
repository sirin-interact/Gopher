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
import java.io.IOException;
import java.io.UncheckedIOException;
import java.nio.file.Path;
import java.util.ArrayDeque;
import java.util.Deque;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.Executor;
import java.util.concurrent.TimeUnit;
import java.util.function.BooleanSupplier;
import java.util.function.Supplier;

/**
 * Finishes chunks of one dimension with the chunk map of the game. Its methods belong to the thread that runs the levels, unless they say otherwise.
 *
 * <p>Chunks around the finished ones are only begun and hold parts of trees and other features that cross the border. They are kept in files of
 * our own, because the core owns those of the world, and must be found again when the world grows there.
 */
final class Dimension implements Source {
    private static final int KEPT = 256;
    private static final long KEPT_FOR = TimeUnit.SECONDS.toNanos(60);
    private static final String REGION = "region";

    /** A chunk that somebody has asked for. It stays for a while, since its neighbours usually follow. */
    private static final class Wanted {
        final int x;
        final int z;
        final Object position;
        final CompletableFuture<Finished> finished = new CompletableFuture<>();
        final long askedAt = System.currentTimeMillis() / 1000;
        boolean old;
        long since;

        Wanted(int x, int z, Object position) {
            this.x = x;
            this.z = z;
            this.position = position;
        }
    }

    final ChunkForm form;
    private final Object chunks;
    private final Object map;
    private final Object storage;
    private final Object ticket;
    private final Object lastStep;
    private final Object firstShared; // step from which on a chunk may hold something of its neighbours
    private final Executor files;
    private final Regions world;
    private final Regions own;
    private final Map<Long, Integer> stored = new ConcurrentHashMap<>();
    private final Map<Long, Wanted> wanted = new HashMap<>();
    private final Deque<Wanted> done = new ArrayDeque<>();

    Dimension(Object level, Object registries, Object access, Path folder) {
        form = new ChunkForm(level, registries);
        chunks = call(level, "getChunkSource");
        map = get(chunks, "chunkMap");
        files = (Executor) callStatic(game("util.Util"), "ioPool");
        Class<?> status = game("world.level.chunk.status.ChunkStatus");
        lastStep = getStatic(status, "SPAWN");
        firstShared = getStatic(status, Reflect.hasField(status, "CARVERS") ? "CARVERS" : "TERRAIN");
        Class<?> kind = game("server.level.TicketType");
        ticket = construct(game("server.level.Ticket"), construct(kind, getStatic(kind, "NO_TIMEOUT"), getStatic(kind, "FLAG_LOADING")),
            callStatic(game("server.level.ChunkLevel"), "byStatus", lastStep));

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

    private static Object position(int x, int z) {
        return construct(game("world.level.ChunkPos"), x, z);
    }

    /** An old chunk was finished in an earlier version, so the files of the world have it already. */
    CompletableFuture<Finished> request(int x, int z, boolean old) {
        Wanted known = wanted.get(key(x, z));
        if (known != null) {
            return known.finished;
        }
        Wanted chunk = new Wanted(x, z, position(x, z));
        chunk.old = old;
        wanted.put(key(x, z), chunk);
        call(chunks, "addTicket", ticket, chunk.position);
        ((CompletableFuture<?>) call(chunks, "getChunkFutureMainThread", x, z, lastStep, true)).whenComplete((result, problem) -> finish(chunk, result, problem));
        return chunk.finished;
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
        return (Boolean) call(chunks, "pollTask");
    }

    /** Lets go of chunks, and with them of everything around them. */
    void tick(boolean closing) throws IOException {
        long now = System.nanoTime();
        for (Wanted chunk : List.copyOf(wanted.values())) {
            if (chunk.finished.isCompletedExceptionally()) {
                release(chunk);
            } else if (chunk.since == 0 && chunk.finished.isDone()) {
                chunk.since = now;
                done.add(chunk);
            }
        }
        while (!done.isEmpty() && (closing || done.size() > KEPT || now - done.peek().since > KEPT_FOR)) {
            release(done.remove());
        }
        BooleanSupplier always = () -> true;
        call(chunks, "tick", always, false);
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

    /** Saves what is begun, in case that this process or the core ends without a farewell. */
    void keep() {
        Class<?> begun = game("world.level.chunk.ProtoChunk");
        Class<?> finished = game("world.level.chunk.ImposterProtoChunk");
        for (Object holder : List.copyOf(((Map<?, ?>) get(map, "visibleChunkMap")).values())) {
            Object chunk = call(holder, "getLatestChunk");
            if (begun.isInstance(chunk) && !finished.isInstance(chunk) && !(Boolean) call(call(chunk, "getPersistedStatus"), "isBefore", firstShared)) {
                call(map, "save", chunk);
            }
        }
    }

    boolean isEmpty() {
        return (Integer) call(map, "size") == 0;
    }

    private void release(Wanted chunk) throws IOException {
        wanted.remove(key(chunk.x, chunk.z));
        if (!chunk.finished.isCompletedExceptionally()) {
            Object holder = call(map, "getUpdatingChunkIfPresent", call(chunk.position, Reflect.has(chunk.position.getClass(), "pack", 0) ? "pack" : "toLong"));
            call(call(holder, "getLatestChunk"), "tryMarkSaved"); // in our files it would come back without its entities
            if (!chunk.old && world.saved(chunk.x, chunk.z) < chunk.askedAt) {
                Finished finished = chunk.finished.join();
                store(storage, chunk.position, () -> form.unfinished(finished));
            } else if (own.saved(chunk.x, chunk.z) != 0) {
                remove(chunk.position);
            }
        }
        call(get(chunks, "ticketStorage"), "removeTicket", ticket, chunk.position);
    }

    private void remove(Object position) {
        stored.remove(key(x(position), z(position)));
        Storage.own(storage, "store", position, (Supplier<?>) () -> null);
    }

    /** Removes chunks from our files that the core has saved since. */
    void sweep() throws IOException {
        for (Regions.Place place : own.all()) {
            if (world.saved(place.x(), place.z()) >= place.saved()) {
                remove(position(place.x(), place.z()));
            }
        }
    }

    CompletableFuture<?> flush() {
        return (CompletableFuture<?>) call(storage, "synchronize", true);
    }

    @Override
    public CompletableFuture<Object> load(Object storage, Object position) {
        return existing(position).thenCompose(tag -> tag == null ? Storage.own(storage, "loadAsync", position) : CompletableFuture.completedFuture(Optional.of(tag)));
    }

    @Override
    public CompletableFuture<Object> scan(Object storage, Object position, Object visitor) {
        return existing(position).thenCompose(tag -> {
            if (tag == null) {
                return Storage.own(storage, "scanChunk", position, visitor);
            }
            call(tag, "acceptAsRoot", visitor);
            return CompletableFuture.completedFuture(null);
        });
    }

    @Override
    public CompletableFuture<Object> store(Object storage, Object position, Supplier<?> tag) {
        stored.put(key(x(position), z(position)), (int) (System.currentTimeMillis() / 1000));
        return Storage.own(storage, "store", position, tag);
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
                return tag != null && (newer || Fixers.wasFinished(tag)) ? tag : null;
            } catch (IOException e) {
                throw new UncheckedIOException(e);
            }
        }, files);
    }
}
