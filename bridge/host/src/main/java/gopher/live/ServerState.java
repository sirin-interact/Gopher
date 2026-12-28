package gopher.live;

import gopher.gen.OpException;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;

/** Settings and counters of the core, as they are at this moment. */
final class ServerState {
    private ServerState() {}

    private static Compound now() {
        return (Compound) NbtReader.network(Live.core().serverState());
    }

    static boolean flag(String name) {
        return now().flag(name, false);
    }

    static int number(String name) {
        return now().integer(name, 0);
    }

    static String text(String name) {
        String text = now().string(name);
        return text == null ? "" : text;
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
        return now().get("tickTimes") instanceof long[] times ? times : new long[0];
    }
}
