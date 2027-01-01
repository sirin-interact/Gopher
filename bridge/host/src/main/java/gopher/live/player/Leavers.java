package gopher.live.player;

import gopher.boot.HostContext;
import java.util.HashMap;
import java.util.Map;

/**
 * Players whom a handler has sent away. Up to 1.21.11 they are gone at once, but what they did goes on, and the game tells of it all the
 * same. Later versions let them finish first. Everything here belongs to the server thread.
 */
public final class Leavers {
    private static final String LAST = "1.21.11";

    private record Leaver(HostPlayer player, int depth) {}

    private final Map<Integer, Leaver> leavers = new HashMap<>();
    /** So many events are under way, each of them in a handler of the one before. */
    private int depth;

    public void eventBegins() {
        depth++;
    }

    public void eventEnds() {
        depth--;
    }

    public void tickBegins() {
        leavers.clear();
    }

    /** Whoever leaves outside of events does nothing any more. */
    public void left(HostPlayer player) {
        if (depth > 0 && HostContext.current().version().minecraft().equals(LAST)) {
            leavers.put(player.getEntityId(), new Leaver(player, depth));
        }
    }

    /** The player with this number whom an event may still be about, or null. Nobody hears of how he is taken out of the world. */
    public HostPlayer byId(int id) {
        if (leavers.isEmpty()) {
            return null;
        }
        Leaver leaver = leavers.get(id);
        return leaver == null || depth > leaver.depth ? null : leaver.player;
    }

    public boolean isEmpty() {
        return leavers.isEmpty();
    }
}
