package gopher.live.player;

import gopher.gen.Guest;
import java.util.LinkedHashSet;
import java.util.Map;
import java.util.SequencedSet;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import net.kyori.adventure.resource.ResourcePackStatus;

/** Those whose client is still being configured, by the number that the core has for them. */
public final class Guests {
    private static final int LONG_GONE = 8192;

    private final Map<Integer, HostGuest.Configuration> here = new ConcurrentHashMap<>();
    /** Events that run on other threads may come later than the news that somebody has left. */
    private final SequencedSet<Integer> gone = new LinkedHashSet<>();

    /** Every event about somebody shows the same connection. Null for somebody who has left already. */
    public synchronized HostGuest.Configuration meet(Guest guest) {
        return gone.contains(guest.id()) ? null : here.computeIfAbsent(guest.id(), id -> HostGuest.configuration(guest));
    }

    /** Null for somebody whom no plugin has met. */
    public HostGuest.Configuration find(int id) {
        return here.get(id);
    }

    public HostGuest.Configuration part(Guest guest, boolean joined) {
        HostGuest.Configuration connection;
        synchronized (this) {
            connection = here.remove(guest.id());
            gone.add(guest.id());
            if (gone.size() > LONG_GONE) {
                gone.removeFirst();
            }
        }
        if (connection == null) {
            connection = HostGuest.configuration(guest);
        }
        connection.over(joined);
        return connection;
    }

    public void unpacked(int id, UUID pack, ResourcePackStatus status) {
        HostGuest.Configuration connection = here.get(id);
        if (connection != null) {
            connection.unpacked(pack, status);
        }
    }
}
