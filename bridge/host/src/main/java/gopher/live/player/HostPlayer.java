package gopher.live.player;

import com.destroystokyo.paper.ClientOption;
import com.destroystokyo.paper.profile.PlayerProfile;
import gopher.command.Conversations;
import gopher.gen.AttrState;
import gopher.gen.BlockSet;
import gopher.gen.EntityInfo;
import gopher.gen.Flag;
import gopher.gen.Loc;
import gopher.gen.Num;
import gopher.gen.PlayerInfo;
import gopher.gen.PlayerNumbers;
import gopher.gen.Profile;
import gopher.gen.Proof;
import gopher.gen.Why;
import gopher.live.Live;
import gopher.live.board.HostScoreboard;
import gopher.live.boss.Bars;
import gopher.live.entity.Entities;
import gopher.live.map.HostMapView;
import gopher.live.progress.HostProgress;
import gopher.live.world.Effects;
import gopher.live.world.HostBorder;
import gopher.live.world.Places;
import gopher.nms.Internals;
import gopher.value.block.BlockForms;
import gopher.value.data.DialogValues;
import gopher.value.data.Locations;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.UnsafeMethods;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtWriter;
import gopher.value.profile.Profiles;
import gopher.value.text.BungeeTexts;
import gopher.value.text.LegacyText;
import gopher.value.text.Texts;
import io.papermc.paper.connection.PlayerGameConnection;
import io.papermc.paper.dialog.Dialog;
import io.papermc.paper.entity.PlayerGiveResult;
import io.papermc.paper.math.Position;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.Date;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.ToDoubleFunction;
import java.util.function.UnaryOperator;
import net.kyori.adventure.bossbar.BossBar;
import net.kyori.adventure.chat.ChatType;
import net.kyori.adventure.chat.SignedMessage;
import net.kyori.adventure.dialog.DialogLike;
import net.kyori.adventure.identity.Identity;
import net.kyori.adventure.inventory.Book;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.pointer.Pointers;
import net.kyori.adventure.resource.ResourcePackCallback;
import net.kyori.adventure.sound.SoundStop;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.event.HoverEvent;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.text.format.TextDecoration;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import net.kyori.adventure.title.Title;
import net.kyori.adventure.title.TitlePart;
import net.kyori.adventure.translation.Translator;
import net.kyori.adventure.util.TriState;
import net.md_5.bungee.api.ChatMessageType;
import net.md_5.bungee.api.chat.BaseComponent;
import org.bukkit.BanEntry;
import org.bukkit.Bukkit;
import org.bukkit.ChatColor;
import org.bukkit.Chunk;
import org.bukkit.Effect;
import org.bukkit.GameMode;
import org.bukkit.Instrument;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Note;
import org.bukkit.OfflinePlayer;
import org.bukkit.Particle;
import org.bukkit.ServerLinks;
import org.bukkit.Sound;
import org.bukkit.SoundCategory;
import org.bukkit.Statistic;
import org.bukkit.WeatherType;
import org.bukkit.World;
import org.bukkit.WorldBorder;
import org.bukkit.advancement.Advancement;
import org.bukkit.advancement.AdvancementProgress;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.block.data.BlockData;
import org.bukkit.conversations.Conversation;
import org.bukkit.conversations.ConversationAbandonedEvent;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.ExperienceOrb;
import org.bukkit.entity.Item;
import org.bukkit.entity.Player;
import org.bukkit.event.HandlerList;
import org.bukkit.event.player.PlayerHideEntityEvent;
import org.bukkit.event.player.PlayerKickEvent;
import org.bukkit.event.player.PlayerRegisterChannelEvent;
import org.bukkit.event.player.PlayerShowEntityEvent;
import org.bukkit.event.player.PlayerUnregisterChannelEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.BookMeta;
import org.bukkit.map.MapView;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.messaging.Messenger;
import org.bukkit.plugin.messaging.StandardMessenger;
import org.bukkit.scoreboard.Scoreboard;
import org.bukkit.util.Vector;

/**
 * Somebody who plays. The class that is generated from this one declares the field perm, whose content permission
 * plugins replace.
 */
public abstract class HostPlayer extends HostHuman implements Player {
    private static final int UNCHANGED = -1;
    private static final int NO_PACK = -1;
    private static final int SIGNATURE_SIZE = 256;
    private static final int MILLIS_PER_TICK = 50;
    private static final int EVERY_CATEGORY = -1;
    private static final int DEFAULT_ORDER = 0;
    private static final int MOST_CHANNELS = 128;
    private static final int TRACKED_ATTRIBUTES = 64;
    private static final Num[] REMEMBERED = {Num.HEALTH, Num.MAXHEALTH, Num.ABSORPTION, Num.FOOD, Num.SATURATION,
        Num.EXHAUSTION, Num.MODE, Num.LEVEL, Num.LEVELBAR, Num.TOTALEXPERIENCE, Num.FLYSPEED, Num.WALKSPEED,
        Num.HELDSLOT, Num.AGE, Num.FIRE, Num.FALLEN};
    private static final double USUAL_HEALTH = 20;
    private static final int LONGEST_WAY = 4800;

    private final Conversations conversations = new Conversations();
    /** Entities that this player sees although others do not, or the other way round, and who wants it so. */
    private final Map<Integer, Set<Plugin>> exceptions = new ConcurrentHashMap<>();
    private final Set<String> channels = ConcurrentHashMap.newKeySet();
    private final long arrival = System.currentTimeMillis();
    /** Those who are not on the list of this player although he sees them. */
    private final Set<UUID> unlisted = ConcurrentHashMap.newKeySet();
    /** Who wants to know what becomes of the packs that were sent. */
    private final Map<UUID, ResourcePackCallback> packs = new ConcurrentHashMap<>();
    private volatile int packStatus = NO_PACK;
    private volatile boolean isStandIn;
    /** Nobody is at the other end any more, although the core still has the player. */
    private volatile boolean isLeaving;
    volatile Players listedBy;
    int readIndex;
    private PlayerInfo info;
    private double[] lastNumbers;
    private AttrState[] attributeStates;
    private int attributePlayer;
    private int attributeRevision;
    private PlayerProfile profile;
    private volatile PlayerName displayName;
    private volatile PlayerName listName;
    private Component listHeader;
    private Component listFooter;
    private int listOrder = DEFAULT_ORDER;
    private int mending;
    private double healthScale = USUAL_HEALTH;
    private boolean healthScaled;
    private boolean sleepingIgnored;
    private Location compassTarget;
    private WorldBorder border;
    private WeatherType weather;
    private long timeOffset;
    private boolean timeRelative = true;
    /** Null for the one of the server. */
    private HostScoreboard board;
    /** What plugins have still to hear of its respawn. */
    private Runnable returned;

    Set<UUID> unlisted() {
        return unlisted;
    }

    Map<UUID, ResourcePackCallback> packs() {
        return packs;
    }

    int packStatus() {
        return packStatus;
    }

    void packStatus(int status) {
        packStatus = status;
    }

    void describe(PlayerInfo info) {
        this.info = info;
        describe(info.base(), EntityType.PLAYER);
        profile = Profiles.fromWire(info.profile());
        displayName = new PlayerName(Component.text(info.name()), "");
    }

    /** Stands for somebody who is away. A plugin has made it, together with an official player that carries his things. */
    void standIn(Location place) {
        isStandIn = true;
        waitAt(place);
    }

    public boolean isStandIn() {
        return isStandIn;
    }

    void waitAt(Location place) {
        EntityInfo base = info.base();
        notYet(new EntityInfo(base.id(), base.uuid(), base.type(), Places.toWire(place), base.vel(), 0, null));
    }

    HostPlayer arrive(PlayerInfo info) {
        this.info = info;
        describe(info.base(), EntityType.PLAYER);
        addStoredData();
        return this;
    }

    /** Reads what plugins may still ask for after the player has left. */
    public void remember() {
        double[] numbers = new double[Num.values().length];
        for (Num what : REMEMBERED) {
            numbers[what.ordinal()] = number(what);
        }
        lastNumbers = numbers;
        getInventory().remember();
        keepEnderChest();
    }

    @Override
    protected double lastNumber(Num what, EntityInfo last) {
        double[] numbers = lastNumbers;
        return numbers == null || numbers[what.ordinal()] == 0 ? super.lastNumber(what, last) : numbers[what.ordinal()];
    }

    @Override
    protected void gone(EntityInfo last, Why why) {
        super.gone(last, why);
        attributeStates = null;
        conversations.abandonAll();
        Live.cookies().forget(getEntityId());
    }

    // ---- identity ----

    @Override
    public String getName() {
        return info.name();
    }

    @Override
    protected Pointers.Builder describe() {
        return super.describe().withDynamic(Identity.NAME, this::getName).withDynamic(Identity.DISPLAY_NAME, this::displayName)
                .withDynamic(Identity.LOCALE, this::locale);
    }

    @Override
    public Component name() {
        return Component.text(info.name());
    }

    @Override
    public String getScoreboardEntryName() {
        return info.name();
    }

    @Override
    public PlayerProfile getPlayerProfile() {
        return profile.clone();
    }

    /** Others see the new name and skin. For this server the player stays who he is. */
    @Override
    public void setPlayerProfile(PlayerProfile replacement) {
        show(Profiles.of(getUniqueId(),
                replacement.getName() == null ? getName() : replacement.getName(), replacement.getProperties()));
    }

    private void show(PlayerProfile now) {
        Profile wire = Profiles.toWire(now);
        change(core -> {
            core.playerSetProfile(getEntityId(), wire);
            profile = now;
        });
    }

    @Override
    public void sendHealthUpdate() {
        updateInventory();
    }

    @Override
    public Player getPlayer() {
        return this;
    }

    @Override
    public boolean isOnline() {
        Players current = Live.players();
        return current.isCurrent(this) || current.byUuid(getUniqueId()) != null;
    }

    @Override
    public boolean isConnected() {
        return !isLeaving && !isGone();
    }

    /** Comes before plugins hear of it. */
    public void leaves() {
        isLeaving = true;
    }

    @Override
    public boolean isOp() {
        return Live.operators().contains(getUniqueId());
    }

    @Override
    public void setOp(boolean op) {
        Live.operators().set(getUniqueId(), op);
    }

    @Override
    public boolean isWhitelisted() {
        return Whitelist.contains(getUniqueId());
    }

    @Override
    public void setWhitelisted(boolean allowed) {
        Whitelist.set(this, allowed);
    }

    @Override
    public boolean hasPlayedBefore() {
        return info.first() != 0;
    }

    @Override
    public long getFirstPlayed() {
        return hasPlayedBefore() ? info.first() : arrival;
    }

    @Override
    @SuppressWarnings("deprecation")
    public long getLastPlayed() {
        return isGone() ? info.last() : System.currentTimeMillis();
    }

    @Override
    public long getLastLogin() {
        return arrival;
    }

    @Override
    public long getLastSeen() {
        return getLastPlayed();
    }

    @Override
    public Map<String, Object> serialize() {
        Map<String, Object> form = new LinkedHashMap<>();
        form.put("UUID", getUniqueId().toString());
        return form;
    }

    @Override
    public HoverEvent<HoverEvent.ShowEntity> asHoverEvent(UnaryOperator<HoverEvent.ShowEntity> change) {
        return HoverEvent.showEntity(change.apply(
                HoverEvent.ShowEntity.showEntity(Key.key("minecraft", "player"), getUniqueId(), name())));
    }

    // ---- connection ----

    @Override
    public PlayerGameConnection getConnection() {
        return HostConnection.of(this);
    }

    @Override
    public InetSocketAddress getAddress() {
        return Addresses.parse(info.address());
    }

    @Override
    public InetSocketAddress getSocketAddress() {
        return getAddress();
    }

    @Override
    protected final AttrState attribute(int number) {
        Players current = listedBy;
        if (current == null || !Live.onServerThread() || !isInWorld()) {
            return super.attribute(number);
        }
        long now = Live.core().moment(); // flush pending changes to official items first
        if (now == 0 || number < 0 || number >= TRACKED_ATTRIBUTES || Live.region().isUnanswered()
                || listedBy != Live.players() || !isInWorld()) {
            return readAttribute(current, number);
        }
        int id = getEntityId();
        int revision = Live.region().attributeRevision(id);
        if (revision <= 0) {
            return readAttribute(current, number);
        }
        if (attributeStates != null && attributePlayer == id && attributeRevision == revision) {
            AttrState hit = attributeStates[number];
            if (hit != null) {
                return hit;
            }
        }

        AttrState state = readAttribute(current, number);
        if (state == null || now != Live.core().lastMoment() || listedBy != current || !isInWorld()
                || getEntityId() != id || Live.region().isUnanswered()
                || Live.region().attributeRevision(id) != revision || !fitsAttributeCache(state)) {
            return state;
        }
        if (attributeStates == null) {
            attributeStates = new AttrState[TRACKED_ATTRIBUTES];
        } else if (attributePlayer != id || attributeRevision != revision) {
            Arrays.fill(attributeStates, null);
        }
        attributePlayer = id;
        attributeRevision = revision;
        // Share immutable values only. Every Bukkit instance still owns its mutable state.
        state = new AttrState(state.base(), state.value(), List.copyOf(state.mods()));
        attributeStates[number] = state;
        return state;
    }

    private AttrState readAttribute(Players current, int number) {
        AttrState state = current.attribute(this, number);
        return state != null ? state : super.attribute(number);
    }

    private static boolean fitsAttributeCache(AttrState state) {
        // Keep the same modifier budget as the core's grouped player read.
        int left = 96;
        for (var modifier : state.mods()) {
            left -= 14 + modifier.key().length();
            if (left < 0) {
                return false;
            }
        }
        return true;
    }

    @Override
    protected final Loc place() {
        Players current = listedBy;
        if (current != null && Live.onServerThread() && isInWorld()) {
            Loc answer = current.place(this);
            if (answer != null && answer.w() >= 0) {
                return answer;
            }
        }
        return super.place();
    }

    @Override
    protected final byte[] persistentBytes() {
        Players current = listedBy;
        if (current != null && Live.onServerThread() && isInWorld()) {
            byte[] answer = current.persistentBytes(this);
            if (answer != null && answer.length > 0) {
                return answer;
            }
        }
        return super.persistentBytes();
    }

    @Override
    public World getWorld() {
        if (isInWorld() && Live.players().isCurrent(this)) {
            int id = getEntityId();
            int world = Live.region().playerWorld(id);
            if (world >= 0) {
                World current = Live.worlds().byId(world);
                // A transfer or reconnect can race an off-thread lookup.
                if (current != null && (Live.onServerThread()
                        || getEntityId() == id && Live.players().isCurrent(this) && Live.region().playerWorld(id) == world)) {
                    return current;
                }
            }
        }
        return super.getWorld();
    }

    @Override
    public final double number(Num what) {
        Players current = listedBy;
        if (current == null || !Live.onServerThread() || !isInWorld()) {
            return super.number(what);
        }
        return switch (what) {
            case FLAGS -> read(current, what, row -> Integer.toUnsignedLong(row.flags()));
            case HEALTH -> read(current, what, PlayerNumbers::health);
            case FOOD -> read(current, what, PlayerNumbers::food);
            case MODE -> read(current, what, PlayerNumbers::mode);
            case HELDSLOT -> read(current, what, PlayerNumbers::held);
            case INPUTKEYS -> read(current, what, PlayerNumbers::keys);
            case ATTACKCOOLDOWN -> read(current, what, PlayerNumbers::cooldown);
            default -> super.number(what);
        };
    }

    private double read(Players current, Num what, ToDoubleFunction<PlayerNumbers> value) {
        PlayerNumbers row = current.numbers(this);
        return row == null ? super.number(what) : value.applyAsDouble(row);
    }

    @Override
    public int getPing() {
        if (isInWorld() && Live.players().isCurrent(this)) {
            int ping = Live.region().latency(getEntityId());
            if (ping >= 0) {
                return ping;
            }
        }
        return (int) number(Num.PING);
    }

    @Override
    public String getLocale() {
        return field("locale") instanceof String locale ? locale : info.locale();
    }

    @Override
    public Locale locale() {
        Locale locale = Translator.parseLocale(getLocale());
        return locale == null ? Locale.US : locale;
    }

    @Override
    public <T> T getClientOption(ClientOption<T> option) {
        return ClientOptions.find(option, ClientOptions.of(getLocale(), getMainHand(), getClientViewDistance(),
                field("client") instanceof Compound client ? client : Compound.EMPTY));
    }

    @Override
    public int getClientViewDistance() {
        return field("clientViewDistance") instanceof Number distance ? distance.intValue() : getViewDistance();
    }

    @Override
    public int getProtocolVersion() {
        return UnsafeMethods.getProtocolVersion(this);
    }

    @Override
    public InetSocketAddress getVirtualHost() {
        return field("host") instanceof String host ? Addresses.typed(host) : null;
    }

    @Override
    public InetSocketAddress getHAProxyAddress() {
        return Addresses.balancer(field(Addresses.BALANCER));
    }

    @Override
    public double getHealthScale() {
        return healthScale;
    }

    @Override
    public void setHealthScale(double scale) {
        if (!(scale > 0 && scale <= Float.MAX_VALUE)) {
            throw new IllegalArgumentException("health cannot be shown on a scale of " + scale);
        }
        healthScale = scale;
        setHealthScaled(true);
    }

    @Override
    public boolean isHealthScaled() {
        return healthScaled;
    }

    @Override
    public void setHealthScaled(boolean scaled) {
        healthScaled = scaled;
        field("healthScale", scaled ? healthScale : 0);
    }

    @Override
    public boolean isSleepingIgnored() {
        return sleepingIgnored;
    }

    @Override
    public void setSleepingIgnored(boolean ignored) {
        sleepingIgnored = ignored;
        field("sleepingIgnored", Nbt.flag(ignored));
    }

    @Override
    public String getClientBrandName() {
        return field("brand") instanceof String brand ? brand : null;
    }

    @Override
    public int getViewDistance() {
        return (int) number(Num.VIEWDISTANCE);
    }

    @Override
    public void setViewDistance(int distance) {
        number(Num.VIEWDISTANCE, distance);
    }

    @Override
    public int getSendViewDistance() {
        return field("sendViewDistance") instanceof Number distance ? distance.intValue() : getViewDistance();
    }

    @Override
    public void setSendViewDistance(int distance) {
        field("sendViewDistance", distance);
    }

    @Override
    public int getSimulationDistance() {
        return (int) number(Num.SIMULATIONDISTANCE);
    }

    @Override
    public void setSimulationDistance(int distance) {
        number(Num.SIMULATIONDISTANCE, distance);
    }

    @Override
    public void kickPlayer(String message) {
        kick(message == null ? Component.empty() : Texts.fromLegacy(message));
    }

    @Override
    public void kick() {
        kick(Component.translatable("multiplayer.disconnect.kicked"));
    }

    @Override
    public void kick(Component message) {
        kick(message, PlayerKickEvent.Cause.PLUGIN);
    }

    @Override
    public void kick(Component message, PlayerKickEvent.Cause cause) {
        byte[] text = Texts.toBytes(message == null ? Component.empty() : message, this);
        change(core -> core.playerKick(getEntityId(), text));
    }

    private <E> E banned(E entry, String reason, boolean kick) {
        if (kick) {
            kickPlayer(reason);
        }
        return entry;
    }

    @Override
    public boolean isBanned() {
        return HostBanList.players().isBanned(profile);
    }

    @Override
    @SuppressWarnings("unchecked")
    public <E extends BanEntry<? super PlayerProfile>> E ban(String reason, Date until, String source) {
        return (E) ban(reason, until, source, true);
    }

    @Override
    @SuppressWarnings("unchecked")
    public <E extends BanEntry<? super PlayerProfile>> E ban(String reason, Instant until, String source) {
        return (E) ban(reason, until, source, true);
    }

    @Override
    @SuppressWarnings("unchecked")
    public <E extends BanEntry<? super PlayerProfile>> E ban(String reason, Duration length, String source) {
        return (E) ban(reason, length, source, true);
    }

    @Override
    @SuppressWarnings("unchecked")
    public <E extends BanEntry<? super PlayerProfile>> E ban(String reason, Date until, String source, boolean kick) {
        return (E) banned(HostBanList.players().addBan(profile, reason, until, source), reason, kick);
    }

    @Override
    @SuppressWarnings("unchecked")
    public <E extends BanEntry<? super PlayerProfile>> E ban(
            String reason, Instant until, String source, boolean kick) {
        return (E) banned(HostBanList.players().addBan(profile, reason, until, source), reason, kick);
    }

    @Override
    @SuppressWarnings("unchecked")
    public <E extends BanEntry<? super PlayerProfile>> E ban(
            String reason, Duration length, String source, boolean kick) {
        return (E) banned(HostBanList.players().addBan(profile, reason, length, source), reason, kick);
    }

    @Override
    public BanEntry<InetAddress> banIp(String reason, Date until, String source, boolean kick) {
        return banned(HostBanList.addresses().addBan(getAddress().getAddress(), reason, until, source), reason, kick);
    }

    @Override
    public BanEntry<InetAddress> banIp(String reason, Instant until, String source, boolean kick) {
        return banned(HostBanList.addresses().addBan(getAddress().getAddress(), reason, until, source), reason, kick);
    }

    @Override
    public BanEntry<InetAddress> banIp(String reason, Duration length, String source, boolean kick) {
        return banned(HostBanList.addresses().addBan(getAddress().getAddress(), reason, length, source), reason, kick);
    }

    /** Clients name the channels they listen to in messages of their own, and may name as many as they like. */
    public void listens(String channel, boolean on) {
        if (channel.isEmpty() || channel.length() > Messenger.MAX_CHANNEL_SIZE
                || on && channels.size() >= MOST_CHANNELS) {
            return;
        }
        if (on ? channels.add(channel) : channels.remove(channel)) {
            Bukkit.getPluginManager().callEvent(on ? new PlayerRegisterChannelEvent(this, channel)
                    : new PlayerUnregisterChannelEvent(this, channel));
        }
    }

    /** The channels that a client has named before the game come without events. */
    public void known(String... names) {
        for (String name : names) {
            if (!name.isEmpty() && name.length() <= Messenger.MAX_CHANNEL_SIZE && channels.size() < MOST_CHANNELS) {
                channels.add(name);
            }
        }
    }

    /** For plugins that know better than the client which channels it understands. */
    public void addChannel(String channel) {
        listens(channel, true);
    }

    public void removeChannel(String channel) {
        listens(channel, false);
    }

    public void refreshPlayer() {
        show(profile);
    }

    /** Methods that plugins look up on the very class of a player. */
    public static final class Traits {
        private Traits() {}

        public static void addChannel(HostPlayer self, String channel) {
            self.listens(channel, true);
        }

        public static void removeChannel(HostPlayer self, String channel) {
            self.listens(channel, false);
        }

        /** All clients that show the player begin again. */
        public static void refreshPlayer(HostPlayer self) {
            self.show(self.profile);
        }
    }

    @Override
    public Set<String> getListeningPluginChannels() {
        return Set.copyOf(channels);
    }

    /** Nobody else than a client that listens gets a message. Proxies listen on behalf of their clients. */
    @Override
    public void sendPluginMessage(Plugin source, String channel, byte[] message) {
        StandardMessenger.validatePluginMessage(Bukkit.getMessenger(), source, channel, message);
        String name = StandardMessenger.validateAndCorrectChannel(channel);
        if (!isGone() && channels.contains(name)) {
            Live.core().playerPayload(getEntityId(), name, message);
        }
    }

    @Override
    public boolean isTransferred() {
        return flag("transferred", false);
    }

    @Override
    public CompletableFuture<byte[]> retrieveCookie(NamespacedKey key) {
        CompletableFuture<byte[]> answer = Live.cookies().ask(getEntityId(), key);
        if (isGone()) { // perhaps just now
            Live.cookies().forget(getEntityId());
        }
        return answer;
    }

    @Override
    public void storeCookie(NamespacedKey key, byte[] value) {
        if (!isGone()) {
            Live.cookies().store(getEntityId(), key, value);
        }
    }

    @Override
    public void transfer(String host, int port) {
        if (!isGone()) {
            Others.transfer(getEntityId(), host, port);
        }
    }

    @Override
    public void sendLinks(ServerLinks links) {
        if (!isGone()) {
            Live.core().whoLinks(getEntityId(), HostLinks.toWire(links));
        }
    }

    @Override
    public void showDialog(DialogLike dialog) {
        dialog(DialogValues.stored((Dialog) dialog));
    }

    @Override
    public void closeDialog() {
        dialog(Compound.EMPTY);
    }

    private void dialog(Object stored) {
        if (!isGone()) {
            Live.core().playerDialog(getEntityId(), NbtWriter.network(stored));
        }
    }

    // ---- scoreboard ----

    @Override
    public Scoreboard getScoreboard() {
        return board == null ? Live.boards().main() : board;
    }

    @Override
    public void setScoreboard(Scoreboard scoreboard) {
        if (!(scoreboard instanceof HostScoreboard shown)) {
            throw new IllegalArgumentException("Cannot set player scoreboard to an unregistered Scoreboard");
        }
        if (isGone()) {
            throw new IllegalStateException("Cannot set scoreboard for invalid CraftPlayer");
        }
        Live.core().playerBoard(getEntityId(), shown.id());
        board = shown;
    }

    // ---- messages ----

    private void send(Component message, boolean aboveHotbar) {
        if (!isGone()) {
            Live.core().playerMessage(getEntityId(), Texts.toBytes(message, this), aboveHotbar);
        }
    }

    @Override
    public void sendMessage(Component message) {
        send(message, false);
    }

    @Override
    public void sendMessage(Component message, ChatType.Bound type) {
        send(inWords(message, type), false);
    }

    /** What the client would make of a message of this type. */
    private static Component inWords(Component message, ChatType.Bound type) {
        Component target = type.target() == null ? Component.empty() : type.target();
        return switch (type.type().key().asString()) {
            case "paper:raw" -> message;
            case "minecraft:say_command" -> Component.translatable("chat.type.announcement", type.name(), message);
            case "minecraft:emote_command" -> Component.translatable("chat.type.emote", type.name(), message);
            case "minecraft:msg_command_incoming" -> whispered("commands.message.display.incoming", type.name(), message);
            case "minecraft:msg_command_outgoing" -> whispered("commands.message.display.outgoing", target, message);
            case "minecraft:team_msg_command_incoming" ->
                    Component.translatable("chat.type.team.text", target, type.name(), message);
            case "minecraft:team_msg_command_outgoing" ->
                    Component.translatable("chat.type.team.sent", target, type.name(), message);
            default -> Component.translatable("chat.type.text", type.name(), message);
        };
    }

    private static Component whispered(String form, Component who, Component message) {
        return Component.translatable(form, who, message).color(NamedTextColor.GRAY).decorate(TextDecoration.ITALIC);
    }

    @Override
    public void sendMessage(SignedMessage message, ChatType.Bound type) {
        Component text = message.unsignedContent();
        if (text == null) {
            text = Component.text(message.message());
        }
        if (message.signature() == null) {
            sendMessage(text, type);
        } else {
            quote(message.signature().bytes(), text, type);
        }
    }

    /** How the player has signed these words in the command that runs now, or null. */
    public SignedMessage signed(String words) {
        Proof proof = isGone() || !Bukkit.isPrimaryThread() ? null : Live.core().playerSigned(getEntityId(), words);
        return proof == null ? null : new PlayerMessage(getUniqueId(), proof.time(), proof.salt(), proof.signature(), words, null);
    }

    /** Shows what somebody has signed, so that clients can report and delete it. */
    public void quote(byte[] signature, Component text, ChatType.Bound type) {
        if (!isGone()) {
            Live.core().playerQuote(getEntityId(), signature, Texts.toBytes(text, this), type.type().key().asString(),
                    Texts.toBytes(type.name(), this), type.target() == null ? null : Texts.toBytes(type.target(), this));
        }
    }

    @Override
    public void deleteMessage(SignedMessage.Signature signature) {
        if (!isGone() && signature.bytes().length == SIGNATURE_SIZE) {
            Live.core().playerUnsay(getEntityId(), signature.bytes());
        }
    }

    /** A conversation of a plugin may ask for silence. */
    @Override
    public void sendMessage(String message) {
        if (!conversations.modal()) {
            sendRawMessage(message);
        }
    }

    @Override
    public void sendRawMessage(String message) {
        Texts.linesOfLegacy(message).forEach(line -> send(line, false));
    }

    @Override
    public void sendRawMessage(UUID source, String message) {
        sendRawMessage(message);
    }

    @Override
    public void sendActionBar(Component message) {
        send(message, true);
    }

    @Override
    public void sendActionBar(String message) {
        if (message != null && !message.isEmpty()) {
            send(Texts.lineOfLegacy(message), true);
        }
    }

    @Override
    @SuppressWarnings("deprecation")
    public void sendActionBar(char alternate, String message) {
        if (message != null && !message.isEmpty()) {
            sendActionBar(ChatColor.translateAlternateColorCodes(alternate, message));
        }
    }

    @Override
    public void sendActionBar(BaseComponent... message) {
        send(BungeeTexts.fromBungee(message), true);
    }

    @Override
    public void sendMessage(BaseComponent message) {
        sendMessage(new BaseComponent[] {message});
    }

    @Override
    public void sendMessage(BaseComponent... message) {
        send(BungeeTexts.fromBungee(message), false);
    }

    @Override
    public void sendMessage(ChatMessageType position, BaseComponent... message) {
        send(BungeeTexts.fromBungee(message), position == ChatMessageType.ACTION_BAR);
    }

    /** Runs news once the player is in the world to which it comes back, for which the land may be missing, or its respawn() is over. */
    public void comesBack(World to, Runnable news) {
        returned = news;
        awaits(to, LONGEST_WAY);
    }

    private void awaits(World to, int ticks) {
        Live.nextTick(() -> {
            if (!isOnline() || ticks == 0) {
                returned = null;
            } else if (getWorld().equals(to)) {
                isBack();
            } else {
                awaits(to, ticks - 1);
            }
        });
    }

    private void isBack() {
        Runnable news = returned;
        returned = null;
        if (news != null) {
            news.run();
        }
    }

    @Override
    public Player.Spigot spigot() {
        return new Player.Spigot() {
            @Override
            public InetSocketAddress getRawAddress() {
                return getAddress();
            }

            @Override
            public void respawn() {
                change(core -> core.playerRespawn(getEntityId()));
                if (!isDead()) {
                    isBack();
                }
            }

            @Override
            public Set<Player> getHiddenPlayers() {
                Set<Player> players = new HashSet<>(Live.players().online());
                players.removeIf(HostPlayer.this::canSee);
                return players;
            }

            @Override
            public void sendMessage(BaseComponent message) {
                HostPlayer.this.sendMessage(message);
            }

            @Override
            public void sendMessage(BaseComponent... message) {
                HostPlayer.this.sendMessage(message);
            }

            @Override
            public void sendMessage(ChatMessageType position, BaseComponent message) {
                HostPlayer.this.sendMessage(position, message);
            }

            @Override
            public void sendMessage(ChatMessageType position, BaseComponent... message) {
                HostPlayer.this.sendMessage(position, message);
            }

            @Override
            public void sendMessage(ChatMessageType position, UUID sender, BaseComponent message) {
                HostPlayer.this.sendMessage(position, message);
            }

            @Override
            public void sendMessage(ChatMessageType position, UUID sender, BaseComponent... message) {
                HostPlayer.this.sendMessage(position, message);
            }

            @Override
            public int getPing() {
                return HostPlayer.this.getPing();
            }
        };
    }

    @Override
    public void chat(String message) {
        if (message.startsWith("/")) {
            performCommand(message.substring(1));
        } else {
            change(core -> core.playerChat(getEntityId(), message));
        }
    }

    @Override
    public boolean performCommand(String line) {
        return Bukkit.dispatchCommand(this, line);
    }

    @Override
    public void updateCommands() {
        if (!isGone()) {
            Live.core().playerSendCommands(getEntityId());
        }
    }

    // ---- conversations ----

    @Override
    public boolean isConversing() {
        return conversations.active();
    }

    @Override
    public void acceptConversationInput(String input) {
        conversations.accept(input);
    }

    @Override
    public boolean beginConversation(Conversation conversation) {
        return conversations.begin(conversation);
    }

    @Override
    public void abandonConversation(Conversation conversation) {
        conversations.abandon(conversation);
    }

    @Override
    public void abandonConversation(Conversation conversation, ConversationAbandonedEvent details) {
        conversations.abandon(conversation, details);
    }

    // ---- titles ----

    private void title(Component title, Component subtitle, int in, int stay, int out, boolean reset) {
        if (!isGone()) {
            Live.core().playerTitle(getEntityId(), title == null ? null : Texts.toBytes(title, this),
                    subtitle == null ? null : Texts.toBytes(subtitle, this), in, stay, out, reset);
        }
    }

    private void times(Title.Times times, Component title, Component subtitle) {
        title(title, subtitle, times == null ? UNCHANGED : ticks(times.fadeIn()),
                times == null ? UNCHANGED : ticks(times.stay()), times == null ? UNCHANGED : ticks(times.fadeOut()), false);
    }

    private static int ticks(Duration duration) {
        return (int) Math.min(Integer.MAX_VALUE, duration.toMillis() / MILLIS_PER_TICK);
    }

    @Override
    public void showTitle(Title title) {
        times(title.times(), title.title(), title.subtitle());
    }

    @Override
    public <T> void sendTitlePart(TitlePart<T> part, T value) {
        if (part == TitlePart.TITLE) {
            title((Component) value, null, UNCHANGED, UNCHANGED, UNCHANGED, false);
        } else if (part == TitlePart.SUBTITLE) {
            title(null, (Component) value, UNCHANGED, UNCHANGED, UNCHANGED, false);
        } else {
            times((Title.Times) value, null, null);
        }
    }

    @Override
    public void clearTitle() {
        title(Component.empty(), null, UNCHANGED, UNCHANGED, UNCHANGED, false);
    }

    @Override
    public void resetTitle() {
        title(null, null, UNCHANGED, UNCHANGED, UNCHANGED, true);
    }

    @Override
    public void hideTitle() {
        clearTitle();
    }

    private static Component line(String text) {
        return text == null ? null : Texts.lineOfLegacy(text);
    }

    private static Component plain(String text) {
        return text == null ? null : Texts.fromPlainLegacy(text);
    }

    @Override
    public void sendTitle(String title, String subtitle) {
        sendTitle(title, subtitle, 10, 70, 20);
    }

    @Override
    public void sendTitle(String title, String subtitle, int in, int stay, int out) {
        title(line(title), line(subtitle), in, stay, out, false);
    }

    @Override
    @SuppressWarnings("deprecation")
    public void sendTitle(com.destroystokyo.paper.Title title) {
        title(bungee(title.getTitle()), bungee(title.getSubtitle()), title.getFadeIn(), title.getStay(),
                title.getFadeOut(), false);
    }

    @Override
    @SuppressWarnings("deprecation")
    public void updateTitle(com.destroystokyo.paper.Title title) {
        sendTitle(title);
    }

    private static Component bungee(BaseComponent... text) {
        return text == null || text.length == 0 || text[0] == null ? null : BungeeTexts.fromBungee(text);
    }

    @Override
    public void setTitleTimes(int in, int stay, int out) {
        title(null, null, in, stay, out, false);
    }

    @Override
    public void setSubtitle(BaseComponent subtitle) {
        title(null, bungee(subtitle), UNCHANGED, UNCHANGED, UNCHANGED, false);
    }

    @Override
    public void setSubtitle(BaseComponent[] subtitle) {
        title(null, bungee(subtitle), UNCHANGED, UNCHANGED, UNCHANGED, false);
    }

    @Override
    public void showTitle(BaseComponent title) {
        title(bungee(title), null, UNCHANGED, UNCHANGED, UNCHANGED, false);
    }

    @Override
    public void showTitle(BaseComponent[] title) {
        title(bungee(title), null, UNCHANGED, UNCHANGED, UNCHANGED, false);
    }

    @Override
    public void showTitle(BaseComponent title, BaseComponent subtitle, int in, int stay, int out) {
        title(bungee(title), bungee(subtitle), in, stay, out, false);
    }

    @Override
    public void showTitle(BaseComponent[] title, BaseComponent[] subtitle, int in, int stay, int out) {
        title(bungee(title), bungee(subtitle), in, stay, out, false);
    }

    // ---- player list ----

    // Adventure components are immutable. Keep the derived legacy string with
    // its own component so a concurrent rename cannot cache it on a newer name.
    private static final class PlayerName {
        final Component value;
        private volatile String text;

        // Display names retain the last legacy colours for appended text.
        // The tab list has a separate conversion and never adds this suffix.
        private final String suffix;

        PlayerName(Component value, String suffix) {
            this.value = value;
            this.suffix = suffix;
        }

        String asLegacy() {
            String result = text;
            if (result == null) {
                result = suffix == null ? LegacyText.printListName(value)
                        : LegacyComponentSerializer.legacySection().serialize(value) + suffix;
                text = result;
            }
            return result;
        }
    }

    @Override
    public Component displayName() {
        return displayName.value;
    }

    @Override
    public void displayName(Component name) {
        displayName = new PlayerName(name == null ? name() : name, "");
    }

    @Override
    public String getDisplayName() {
        return displayName.asLegacy();
    }

    @Override
    public void setDisplayName(String name) {
        if (name == null) {
            displayName(null);
            return;
        }
        Component value = LegacyComponentSerializer.legacySection().deserialize(name);
        displayName = new PlayerName(value, ChatColor.getLastColors(name));
    }

    @Override
    public Component playerListName() {
        PlayerName list = listName;
        return list == null ? name() : list.value;
    }

    @Override
    public void playerListName(Component name) {
        listName = name == null ? null : new PlayerName(name, null);
        sendListName();
    }

    private void sendListName() {
        if (!isGone()) {
            PlayerName list = listName;
            Live.core().playerListName(getEntityId(), list == null ? null : Texts.toBytes(list.value), listOrder);
        }
    }

    @Override
    public String getPlayerListName() {
        PlayerName list = listName;
        return list == null ? getName() : list.asLegacy();
    }

    @Override
    public void setPlayerListName(String name) {
        if (name == null || name.isEmpty() || name.equals(getName())) {
            playerListName(null);
            return;
        }
        int end = name.indexOf('\n');
        playerListName(LegacyText.parse(end < 0 ? name : name.substring(0, end)));
    }

    @Override
    public int getPlayerListOrder() {
        return listOrder;
    }

    @Override
    public void setPlayerListOrder(int order) {
        if (order < 0) {
            throw new IllegalArgumentException("the order must not be below 0");
        }
        listOrder = order;
        sendListName();
    }

    @Override
    public Component playerListHeader() {
        return listHeader;
    }

    @Override
    public Component playerListFooter() {
        return listFooter;
    }

    @Override
    public void sendPlayerListHeaderAndFooter(Component header, Component footer) {
        listHeader = header;
        listFooter = footer;
        if (!isGone()) {
            Live.core().playerTabHeader(getEntityId(), Texts.toBytes(header == null ? Component.empty() : header, this),
                    Texts.toBytes(footer == null ? Component.empty() : footer, this));
        }
    }

    @Override
    public void sendPlayerListHeader(Component header) {
        sendPlayerListHeaderAndFooter(header, listFooter);
    }

    @Override
    public void sendPlayerListFooter(Component footer) {
        sendPlayerListHeaderAndFooter(listHeader, footer);
    }

    @Override
    public String getPlayerListHeader() {
        return listHeader == null ? null : Texts.toLegacy(listHeader);
    }

    @Override
    public String getPlayerListFooter() {
        return listFooter == null ? null : Texts.toLegacy(listFooter);
    }

    @Override
    public void setPlayerListHeader(String header) {
        sendPlayerListHeader(plain(header));
    }

    @Override
    public void setPlayerListFooter(String footer) {
        sendPlayerListFooter(plain(footer));
    }

    @Override
    public void setPlayerListHeaderFooter(String header, String footer) {
        sendPlayerListHeaderAndFooter(plain(header), plain(footer));
    }

    @Override
    public void setPlayerListHeaderFooter(BaseComponent header, BaseComponent footer) {
        sendPlayerListHeaderAndFooter(bungee(header), bungee(footer));
    }

    @Override
    public void setPlayerListHeaderFooter(BaseComponent[] header, BaseComponent[] footer) {
        sendPlayerListHeaderAndFooter(bungee(header), bungee(footer));
    }

    // ---- who sees whom ----

    @Override
    public boolean canSee(Player other) {
        return canSee((Entity) other);
    }

    @Override
    public boolean canSee(Entity entity) {
        return isHimself(entity) || entity.isVisibleByDefault() != exceptions.containsKey(entity.getEntityId());
    }

    @Override
    public void hideEntity(Plugin plugin, Entity entity) {
        see(plugin, entity, false);
    }

    @Override
    public void showEntity(Plugin plugin, Entity entity) {
        see(plugin, entity, true);
    }

    /** Several plugins may want an exception for the same entity. It ends when the last of them lets go. */
    private void see(Plugin plugin, Entity entity, boolean visible) {
        if (isHimself(entity)) {
            return;
        }
        boolean[] changed = new boolean[1];
        boolean exceptional = visible != entity.isVisibleByDefault();
        exceptions.compute(entity.getEntityId(), (id, known) -> {
            Set<Plugin> plugins = known == null ? ConcurrentHashMap.newKeySet() : known;
            boolean before = plugins.isEmpty();
            if (exceptional) {
                plugins.add(plugin);
            } else {
                plugins.remove(plugin);
            }
            changed[0] = before != plugins.isEmpty();
            return plugins.isEmpty() ? null : plugins;
        });
        if (changed[0]) {
            change(core -> core.playerVisible(getEntityId(), entity.getEntityId(), visible));
            tell(entity, visible);
        }
    }

    private void tell(Entity entity, boolean visible) {
        HandlerList listeners = visible ? PlayerShowEntityEvent.getHandlerList() : PlayerHideEntityEvent.getHandlerList();
        if (listeners.getRegisteredListeners().length > 0 && Bukkit.isPrimaryThread()) {
            Bukkit.getPluginManager().callEvent(
                    visible ? new PlayerShowEntityEvent(this, entity) : new PlayerHideEntityEvent(this, entity));
        }
    }

    /** The rule for everybody has changed. Whoever has an exception stays with what he sees. */
    public void unseenByDefault(int entity, boolean unseen) {
        if (entity != getEntityId() && exceptions.remove(entity) == null) {
            change(core -> core.playerVisible(getEntityId(), entity, !unseen));
        }
    }

    /** The numbers of entities are never used again, so nobody new can be hidden by mistake. */
    public void forget(int entity) {
        exceptions.remove(entity);
    }

    public void renumber(int entity, int now) {
        Set<Plugin> plugins = exceptions.remove(entity);
        if (plugins != null) {
            exceptions.put(now, plugins);
        }
    }

    @Override
    public void hidePlayer(Plugin plugin, Player player) {
        hideEntity(plugin, player);
    }

    @Override
    public void showPlayer(Plugin plugin, Player player) {
        showEntity(plugin, player);
    }

    @Override
    @SuppressWarnings("deprecation")
    public void hidePlayer(Player player) {
        hideEntity(Anonymous.PLUGIN, player);
    }

    @Override
    @SuppressWarnings("deprecation")
    public void showPlayer(Player player) {
        showEntity(Anonymous.PLUGIN, player);
    }

    @Override
    public Entity getSpectatorTarget() {
        return Live.entities().byId((int) number(Num.SPECTATED));
    }

    @Override
    public void setSpectatorTarget(Entity target) {
        if (getGameMode() != GameMode.SPECTATOR) {
            throw new IllegalStateException(getName() + " is not a spectator");
        }
        number(Num.SPECTATED, Entities.idOf(target));
    }

    // ---- sounds and effects ----

    private int[] me() {
        return new int[] {getEntityId()};
    }

    private void sound(Location at, String sound, SoundCategory category, float volume, float pitch, Long seed) {
        if (!isGone()) {
            Effects.sound(at, sound, category, volume, pitch, seed, me());
        }
    }

    @Override
    public void playSound(Location at, Sound sound, SoundCategory category, float volume, float pitch) {
        sound(at, Effects.nameOf(sound), category, volume, pitch, null);
    }

    @Override
    public void playSound(Location at, String sound, SoundCategory category, float volume, float pitch) {
        sound(at, sound, category, volume, pitch, null);
    }

    @Override
    public void playSound(Location at, Sound sound, SoundCategory category, float volume, float pitch, long seed) {
        sound(at, Effects.nameOf(sound), category, volume, pitch, seed);
    }

    @Override
    public void playSound(Location at, String sound, SoundCategory category, float volume, float pitch, long seed) {
        sound(at, sound, category, volume, pitch, seed);
    }

    @Override
    public void playSound(Entity at, Sound sound, SoundCategory category, float volume, float pitch) {
        playSound(at.getLocation(), sound, category, volume, pitch);
    }

    @Override
    public void playSound(Entity at, String sound, SoundCategory category, float volume, float pitch) {
        playSound(at.getLocation(), sound, category, volume, pitch);
    }

    @Override
    public void playSound(Entity at, Sound sound, SoundCategory category, float volume, float pitch, long seed) {
        playSound(at.getLocation(), sound, category, volume, pitch, seed);
    }

    @Override
    public void playSound(Entity at, String sound, SoundCategory category, float volume, float pitch, long seed) {
        playSound(at.getLocation(), sound, category, volume, pitch, seed);
    }

    private static SoundCategory category(net.kyori.adventure.sound.Sound.Source source) {
        return SoundCategory.values()[source.ordinal()];
    }

    @Override
    public void playSound(net.kyori.adventure.sound.Sound sound) {
        playSound(sound, this);
    }

    @Override
    public void playSound(net.kyori.adventure.sound.Sound sound, double x, double y, double z) {
        sound(new Location(getWorld(), x, y, z), sound.name().asString(), category(sound.source()), sound.volume(),
                sound.pitch(), sound.seed().isPresent() ? sound.seed().getAsLong() : null);
    }

    @Override
    public void playSound(net.kyori.adventure.sound.Sound sound, net.kyori.adventure.sound.Sound.Emitter emitter) {
        Location at = emitter instanceof Entity entity ? entity.getLocation() : getLocation();
        playSound(sound, at.getX(), at.getY(), at.getZ());
    }

    private void stop(String sound, int category) {
        if (!isGone()) {
            Live.core().playerStopSound(getEntityId(), sound, (byte) category);
        }
    }

    @Override
    public void sendMap(MapView map) {
        ((HostMapView) map).send(this);
    }

    @Override
    public void stopSound(SoundStop stop) {
        stop(stop.sound() == null ? "" : stop.sound().asString(),
                stop.source() == null ? EVERY_CATEGORY : category(stop.source()).ordinal());
    }

    @Override
    public void stopSound(Sound sound) {
        stopSound(sound, null);
    }

    @Override
    public void stopSound(String sound) {
        stopSound(sound, null);
    }

    @Override
    public void stopSound(Sound sound, SoundCategory category) {
        stopSound(Effects.nameOf(sound), category);
    }

    @Override
    public void stopSound(String sound, SoundCategory category) {
        stop(sound, category == null ? EVERY_CATEGORY : category.ordinal());
    }

    @Override
    public void stopSound(SoundCategory category) {
        stop("", category.ordinal());
    }

    @Override
    public void stopAllSounds() {
        stop("", EVERY_CATEGORY);
    }

    @Override
    public void playNote(Location at, Instrument instrument, Note note) {
        playSound(at, instrument.getSound(), SoundCategory.RECORDS, 3, note.getPitch());
    }

    @Override
    public void playEffect(Location at, Effect effect, int data) {
        Effects.play(this, at, effect, data);
    }

    @Override
    public <T> void playEffect(Location at, Effect effect, T data) {
        Effects.play(this, at, effect, Effects.dataOf(effect, data));
    }

    @Override
    public <T> void spawnParticle(Particle particle, double x, double y, double z, int count, double offsetX,
            double offsetY, double offsetZ, double speed, T data, boolean force) {
        if (!isGone()) {
            Effects.particles(new Location(getWorld(), x, y, z), particle, count,
                    new Vector(offsetX, offsetY, offsetZ), speed, data, force, me());
        }
    }

    // ---- what only this player sees ----

    private void show(List<BlockSet> blocks) {
        if (!isGone() && !blocks.isEmpty()) {
            Live.core().playerFakeBlocks(getEntityId(), blocks);
        }
    }

    @Override
    public void sendBlockChange(Location at, BlockData block) {
        show(List.of(new BlockSet(at.getBlockX(), at.getBlockY(), at.getBlockZ(), BlockForms.stateOf(block))));
    }

    @Override
    @SuppressWarnings("deprecation")
    public void sendBlockChange(Location at, Material material, byte data) {
        sendBlockChange(at, Bukkit.getUnsafe().fromLegacy(material, data));
    }

    @Override
    public void sendBlockChanges(Collection<BlockState> blocks) {
        List<BlockSet> changes = new ArrayList<>();
        for (BlockState state : blocks) {
            changes.add(new BlockSet(state.getX(), state.getY(), state.getZ(), BlockForms.stateOf(state.getBlockData())));
        }
        show(changes);
    }

    @Override
    public void sendMultiBlockChange(Map<? extends Position, BlockData> blocks) {
        List<BlockSet> changes = new ArrayList<>();
        blocks.forEach((at, block) -> changes.add(
                new BlockSet(at.blockX(), at.blockY(), at.blockZ(), BlockForms.stateOf(block))));
        show(changes);
    }

    @Override
    public void setCompassTarget(Location target) {
        compassTarget = target.clone();
        if (!isGone()) {
            Live.core().playerCompass(getEntityId(), Places.toWire(target));
        }
    }

    @Override
    public Location getCompassTarget() {
        return compassTarget == null ? getWorld().getSpawnLocation() : compassTarget.clone();
    }

    @Override
    public WorldBorder getWorldBorder() {
        return border;
    }

    @Override
    public void setWorldBorder(WorldBorder replacement) {
        if (border instanceof HostBorder earlier) {
            earlier.onChange(() -> { });
        }
        border = replacement;
        if (replacement instanceof HostBorder own && own.getWorld() == null) {
            own.onChange(this::sendBorder);
        }
        sendBorder();
    }

    private void sendBorder() {
        if (!isGone()) {
            Live.core().playerBorder(getEntityId(), border instanceof HostBorder own ? own.current() : null);
        }
    }

    @Override
    public void setPlayerTime(long time, boolean relative) {
        timeOffset = time;
        timeRelative = relative;
        change(core -> core.playerClientTime(getEntityId(), time, !relative, false));
    }

    @Override
    public long getPlayerTime() {
        return timeRelative ? getWorld().getFullTime() + timeOffset : timeOffset;
    }

    @Override
    public long getPlayerTimeOffset() {
        return timeOffset;
    }

    @Override
    public boolean isPlayerTimeRelative() {
        return timeRelative;
    }

    @Override
    public void resetPlayerTime() {
        timeOffset = 0;
        timeRelative = true;
        change(core -> core.playerClientTime(getEntityId(), 0, false, true));
    }

    @Override
    public WeatherType getPlayerWeather() {
        return weather;
    }

    @Override
    public void setPlayerWeather(WeatherType weather) {
        this.weather = weather;
        change(core -> core.playerClientWeather(getEntityId(), (byte) (weather == WeatherType.DOWNFALL ? 1 : 0)));
    }

    @Override
    public void resetPlayerWeather() {
        weather = null;
        change(core -> core.playerClientWeather(getEntityId(), (byte) -1));
    }

    // ---- books, bars and dialogs ----

    @Override
    public void openBook(ItemStack book) {
        change(core -> core.playerOpenBook(getEntityId(), Stacks.toWire(book)));
    }

    @Override
    public void openBook(Book book) {
        HostStack stack = Stacks.of(Material.WRITTEN_BOOK, 1);
        BookMeta meta = (BookMeta) stack.getItemMeta();
        meta.title(book.title());
        meta.author(book.author());
        meta.addPages(book.pages().toArray(Component[]::new));
        stack.setItemMeta(meta);
        openBook(stack);
    }

    @Override
    public void showBossBar(BossBar bar) {
        Bars.show(bar, this);
    }

    @Override
    public void hideBossBar(BossBar bar) {
        Bars.hide(bar, this);
    }

    @Override
    public Iterable<? extends BossBar> activeBossBars() {
        return Bars.of(this);
    }

    // ---- moving ----

    @Override
    public boolean isSprinting() {
        return flag(Flag.SPRINTING);
    }

    @Override
    public void setSprinting(boolean sprinting) {
        flag(Flag.SPRINTING, sprinting);
    }

    private void fly(boolean allow, boolean flying, float flySpeed, float walkSpeed) {
        change(core -> core.playerFly(getEntityId(), allow, flying, flySpeed, walkSpeed));
    }

    @Override
    public boolean getAllowFlight() {
        return flag(Flag.MAYFLY);
    }

    @Override
    public void setAllowFlight(boolean allow) {
        fly(allow, allow && isFlying(), getFlySpeed(), getWalkSpeed());
    }

    @Override
    public TriState hasFlyingFallDamage() {
        return TriState.values()[(int) number(Num.FLIGHTFALL)];
    }

    @Override
    public void setFlyingFallDamage(TriState hurts) {
        number(Num.FLIGHTFALL, hurts.ordinal());
    }

    @Override
    public boolean isFlying() {
        return flag(Flag.FLYING);
    }

    @Override
    public void setFlying(boolean flying) {
        if (flying && !getAllowFlight()) {
            throw new IllegalArgumentException(getName() + " may not fly");
        }
        fly(getAllowFlight(), flying, getFlySpeed(), getWalkSpeed());
    }

    private static float checkedSpeed(float speed) {
        if (!(speed >= -1 && speed <= 1)) {
            throw new IllegalArgumentException("a speed of " + speed + " is not between -1 and 1");
        }
        return speed;
    }

    @Override
    public float getFlySpeed() {
        return (float) number(Num.FLYSPEED);
    }

    @Override
    public void setFlySpeed(float speed) {
        fly(getAllowFlight(), isFlying(), checkedSpeed(speed), getWalkSpeed());
    }

    @Override
    public float getWalkSpeed() {
        return (float) number(Num.WALKSPEED);
    }

    @Override
    public void setWalkSpeed(float speed) {
        fly(getAllowFlight(), isFlying(), getFlySpeed(), checkedSpeed(speed));
    }

    @Override
    public boolean isOnGround() {
        return super.isOnGround();
    }

    @Override
    public Location getRespawnLocation(boolean load) {
        Location at = getPotentialRespawnLocation();
        if (at == null || !load) {
            return at;
        }
        at.getChunk();
        return respawnPlace(true);
    }

    @Override
    public void setRespawnLocation(Location at, boolean force) {
        field("respawn", at == null ? Compound.EMPTY : Locations.stored(at).with("yaw", at.getYaw())
                .with("pitch", at.getPitch()).with("forced", Nbt.flag(force)));
    }

    @Override
    public Location getLastDeathLocation() {
        return field("LastDeathLocation") instanceof Compound at && !at.isEmpty() ? Locations.toJava(at) : null;
    }

    @Override
    public boolean isChunkSent(long key) {
        return getWorld().getPlayersSeeingChunk((int) key, (int) (key >> 32)).contains(this);
    }

    @Override
    public boolean isChunkSent(Chunk chunk) {
        return chunk.getWorld() == getWorld() && chunk.getPlayersSeeingChunk().contains(this);
    }

    @Override
    @SuppressWarnings("deprecation")
    public GameMode getPreviousGameMode() {
        return GameMode.getByValue((int) number(Num.PREVIOUSMODE));
    }

    // ---- experience ----

    private static int positive(long points) {
        return Math.clamp(points, 0, Integer.MAX_VALUE);
    }

    private void experience(int level, float bar, int total) {
        change(core -> core.playerLevel(getEntityId(), level, bar, total));
    }

    @Override
    public int getLevel() {
        return (int) number(Num.LEVEL);
    }

    @Override
    public void setLevel(int level) {
        if (level < 0) {
            throw new IllegalArgumentException("there is no level " + level);
        }
        experience(level, getExp(), getTotalExperience());
    }

    @Override
    public float getExp() {
        return (float) number(Num.LEVELBAR);
    }

    @Override
    public void setExp(float progress) {
        if (!(progress >= 0 && progress <= 1)) {
            throw new IllegalArgumentException("nobody has " + progress + " of a level");
        }
        experience(getLevel(), progress, getTotalExperience());
    }

    @Override
    public int getTotalExperience() {
        return (int) number(Num.TOTALEXPERIENCE);
    }

    @Override
    public void setTotalExperience(int points) {
        if (points < 0) {
            throw new IllegalArgumentException("nobody has " + points + " points of experience");
        }
        experience(getLevel(), getExp(), points);
    }

    @Override
    public int calculateTotalExperiencePoints() {
        int level = getLevel();
        return positive(Levels.upTo(level) + Math.round((double) getExp() * Levels.toNext(level)));
    }

    @Override
    public void setExperienceLevelAndProgress(int points) {
        int level = Levels.reached(points);
        experience(level, (float) (points - Levels.upTo(level)) / Levels.toNext(level), getTotalExperience());
    }

    @Override
    public int getExperiencePointsNeededForNextLevel() {
        return Levels.toNext(getLevel());
    }

    @Override
    public int applyMending(int points) {
        int before = mending;
        mending = points;
        try {
            return order("mend", points) instanceof Number left ? left.intValue() : points;
        } finally {
            mending = before;
        }
    }

    /** What plugins see while this player gets experience that no orb has brought. It is in no world. */
    public ExperienceOrb givenOrb() {
        ExperienceOrb orb = getWorld().createEntity(getLocation(), ExperienceOrb.class);
        orb.setExperience(mending);
        return orb;
    }

    @Override
    public void giveExp(int amount, boolean mending) {
        int points = mending ? applyMending(amount) : amount;
        int now = positive((long) calculateTotalExperiencePoints() + points);
        int level = Levels.reached(now);
        experience(level, (float) (now - Levels.upTo(level)) / Levels.toNext(level),
                positive((long) getTotalExperience() + points));
    }

    @Override
    public void giveExpLevels(int levels) {
        int level = getLevel() + levels;
        experience(Math.max(0, level), level < 0 ? 0 : getExp(), level < 0 ? 0 : getTotalExperience());
    }

    @Override
    public int getStatistic(Statistic statistic) {
        return Statistics.get(this, statistic, Statistics.untyped(statistic));
    }

    @Override
    public int getStatistic(Statistic statistic, Material material) {
        return Statistics.get(this, statistic, material.getKey().toString());
    }

    @Override
    public int getStatistic(Statistic statistic, EntityType type) {
        return Statistics.get(this, statistic, type.getKey().toString());
    }

    @Override
    public void setStatistic(Statistic statistic, int value) {
        Statistics.set(this, statistic, Statistics.untyped(statistic), value);
    }

    @Override
    public void setStatistic(Statistic statistic, Material material, int value) {
        Statistics.set(this, statistic, material.getKey().toString(), value);
    }

    @Override
    public void setStatistic(Statistic statistic, EntityType type, int value) {
        Statistics.set(this, statistic, type.getKey().toString(), value);
    }

    @Override
    public void incrementStatistic(Statistic statistic) {
        incrementStatistic(statistic, 1);
    }

    @Override
    public void incrementStatistic(Statistic statistic, int amount) {
        Statistics.add(this, statistic, Statistics.untyped(statistic), amount);
    }

    @Override
    public void incrementStatistic(Statistic statistic, Material material) {
        incrementStatistic(statistic, material, 1);
    }

    @Override
    public void incrementStatistic(Statistic statistic, Material material, int amount) {
        Statistics.add(this, statistic, material.getKey().toString(), amount);
    }

    @Override
    public void incrementStatistic(Statistic statistic, EntityType type) {
        incrementStatistic(statistic, type, 1);
    }

    @Override
    public void incrementStatistic(Statistic statistic, EntityType type, int amount) {
        Statistics.add(this, statistic, type.getKey().toString(), amount);
    }

    @Override
    public void decrementStatistic(Statistic statistic) {
        decrementStatistic(statistic, 1);
    }

    @Override
    public void decrementStatistic(Statistic statistic, int amount) {
        Statistics.take(this, statistic, Statistics.untyped(statistic), amount);
    }

    @Override
    public void decrementStatistic(Statistic statistic, Material material) {
        decrementStatistic(statistic, material, 1);
    }

    @Override
    public void decrementStatistic(Statistic statistic, Material material, int amount) {
        Statistics.take(this, statistic, material.getKey().toString(), amount);
    }

    @Override
    public void decrementStatistic(Statistic statistic, EntityType type) {
        decrementStatistic(statistic, type, 1);
    }

    @Override
    public void decrementStatistic(Statistic statistic, EntityType type, int amount) {
        Statistics.take(this, statistic, type.getKey().toString(), amount);
    }

    // ---- advancements, inventory and blocks ----

    @Override
    public AdvancementProgress getAdvancementProgress(Advancement advancement) {
        return HostProgress.of(this, Objects.requireNonNull(advancement, "advancement"));
    }

    @Override
    public void updateInventory() {
        resync();
        Internals.afterPackets(this, this::resync);
    }

    private void resync() {
        if (!isGone()) {
            Live.core().playerResync(getEntityId());
        }
    }

    @Override
    public boolean breakBlock(Block block) {
        if (!block.getWorld().equals(getWorld())) {
            throw new IllegalArgumentException("the block is in another world than the player");
        }
        Boolean broken = ask(id -> Live.core().playerMine(id, block.getX(), block.getY(), block.getZ()));
        return broken != null && broken;
    }

    /** What the player gets, what had no room, and where that lies now. */
    public record Given(Collection<ItemStack> leftovers, Collection<Item> drops) implements PlayerGiveResult {}

    @Override
    public PlayerGiveResult give(Collection<ItemStack> items, boolean dropsRest) {
        List<ItemStack> left = new ArrayList<>();
        for (ItemStack item : items) {
            if (item == null || item.isEmpty()) {
                throw new IllegalArgumentException("nothing cannot be given to a player");
            }
        }
        for (ItemStack item : items) {
            for (ItemStack rest : getInventory().addItem(item.clone()).values()) {
                for (int most = rest.getMaxStackSize(), n = rest.getAmount(); n > 0; n -= most) {
                    left.add(rest.asQuantity(Math.min(n, most)));
                }
            }
        }
        List<Item> drops = new ArrayList<>();
        if (dropsRest) {
            for (ItemStack item : left) {
                Item dropped = dropItem(item, false, fresh -> {
                    fresh.setPickupDelay(0);
                    fresh.setOwner(getUniqueId());
                });
                if (dropped != null) {
                    drops.add(dropped);
                }
            }
        }
        return new Given(List.copyOf(left), List.copyOf(drops));
    }

    /** Players are the same as soon as their ids are, even when one of the objects is from an earlier visit. */
    @Override
    public boolean equals(Object other) {
        return other instanceof OfflinePlayer player && player.getUniqueId().equals(getUniqueId());
    }

    @Override
    public int hashCode() {
        return getUniqueId().hashCode();
    }

    @Override
    public String toString() {
        return "CraftPlayer{name=" + getName() + ", uuid=" + getUniqueId() + "}";
    }
}
