package gopher.helper;

import java.io.IOException;
import java.util.concurrent.CompletableFuture;
import java.util.function.Function;

/** The terrain of a world, which starts with the first question and may end while nobody asks. */
final class Land {
    /** Null for a world that is not open. */
    final World world;
    private final CompletableFuture<Void> before;
    private Terrain terrain;
    private boolean closed;

    /** Another world may have to end before this one can start. */
    Land(World world, CompletableFuture<Void> before) {
        this.world = world;
        this.before = before;
    }

    synchronized <T> CompletableFuture<T> ask(Function<Terrain, CompletableFuture<T>> question) {
        if (world == null || closed) {
            return CompletableFuture.failedFuture(new IOException("the world is not open"));
        }
        if (terrain == null) {
            terrain = new Terrain(world, before, this::mayRest);
        } else if (terrain.isLeaving()) {
            terrain = new Terrain(world, terrain.closed(), this::mayRest);
        }
        return question.apply(terrain);
    }

    /** Lets the terrain end, unless somebody has just asked it for something. */
    private synchronized boolean mayRest(Terrain asking) {
        return asking == terrain && asking.leaveIfFree();
    }

    synchronized void leave() {
        closed = true;
        if (terrain != null) {
            terrain.leave();
        }
    }

    /** Has everything written that is only begun. */
    synchronized CompletableFuture<Void> close() {
        leave();
        return terrain == null ? before : terrain.closed();
    }
}
