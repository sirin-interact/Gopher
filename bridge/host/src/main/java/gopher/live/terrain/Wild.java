package gopher.live.terrain;

import gopher.gen.NewChunk;
import gopher.live.Live;
import gopher.live.world.HostWorld;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CompletionException;

/** The land of a world as the game makes it, for populators that look into chunks which are not in the world yet. */
final class Wild {
    private static final int KEPT = 256;

    /** What plugins change before the first populator looks. */
    @FunctionalInterface
    interface Finish {
        void work(Draft land, int x, int z);
    }

    private final HostWorld world;
    private final Finish finish;
    private final Map<Long, CompletableFuture<Draft>> lands = Terrain.kept(KEPT);

    Wild(HostWorld world, Finish finish) {
        this.world = world;
        this.finish = finish;
    }

    void keep(long place, Draft land) {
        synchronized (lands) {
            lands.putIfAbsent(place, CompletableFuture.completedFuture(land));
        }
    }

    /** Null unless the land is there. */
    Draft known(long place) {
        synchronized (lands) {
            CompletableFuture<Draft> land = lands.get(place);
            return land == null || land.isCompletedExceptionally() ? null : land.getNow(null);
        }
    }

    void forget() {
        synchronized (lands) {
            lands.clear();
        }
    }

    /** Asks the core once for all that nobody has asked for yet, and waits for the others. No populator runs for it, so it has an end. */
    List<Draft> at(List<Long> places) {
        List<CompletableFuture<Draft>> wanted = new ArrayList<>(places.size());
        Map<Long, CompletableFuture<Draft>> missing = new LinkedHashMap<>();
        synchronized (lands) {
            for (Long place : places) {
                CompletableFuture<Draft> land = lands.get(place);
                if (land == null) {
                    land = new CompletableFuture<>();
                    lands.put(place, land);
                    missing.put(place, land);
                }
                wanted.add(land);
            }
        }
        if (!missing.isEmpty()) {
            make(missing);
        }
        try {
            return wanted.stream().map(CompletableFuture::join).toList();
        } catch (CompletionException e) {
            throw new IllegalStateException("The land around a new chunk of " + world.getName() + " is not there", e.getCause());
        }
    }

    private void make(Map<Long, CompletableFuture<Draft>> missing) {
        Throwable problem = null;
        try {
            List<NewChunk> made = Live.core().worldRemake(world.id(), null,
                    missing.keySet().stream().mapToInt(Terrain::x).toArray(), missing.keySet().stream().mapToInt(Terrain::z).toArray());
            for (NewChunk chunk : made) {
                Draft land = new Draft(world.getMaxHeight() - world.getMinHeight(), 0);
                land.take(chunk, world.getMinHeight());
                finish.work(land, chunk.x(), chunk.z());
                missing.get(Terrain.place(chunk.x(), chunk.z())).complete(land);
            }
        } catch (RuntimeException | Error e) {
            problem = e;
        }
        for (Map.Entry<Long, CompletableFuture<Draft>> each : missing.entrySet()) {
            if (!each.getValue().isDone()) {
                synchronized (lands) {
                    lands.remove(each.getKey(), each.getValue());
                }
                each.getValue().completeExceptionally(problem == null ? new IllegalStateException("the core left it out") : problem);
            }
        }
    }
}
