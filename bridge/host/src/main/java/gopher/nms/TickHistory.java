package gopher.nms;

import java.util.Arrays;
import java.util.function.Supplier;

/** How long the ticks of the last minute took. The server itself only remembers the newest of them. */
final class TickHistory {
    static final int SECOND = 20;
    private static final int LENGTH = 60 * SECOND;

    private final Supplier<long[]> newest;
    private final int step;
    /** The newest come first. */
    private long[] older = new long[0];
    private int age;

    /** The supplier knows the times of that many ticks, newest first. */
    TickHistory(Supplier<long[]> newest, int step) {
        this.newest = newest;
        this.step = step;
    }

    synchronized void tick() {
        if (++age == step) {
            older = last(LENGTH);
            age = 0;
        }
    }

    synchronized long[] last(int ticks) {
        long[] now = newest.get();
        int fresh = Math.min(age, now.length);
        if (older.length > 0 && fresh < now.length && now[fresh] != older[0]) {
            fresh++; // the server has told about a tick that is not counted yet
        }
        fresh = Math.min(fresh, ticks);
        long[] all = Arrays.copyOf(now, Math.min(fresh + older.length, ticks));
        System.arraycopy(older, 0, all, fresh, all.length - fresh);
        return all;
    }
}
