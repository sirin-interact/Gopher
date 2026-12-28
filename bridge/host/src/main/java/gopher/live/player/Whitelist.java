package gopher.live.player;

import gopher.gen.ListEntry;
import gopher.live.Live;
import java.util.LinkedHashSet;
import java.util.Set;
import java.util.UUID;
import org.bukkit.OfflinePlayer;

/** Who may join while the server is not open to everybody. */
public final class Whitelist {
    private static final String LIST = "whitelist";

    private Whitelist() {}

    static boolean contains(UUID player) {
        for (ListEntry entry : Live.core().serverList(LIST)) {
            if (entry.id().equals(player)) {
                return true;
            }
        }
        return false;
    }

    static void set(OfflinePlayer player, boolean allowed) {
        if (allowed) {
            Live.core().serverBan(LIST, player.getUniqueId().toString(), "", 0, "");
        } else {
            Live.core().serverPardon(LIST, player.getUniqueId().toString());
        }
    }

    public static Set<OfflinePlayer> all() {
        return players(LIST);
    }

    public static Set<OfflinePlayer> players(String list) {
        Set<OfflinePlayer> players = new LinkedHashSet<>();
        for (ListEntry entry : Live.core().serverList(list)) {
            HostPlayer online = Live.players().byUuid(entry.id());
            players.add(online == null ? Live.players().unknown(entry.id(), entry.target()) : online);
        }
        return players;
    }
}
