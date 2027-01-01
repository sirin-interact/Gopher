package gopher.live.player;

import gopher.boot.HostContext;
import gopher.boot.HostSender;
import gopher.gen.AttrState;
import gopher.gen.EntityInfo;
import gopher.gen.Loc;
import gopher.gen.PlayerAttribute;
import gopher.gen.PlayerInfo;
import gopher.gen.PlayerNumbers;
import gopher.gen.Profile;
import gopher.gen.Vec;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.entity.BeingTraits;
import gopher.live.entity.NewerBeing;
import gopher.live.world.HostWorld;
import gopher.live.world.Places;
import gopher.nms.Internals;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CopyOnWriteArrayList;
import org.bukkit.OfflinePlayer;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Player;
import org.bukkit.permissions.PermissibleBase;

/** The players who are online, and those who have been. */
public final class Players {
    static final String HUMAN = "org.bukkit.craftbukkit.entity.CraftHumanEntity";
    static final String PLAYER = "org.bukkit.craftbukkit.entity.CraftPlayer";
    static final String OFFLINE = "org.bukkit.craftbukkit.CraftOfflinePlayer";

    private static final int MANY_GUESTS = 512;
    private static final int LONG_WAIT = 20 * 60 * 5;

    private record Guest(HostPlayer player, int since) {}

    private final Map<Integer, HostPlayer> online = new ConcurrentHashMap<>();
    private final Map<UUID, HostPlayer> byUuid = new ConcurrentHashMap<>();
    /** The core does not say when somebody gives up between the login and the world. */
    private final Map<UUID, Guest> waiting = new ConcurrentHashMap<>();
    private final Map<String, HostPlayer> byName = new ConcurrentHashMap<>();
    private final Map<String, String> spellings = new ConcurrentHashMap<>();
    /** A retained view stays live, while each traversal sees one join order. */
    private final List<Player> order = new CopyOnWriteArrayList<>();
    private final Collection<Player> view = Collections.unmodifiableCollection(order);
    private final PlayerReads<PlayerNumbers> numbers = new PlayerReads<>(ids -> Live.core().serverPlayerNumbers(ids));
    private final PlayerReads<Loc> places = new PlayerReads<>(ids -> Live.core().serverPlayerPlaces(ids));
    private final PlayerReads<byte[]> data = new PlayerReads<>(ids -> Live.core().serverPlayerData(ids));
    private final Map<Integer, PlayerReads<PlayerAttribute>> attributes = new HashMap<>();

    /** Permission plugins look for the field perm in the class of humans. */
    public static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(HUMAN).extending(HostPlayer.class.getName())
                .traits(NewerPlayer.class.getName(), Shown.class.getName(), Clients.class.getName(),
                        RarePlayer.class.getName(), BeingTraits.OfLiving.class.getName(),
                        BeingTraits.OfAll.class.getName(), NewerBeing.class.getName())
                .field(HostSender.PERMISSION_FIELD, PermissibleBase.class.getName()).open());
        synthesizer.register(ClassSpec.named(PLAYER).extending(HUMAN).implementing(Player.class.getName()).traits(HostPlayer.Traits.class.getName()));
        synthesizer.register(ClassSpec.named(OFFLINE).extending(HostOfflinePlayer.class.getName())
                .traits(OfflineStatistics.class.getName()));
        synthesizer.register(ClassSpec.named(HostConnection.CLASS).extending(HostConnection.class.getName())
                .traits(NewerConnections.OfPlayer.class.getName()));
        synthesizer.register(ClassSpec.named(HostGuest.LOGIN).extending(HostGuest.Login.class.getName()));
        synthesizer.register(ClassSpec.named(HostGuest.CONFIGURATION).extending(HostGuest.Configuration.class.getName())
                .traits(NewerConnections.OfGuest.class.getName()));
    }

    private static HostPlayer create(PlayerInfo info) {
        HostPlayer player = HostContext.current().synthesizer().create(PLAYER);
        player.describe(info);
        player.field$perm(new PermissibleBase(player));
        return player;
    }

    /** A player who logs in has no entity yet. Until he joins, his object only shows what is known of him. */
    public HostPlayer login(PlayerInfo info) {
        HostPlayer player = create(info);
        player.waitAt(Live.worlds().all().getFirst().getSpawnLocation());
        int now = Live.tick();
        if (waiting.size() >= MANY_GUESTS) {
            waiting.values().removeIf(guest -> now - guest.since > LONG_WAIT);
        }
        waiting.put(player.getUniqueId(), new Guest(player, now));
        return player;
    }

    /** Those who were let in and are not in the world. */
    public int guests() {
        return waiting.size();
    }

    /** Fills the object that a plugin has made for somebody who is away. The core knows nothing of him. */
    public void describeAbsent(HostPlayer player, int number, UUID id, String name) {
        Loc place = Places.toWire(Live.worlds().all().getFirst().getSpawnLocation());
        player.describe(new PlayerInfo(new EntityInfo(number, id, Registries.ENTITIES.of(EntityType.PLAYER), place, new Vec(0, 0, 0), 0, null),
                name, new Profile(id, name, List.of()), "en_us", 0, "", 0, 0));
        player.field$perm(new PermissibleBase(player));
        player.standIn(Live.worlds().all().getFirst().getSpawnLocation());
    }

    public void refused(HostPlayer player) {
        waiting.computeIfPresent(player.getUniqueId(), (id, guest) -> guest.player == player ? null : guest);
        HostPlayer online = byUuid.get(player.getUniqueId());
        if (online != null) {
            online.field$perm().recalculatePermissions(); // the other one has taken over his subscriptions
        }
    }

    /** The object is the one of the login, because permission plugins have changed it. */
    public HostPlayer joined(PlayerInfo info) {
        Guest guest = waiting.remove(info.base().uuid());
        HostPlayer player = guest == null ? create(info) : guest.player.arrive(info);
        // A delayed quit must not evict the new player with the same UUID.
        HostPlayer previous = byUuid.get(player.getUniqueId());
        if (previous != null) {
            gone(previous.getEntityId());
            player.field$perm().recalculatePermissions();
        }
        byUuid.put(player.getUniqueId(), player);
        Internals.arriving(player);
        Live.entities().replace(player);
        online.put(player.getEntityId(), player);
        String name = player.getName();
        String key = name.toLowerCase(Locale.ROOT);
        byName.put(key, player);
        spellings.put(name, key);
        player.listedBy = this;
        order.add(player);
        membersChanged();
        roster = null;
        Live.entities().hideUnseenFrom(player);
        return player;
    }

    /** An entity turned out to be a player whom nobody has announced yet. Null when he has left since. */
    public HostPlayer late(EntityInfo info) {
        for (PlayerInfo player : Live.core().serverOnline()) {
            if (player.base().id() == info.id()) {
                return create(player);
            }
        }
        return null;
    }

    public void gone(int id) {
        HostPlayer player = online.remove(id);
        if (player != null) {
            player.listedBy = null;
            order.removeIf(member -> member == player);
            membersChanged();
            roster = null;
            byUuid.remove(player.getUniqueId(), player);
            byName.remove(player.getName().toLowerCase(Locale.ROOT), player);
            spellings.remove(player.getName());
            Internals.left(player);
            player.field$perm().clearPermissions();
            Guest next = waiting.get(player.getUniqueId());
            if (next != null) {
                next.player.field$perm().recalculatePermissions(); // both are the same subscriber
            }
        }
    }

    /** Somebody is still online but in no world any more, which the core knows. */
    public void leavesWorld() {
        roster = null;
    }

    private void membersChanged() {
        numbers.changed();
        places.changed();
        data.changed();
        attributes.clear();
    }

    PlayerNumbers numbers(HostPlayer player) {
        PlayerNumbers row = numbers.of(player, order);
        return row != null && row.id() == player.getEntityId() ? row : null;
    }

    AttrState attribute(HostPlayer player, int number) {
        PlayerReads<PlayerAttribute> reads = attributes.computeIfAbsent(number,
                key -> new PlayerReads<>(ids -> Live.core().serverPlayerAttributes(ids, key)));
        PlayerAttribute row = reads.of(player, order);
        return row != null && row.id() == player.getEntityId() ? row.state() : null;
    }

    Loc place(HostPlayer player) {
        return places.of(player, order);
    }

    byte[] persistentBytes(HostPlayer player) {
        return data.of(player, order);
    }

    public Collection<Player> online() {
        return view;
    }

    /** Is this the current connection, even if an earlier one used the same UUID? */
    public boolean isCurrent(Player player) {
        return player instanceof HostPlayer host ? host.listedBy == this : player.isOnline();
    }

    public HostPlayer byUuid(UUID id) {
        return byUuid.get(id);
    }

    /** The player with exactly this name, whatever the case. */
    public Player byName(String name) {
        // Cache the folded name only. A newer login can own the same name with another spelling.
        String key = spellings.get(name);
        return byName.get(key == null ? name.toLowerCase(Locale.ROOT) : key);
    }

    /** The player whose name starts like this and goes on for the fewest letters. */
    public Player byStart(String start) {
        Player exact = byName(start);
        if (exact != null) {
            return exact;
        }
        Player best = null;
        for (Player player : order) {
            if (player.getName().regionMatches(true, 0, start, 0, start.length())
                    && (best == null || player.getName().length() < best.getName().length())) {
                best = player;
            }
        }
        return best;
    }

    private static final class Members {
        final int[] ids;
        List<Player> players;

        Members(int[] ids) {
            this.ids = ids;
        }
    }

    /** Only the server thread reads these lists. A local join or quit discards all of them. */
    private record Roster(long revision, Map<Integer, Members> worlds) {}

    private volatile Roster roster;

    private Members members(HostWorld world) {
        if (!Live.onServerThread()) {
            return null;
        }
        long revision = Live.region().rosterRevision();
        int id = world.id();
        if (revision == 0 || Live.worlds().byId(id) != world) {
            return null;
        }
        Roster current = roster;
        if (current == null || current.revision != revision) {
            roster = current = new Roster(revision, new HashMap<>());
        }
        Members known = current.worlds.get(id);
        if (known == null) {
            // Use the core's order, including a transfer during another call.
            known = new Members(Live.core().worldPlayers(id));
            if (known.ids.length != 0 && roster == current && revision == Live.region().rosterRevision()) {
                current.worlds.put(id, known);
            }
        }
        return known;
    }

    /** Nobody is in a world that has been closed. */
    public int count(HostWorld world) {
        if (!world.isOpen()) {
            return 0;
        }
        Members known = members(world);
        return known == null ? Live.core().worldPlayers(world.id()).length : known.ids.length;
    }

    public List<Player> in(HostWorld world) {
        if (!world.isOpen()) {
            return new ArrayList<>();
        }
        Members known = members(world);
        if (known == null) {
            return of(Live.core().worldPlayers(world.id()));
        }
        if (known.players == null) {
            List<Player> players = new ArrayList<>(known.ids.length);
            for (int id : known.ids) {
                Player player = online.get(id);
                if (player == null) {
                    return of(known.ids);
                }
                players.add(player);
            }
            known.players = players;
        }
        return new ArrayList<>(known.players);
    }

    public List<Player> of(int[] ids) {
        List<Player> players = new ArrayList<>(ids.length);
        for (int id : ids) {
            Player player = online.get(id);
            if (player != null) { // the core has everybody a moment before they join
                players.add(player);
            }
        }
        return players;
    }

    public OfflinePlayer offline(UUID id) {
        HostPlayer player = byUuid(id);
        return player == null ? offline(id, null) : player;
    }

    private static OfflinePlayer offline(UUID id, String name) {
        HostOfflinePlayer player = HostContext.current().synthesizer().create(OFFLINE);
        player.describe(id, name);
        return player;
    }

    /** A player whom this server knows, or null. */
    public OfflinePlayer cached(String name) {
        Player player = byName(name);
        if (player != null) {
            return player;
        }
        Profile known = Live.core().serverOfflineByName(name);
        return known == null ? null : offline(known.id(), known.name());
    }

    public OfflinePlayer unknown(UUID id, String name) {
        return offline(id, name);
    }

    public OfflinePlayer[] all() {
        List<OfflinePlayer> all = new ArrayList<>();
        for (Profile known : Live.core().serverKnown()) {
            HostPlayer player = byUuid(known.id());
            all.add(player == null ? offline(known.id(), known.name()) : player);
        }
        return all.toArray(OfflinePlayer[]::new);
    }
}
