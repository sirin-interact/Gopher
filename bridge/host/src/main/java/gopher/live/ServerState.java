package gopher.live;

import gopher.gen.OpException;
import gopher.gen.ServerSettings;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;

/** The server thread can reuse a reply until the core may have changed. */
final class ServerState {
    private long moment;
    private ServerSettings settings;

    static ServerSettings settings() {
        if (!Live.onServerThread()) {
            return Live.core().serverSettings();
        }
        ServerState state = Live.current().serverState;
        long now = Live.core().moment();
        if (now != 0 && now == state.moment) {
            return state.settings;
        }
        ServerSettings answer = Live.core().serverSettings();
        if (now != 0 && now == Live.core().lastMoment()) {
            state.moment = now;
            state.settings = answer;
        }
        return answer;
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
        return NbtReader.network(Live.core().serverGet("tickTimes")) instanceof long[] times ? times : new long[0];
    }
}
