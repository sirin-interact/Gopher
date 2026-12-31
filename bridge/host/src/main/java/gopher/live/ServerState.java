package gopher.live;

import gopher.gen.OpException;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;

/** Settings and counters of the core, as they are when somebody asks. */
final class ServerState {
    private ServerState() {}

    private static Object now(String name) {
        return NbtReader.network(Live.core().serverGet(name));
    }

    static boolean flag(String name) {
        return number(name) != 0;
    }

    static int number(String name) {
        return now(name) instanceof Number number ? number.intValue() : 0;
    }

    static String text(String name) {
        return now(name) instanceof String text ? text : "";
    }

    static void set(String name, Object value) {
        try {
            Live.core().serverSet(name, NbtWriter.network(value));
        } catch (OpException e) {
            Live.requireRefusal(e);
        }
    }

    /** How long the last ticks took, in nanoseconds. */
    static long[] tickTimes() {
        return now("tickTimes") instanceof long[] times ? times : new long[0];
    }
}
