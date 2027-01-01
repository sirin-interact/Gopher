package gopher.live.entity;

import gopher.gen.AttrState;
import gopher.gen.EntityInfo;
import gopher.gen.Num;
import gopher.live.Live;
import java.util.HashMap;
import java.util.Map;
import java.util.Optional;

/**
 * What a thread has read of an entity just now. Plugins that look at thousands of entities ask for the same things again and again.
 * Threads beside the server cannot tell a new answer from one that is a moment old, so theirs last for a tick. Those of the server
 * thread last until something can have changed.
 */
final class Glance {
    private static final long LONGEST = 50_000_000;
    private static final int KINDS_OF_NUMBERS = Num.values().length;

    private final int tick = Live.tick();
    private final long end = Live.onServerThread() ? 0 : System.nanoTime() + LONGEST;
    private final Map<Integer, Optional<AttrState>> attributes = new HashMap<>(0);
    private double[] numbers;
    private long known;
    private EntityInfo info;
    private byte[] effects;
    private long moment;

    boolean isOver() {
        return tick != Live.tick() || System.nanoTime() - end > 0;
    }

    /** Forgets everything unless it is still the same moment. */
    synchronized void begin(long now) {
        if (now == 0 || now != moment) {
            moment = now;
            known = 0;
            info = null;
            effects = null;
            attributes.clear();
        }
    }

    synchronized EntityInfo info() {
        return info;
    }

    synchronized void info(EntityInfo now) {
        info = now;
    }

    /** Null when they are not known. */
    synchronized byte[] effects() {
        return effects;
    }

    synchronized void effects(byte[] now) {
        effects = now;
    }

    /** NaN when it is not known. */
    synchronized double number(Num what) {
        return (known & 1L << what.ordinal()) == 0 ? Double.NaN : numbers[what.ordinal()];
    }

    synchronized void number(Num what, double now) {
        if (numbers == null) {
            numbers = new double[KINDS_OF_NUMBERS];
        }
        numbers[what.ordinal()] = now;
        known |= 1L << what.ordinal();
    }

    /** Null when it is not known. */
    synchronized Optional<AttrState> attribute(int number) {
        return attributes.get(number);
    }

    synchronized void attribute(int number, Optional<AttrState> now) {
        attributes.put(number, now);
    }
}
