package gopher.live.player;

import com.destroystokyo.paper.profile.PlayerProfile;
import gopher.boot.HostContext;
import gopher.gen.ListEntry;
import gopher.live.Live;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import gopher.value.profile.Profiles;
import java.net.InetAddress;
import java.time.Duration;
import java.time.Instant;
import java.util.Date;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import org.bukkit.BanEntry;
import org.bukkit.BanList;

/** The banned players or addresses. The core keeps and saves them. */
@SuppressWarnings("unchecked")
public abstract class HostBanList<T> implements BanList<T> {
    static final String PLAYERS = "players";
    static final String ADDRESSES = "addresses";
    private static final String PLAYER_CLASS = "org.bukkit.craftbukkit.ban.CraftProfileBanList";
    private static final String ADDRESS_CLASS = "org.bukkit.craftbukkit.ban.CraftIpBanList";
    private static final String USUAL_SOURCE = "Server";
    private static final UUID NOBODY = new UUID(0, 0);

    private String name;

    public static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(PLAYER_CLASS).extending(HostBanList.class.getName())
                .implementing("org.bukkit.ban.ProfileBanList"));
        synthesizer.register(ClassSpec.named(ADDRESS_CLASS).extending(HostBanList.class.getName())
                .implementing("org.bukkit.ban.IpBanList"));
    }

    public static HostBanList<PlayerProfile> players() {
        return list(PLAYER_CLASS, PLAYERS);
    }

    public static HostBanList<InetAddress> addresses() {
        return list(ADDRESS_CLASS, ADDRESSES);
    }

    private static <T> HostBanList<T> list(String type, String name) {
        HostBanList<T> list = HostContext.current().synthesizer().create(type);
        list.name = name;
        return list;
    }

    /** What the core calls the target: the id of a player, or the name when nobody knows the id. */
    private static String targetOf(Object target) {
        return switch (target) {
            case InetAddress address -> address.getHostAddress();
            case org.bukkit.profile.PlayerProfile profile when profile.getUniqueId() != null ->
                    profile.getUniqueId().toString();
            case org.bukkit.profile.PlayerProfile profile -> profile.getName();
            default -> target.toString();
        };
    }

    private Entry find(String target) {
        for (ListEntry entry : Live.core().serverList(name)) {
            if (entry.target().equalsIgnoreCase(target) || entry.id().toString().equals(target)) {
                return new Entry(entry);
            }
        }
        return null;
    }

    private Entry add(String target, String reason, Date until, String source) {
        Live.core().serverBan(name, target, reason == null ? "" : reason, until == null ? 0 : until.getTime(),
                source == null ? USUAL_SOURCE : source);
        return find(target);
    }

    private static Date date(Instant until) {
        return until == null ? null : Date.from(until);
    }

    private static Date date(Duration length) {
        return length == null ? null : date(Instant.now().plus(length));
    }

    @Override
    public BanEntry<T> addBan(String target, String reason, Date until, String source) {
        return add(target, reason, until, source);
    }

    @Override
    public BanEntry<T> addBan(T target, String reason, Date until, String source) {
        return add(targetOf(target), reason, until, source);
    }

    @Override
    public BanEntry<T> addBan(T target, String reason, Instant until, String source) {
        return add(targetOf(target), reason, date(until), source);
    }

    @Override
    public BanEntry<T> addBan(T target, String reason, Duration length, String source) {
        return add(targetOf(target), reason, date(length), source);
    }

    @Override
    public BanEntry<T> getBanEntry(String target) {
        return find(target);
    }

    @Override
    public BanEntry<T> getBanEntry(T target) {
        return find(targetOf(target));
    }

    @Override
    public boolean isBanned(String target) {
        return find(target) != null;
    }

    @Override
    public boolean isBanned(T target) {
        return find(targetOf(target)) != null;
    }

    @Override
    public void pardon(String target) {
        Live.core().serverPardon(name, target);
    }

    @Override
    public void pardon(T target) {
        pardon(targetOf(target));
    }

    private Set<Entry> all() {
        Set<Entry> entries = new LinkedHashSet<>();
        List<ListEntry> stored = Live.core().serverList(name);
        stored.forEach(entry -> entries.add(new Entry(entry)));
        return entries;
    }

    @Override
    public Set<BanEntry<T>> getEntries() {
        return new LinkedHashSet<>(all());
    }

    @Override
    @SuppressWarnings("rawtypes")
    public Set<BanEntry> getBanEntries() {
        return new LinkedHashSet<>(all());
    }

    /** A copy that can be changed and saved. */
    private final class Entry implements BanEntry<T> {
        private final ListEntry stored;
        private Date created;
        private Date until;
        private String source;
        private String reason;

        Entry(ListEntry stored) {
            this.stored = stored;
            created = new Date(stored.since());
            until = stored.until() == 0 ? null : new Date(stored.until());
            source = stored.source();
            reason = stored.why();
        }

        @Override
        public String getTarget() {
            return stored.target();
        }

        @Override
        public T getBanTarget() {
            return (T) (name.equals(PLAYERS)
                    ? Profiles.of(stored.id().equals(NOBODY) ? null : stored.id(), stored.target())
                    : InetAddress.ofLiteral(stored.target()));
        }

        @Override
        public Date getCreated() {
            return (Date) created.clone();
        }

        @Override
        public void setCreated(Date created) {
            this.created = (Date) created.clone();
        }

        @Override
        public String getSource() {
            return source;
        }

        @Override
        public void setSource(String source) {
            this.source = source;
        }

        @Override
        public Date getExpiration() {
            return until == null ? null : (Date) until.clone();
        }

        @Override
        public void setExpiration(Date expiration) {
            until = expiration == null ? null : (Date) expiration.clone();
        }

        @Override
        public String getReason() {
            return reason;
        }

        @Override
        public void setReason(String reason) {
            this.reason = reason;
        }

        @Override
        public void save() {
            add(key(), reason, until, source);
        }

        @Override
        public void remove() {
            pardon(key());
        }

        private String key() {
            return stored.id().equals(NOBODY) ? stored.target() : stored.id().toString();
        }
    }
}
