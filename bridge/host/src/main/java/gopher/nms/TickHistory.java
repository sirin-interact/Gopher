package gopher.nms;

import java.util.Arrays;
import java.util.function.Supplier;

/** How long the ticks of the last minute took. The server itself only remembers the newest of them. */
final class TickHistory {
    static final int SECOND = 20;
    private static final int LENGTH = 60 * SECOND;

    private final Supplier<long[]> newest;
    private final int step;
    /** Oldest to newest, as in Bukkit.getTickTimes(). */
    private long[] older = new long[0];
    private int age;

    /** The supplier knows the times of that many ticks, oldest first. */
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

    /** The minute report lists durations in ascending order. */
    long[] sortedMinute() {
        long[] times = last(LENGTH);
        Arrays.sort(times);
        return times;
    }

    synchronized long[] last(int ticks) {
        long[] now = newest.get();
        if (ticks <= now.length || older.length == 0) {
            return Arrays.copyOfRange(now, Math.max(0, now.length - ticks), now.length);
        }
        int fresh = Math.min(age, now.length);
        if (fresh < now.length && now[now.length - 1 - fresh] != older[older.length - 1]) {
            fresh++; // the server has told about a tick that is not counted yet
        }
        int keep = Math.min(older.length, ticks - fresh);
        long[] all = new long[keep + fresh];
        System.arraycopy(older, older.length - keep, all, 0, keep);
        System.arraycopy(now, now.length - fresh, all, keep, fresh);
        return all;
    }
}
