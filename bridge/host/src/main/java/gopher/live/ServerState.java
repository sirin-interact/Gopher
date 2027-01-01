package gopher.live;

import gopher.gen.OpException;
import gopher.gen.ServerSettings;
import gopher.live.world.HostWorld;
import gopher.live.world.Worlds;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import org.bukkit.World;

/** The server thread can reuse a reply until the core may have changed. */
final class ServerState {
    private static final String RESPAWN_WORLD = "respawnWorld";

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

    private static int number(String name) {
        return NbtReader.network(Live.core().serverGet(name)) instanceof Number number ? number.intValue() : 0;
    }

    /** It changes within a tick, so it is asked for each time. */
    static boolean ticking() {
        return number("ticking") != 0;
    }

    static HostWorld respawnWorld() {
        return Live.worlds().byId(number(RESPAWN_WORLD));
    }

    static void respawnWorld(World world) {
        set(RESPAWN_WORLD, Worlds.idOf(world));
    }

    /** How long the last ticks took, in nanoseconds. */
    static long[] tickTimes() {
        return NbtReader.network(Live.core().serverGet("tickTimes")) instanceof long[] times ? times : new long[0];
    }
}
