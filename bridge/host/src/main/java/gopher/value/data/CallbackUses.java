package gopher.value.data;

import java.time.Duration;
import net.kyori.adventure.text.event.ClickCallback;

/** How long and how often players may still run the code of a plugin behind a click. */
public final class CallbackUses {
    private static final Duration LONGEST_LIFETIME = Duration.ofDays(365);

    private final long expires;
    private int left;

    public CallbackUses(ClickCallback.Options options) {
        Duration lifetime = options.lifetime();
        expires = System.nanoTime() + (lifetime.compareTo(LONGEST_LIFETIME) > 0 ? LONGEST_LIFETIME : lifetime).toNanos();
        left = options.uses();
    }

    public boolean expired() {
        return System.nanoTime() - expires >= 0;
    }

    /** Counts one more. Returns false when it is one too many. */
    public synchronized boolean use() {
        return left == ClickCallback.UNLIMITED_USES || left > 0 && left-- > 0;
    }

    public synchronized boolean usedUp() {
        return left == 0;
    }
}
