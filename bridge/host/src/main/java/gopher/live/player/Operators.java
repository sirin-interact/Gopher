package gopher.live.player;

import gopher.gen.ListEntry;
import gopher.live.Live;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;

/** Who is an operator. Every permission check asks for it, so the list is kept here and the core reports changes. */
public final class Operators {
    private static final String LIST = "ops";

    private final Set<UUID> members = ConcurrentHashMap.newKeySet();

    public void load() {
        for (ListEntry entry : Live.core().serverList(LIST)) {
            members.add(entry.id());
        }
    }

    public Set<UUID> all() {
        return Set.copyOf(members);
    }

    public boolean isEmpty() {
        return members.isEmpty();
    }

    public boolean contains(UUID player) {
        return members.contains(player);
    }

    /** Asks the core for the change. It reports back what has happened. */
    void set(UUID player, boolean on) {
        if (contains(player) != on) {
            Live.core().serverOp(player, on);
            changed(player, on);
        }
    }

    public void changed(UUID player, boolean on) {
        if (on ? members.add(player) : members.remove(player)) {
            HostPlayer online = Live.players().byUuid(player);
            if (online != null) {
                online.recalculatePermissions();
                online.updateCommands();
            }
        }
    }
}
