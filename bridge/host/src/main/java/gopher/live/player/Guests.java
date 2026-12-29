package gopher.live.player;

import gopher.gen.Guest;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import net.kyori.adventure.resource.ResourcePackStatus;

/** Those whose client is still being configured, by the number that the core has for them. */
public final class Guests {
    private final Map<Integer, HostGuest.Configuration> here = new ConcurrentHashMap<>();

    /** Every event about somebody shows the same connection. */
    public HostGuest.Configuration meet(Guest guest) {
        return here.computeIfAbsent(guest.id(), id -> HostGuest.configuration(guest));
    }

    /** Null for somebody whom no plugin has met. */
    public HostGuest.Configuration find(int id) {
        return here.get(id);
    }

    public HostGuest.Configuration part(Guest guest, boolean joined) {
        HostGuest.Configuration connection = meet(guest);
        here.remove(guest.id());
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
