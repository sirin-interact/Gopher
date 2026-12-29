package gopher.live.player;

import gopher.live.Live;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.NamespacedKey;

/** What clients keep for servers, by the number of the player or guest. */
public final class Cookies {
    private static final int MOST_BYTES = 5120;

    private final Map<Integer, Map<String, CompletableFuture<byte[]>>> asked = new ConcurrentHashMap<>();

    void store(int who, NamespacedKey key, byte[] value) {
        if (value.length > MOST_BYTES) {
            throw new IllegalArgumentException("a cookie has at most " + MOST_BYTES + " bytes, not " + value.length);
        }
        Live.core().whoStoreCookie(who, key.toString(), value);
    }

    /** Whoever asks for the same cookie before the answer has come gets the same one. */
    CompletableFuture<byte[]> ask(int who, NamespacedKey key) {
        CompletableFuture<byte[]> mine = new CompletableFuture<>();
        CompletableFuture<byte[]> earlier = asked.computeIfAbsent(who, id -> new ConcurrentHashMap<>()).putIfAbsent(key.toString(), mine);
        if (earlier != null) {
            return earlier.copy();
        }
        Live.core().whoAskCookie(who, key.toString());
        return mine.copy();
    }

    /** The value is null when the client has none. */
    public void answered(int who, String key, byte[] value) {
        Map<String, CompletableFuture<byte[]>> waiting = asked.get(who);
        CompletableFuture<byte[]> future = waiting == null ? null : waiting.remove(key);
        if (future != null) {
            future.complete(value);
        }
    }

    /** Nobody has to wait for somebody who is gone. */
    void forget(int who) {
        Map<String, CompletableFuture<byte[]>> waiting = asked.remove(who);
        if (waiting != null) {
            waiting.values().forEach(future -> future.complete(null));
        }
    }
}
