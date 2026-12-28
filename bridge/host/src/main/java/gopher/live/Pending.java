package gopher.live;

import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicLong;
import java.util.function.LongConsumer;

/** Ops whose outcome comes later. */
public final class Pending {
    private final AtomicLong lastToken = new AtomicLong();
    private final Map<Long, CompletableFuture<Boolean>> open = new ConcurrentHashMap<>();

    /** Runs an op with a token. The future ends on the server thread, or here when the op fails at once. */
    public CompletableFuture<Boolean> start(LongConsumer op) {
        long token = lastToken.incrementAndGet();
        CompletableFuture<Boolean> outcome = new CompletableFuture<>();
        open.put(token, outcome);
        try {
            op.accept(token);
        } catch (RuntimeException e) {
            open.remove(token);
            outcome.completeExceptionally(e);
        }
        return outcome;
    }

    void done(long token, boolean ok) {
        CompletableFuture<Boolean> outcome = open.remove(token);
        if (outcome != null) {
            outcome.complete(ok);
        }
    }
}
