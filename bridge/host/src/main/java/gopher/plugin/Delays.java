package gopher.plugin;

import java.util.HashMap;
import java.util.Map;
import java.util.concurrent.TimeUnit;

/** Notices plugins that hold up the server again and again, because nobody measures at the moment when it happens. */
final class Delays {
    /** A whole tick. */
    static final long LIMIT = TimeUnit.MILLISECONDS.toNanos(50);
    /** Once is no matter. Java is slow with everything that it does for the first time. */
    static final int TIMES = 3;
    static final long SPAN = TimeUnit.MINUTES.toNanos(10);

    /** Hears of the same work at most once in every span. */
    @FunctionalInterface
    interface Listener {
        void heldUp(Ledger.Work work, int times, long within, long longest);
    }

    private static final class Delay {
        private long since;
        private int times;
        private long longest;
    }

    private final Listener listener;
    private final Map<Ledger.Work, Delay> known = new HashMap<>();

    Delays(Listener listener) {
        this.listener = listener;
    }

    /** Takes the time that a plugin needed for some work, without what others did in between. */
    void add(int plugin, Object work, long nanos, long now) {
        if (nanos < LIMIT || plugin == Activity.NOBODY || Ledger.LIFE.equals(work)) {
            return;
        }
        Ledger.Work key = new Ledger.Work(plugin, Ledger.nameOf(work));
        Delay delay = known.computeIfAbsent(key, ignored -> new Delay());
        if (delay.times == 0 || now - delay.since > SPAN) {
            delay.since = now - nanos;
            delay.times = 0;
            delay.longest = 0;
        }
        delay.times++;
        delay.longest = Math.max(delay.longest, nanos);
        if (delay.times == TIMES) {
            listener.heldUp(key, delay.times, now - delay.since, delay.longest);
        }
    }
}
