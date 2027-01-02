package gopher.live.player;

import com.destroystokyo.paper.ClientOption;
import com.destroystokyo.paper.profile.PlayerProfile;
import gopher.boot.HostContext;
import gopher.gen.Guest;
import gopher.gen.OpException;
import gopher.live.Live;
import gopher.value.data.DialogValues;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import gopher.value.profile.Profiles;
import gopher.value.text.Texts;
import io.papermc.paper.connection.PlayerConfigurationConnection;
import io.papermc.paper.connection.PlayerConnection;
import io.papermc.paper.connection.PlayerLoginConnection;
import io.papermc.paper.dialog.Dialog;
import java.net.InetSocketAddress;
import java.net.SocketAddress;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
import net.kyori.adventure.audience.Audience;
import net.kyori.adventure.dialog.DialogLike;
import net.kyori.adventure.identity.Identity;
import net.kyori.adventure.pointer.Pointers;
import net.kyori.adventure.resource.ResourcePackCallback;
import net.kyori.adventure.resource.ResourcePackInfo;
import net.kyori.adventure.resource.ResourcePackRequest;
import net.kyori.adventure.resource.ResourcePackStatus;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.translation.Translator;
import org.bukkit.Bukkit;
import org.bukkit.NamespacedKey;
import org.bukkit.ServerLinks;
import org.bukkit.inventory.MainHand;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.messaging.Messenger;
import org.bukkit.plugin.messaging.StandardMessenger;

/** The connection of somebody who is not in the game yet. */
public abstract class HostGuest implements PlayerConnection {
    static final String LOGIN = "io.papermc.paper.connection.PaperPlayerLoginConnection";
    static final String CONFIGURATION = "io.papermc.paper.connection.PaperPlayerConfigurationConnection";

    private PlayerProfile profile;
    private InetSocketAddress address;
    private String host;
    private boolean transferred;
    private volatile Component refusal;
    int id;

    /** It lives as long as the event that shows it. */
    public static Login login(HostPlayer player, String address, String host) {
        Login connection = login(player.getEntityId(), player.getPlayerProfile(), address, host, false);
        connection.over = true;
        return connection;
    }

    /** One that can still be asked for what the client keeps. */
    public static Login login(int id, PlayerProfile profile, String address, String host, boolean transferred) {
        Login connection = fill(HostContext.current().synthesizer().create(LOGIN), profile, address, host, transferred);
        connection.id = id;
        return connection;
    }

    static Configuration configuration(Guest guest) {
        Configuration connection = fill(HostContext.current().synthesizer().create(CONFIGURATION), Profiles.fromWire(guest.profile()),
                guest.address(), guest.host(), guest.transferred());
        connection.id = guest.id();
        connection.brand = guest.brand();
        connection.channels.addAll(guest.channels());
        connection.settings(guest.locale(), guest.left(), guest.view());
        return connection;
    }

    private static <T extends HostGuest> T fill(T guest, PlayerProfile profile, String address, String host, boolean transferred) {
        HostGuest shared = guest;
        shared.profile = profile;
        shared.address = Addresses.parse(address);
        shared.host = host;
        shared.transferred = transferred;
        return guest;
    }

    /** Why a plugin has ended the connection, or null. */
    public Component refusal() {
        return refusal;
    }

    @Override
    public void disconnect(Component reason) {
        refusal = reason;
    }

    @Override
    public boolean isConnected() {
        return refusal == null;
    }

    @Override
    public boolean isTransferred() {
        return transferred;
    }

    @Override
    public SocketAddress getAddress() {
        return address;
    }

    @Override
    public InetSocketAddress getClientAddress() {
        return address;
    }

    @Override
    public InetSocketAddress getVirtualHost() {
        return Addresses.typed(host);
    }

    @Override
    public InetSocketAddress getHAProxyAddress() {
        return Addresses.balancer(told(Addresses.BALANCER));
    }

    /** What the core says about the connection while it lasts. */
    Object told(String field) {
        try {
            return NbtReader.network(Live.core().entityMeta(id, field));
        } catch (OpException e) {
            Live.requireGone(e);
            return Compound.EMPTY;
        }
    }

    /** While the server decides who may join. */
    public abstract static class Login extends HostGuest implements PlayerLoginConnection {
        private volatile boolean over;

        /** The server has decided. */
        public void over() {
            over = true;
            Live.cookies().forget(id);
        }

        @Override
        public CompletableFuture<byte[]> retrieveCookie(NamespacedKey key) {
            if (over) {
                throw new IllegalStateException("the login is over");
            }
            CompletableFuture<byte[]> answer = Live.cookies().ask(id, key);
            if (over) { // perhaps just now
                Live.cookies().forget(id);
            }
            return answer;
        }

        @Override
        public PlayerProfile getAuthenticatedProfile() {
            return ((HostGuest) this).profile;
        }

        @Override
        public PlayerProfile getUnsafeProfile() {
            return ((HostGuest) this).profile;
        }
    }

    /** Before the player comes into the world. Plugins also get it as the audience, so it is both. */
    public abstract static class Configuration extends HostGuest implements PlayerConfigurationConnection, Audience {
        private static final int MOST_CHANNELS = 128;

        private final Set<String> channels = ConcurrentHashMap.newKeySet();
        private final Map<UUID, ResourcePackCallback> packs = new ConcurrentHashMap<>();
        private volatile String brand;
        private volatile String locale;
        private volatile MainHand hand;
        private volatile int view;
        private volatile boolean over;
        private volatile boolean joined;

        public int id() {
            return id;
        }

        public void settings(String locale, boolean left, int view) {
            this.locale = locale;
            this.hand = left ? MainHand.LEFT : MainHand.RIGHT;
            this.view = view;
        }

        void over(boolean joined) {
            this.joined = joined;
            over = true;
            packs.clear();
            Live.cookies().forget(id);
        }

        public UUID uniqueId() {
            return ((HostGuest) this).profile.getId();
        }

        @Override
        public boolean isConnected() {
            return super.isConnected() && (!over || joined && Live.players().byUuid(uniqueId()) != null);
        }

        @Override
        public void disconnect(Component reason) {
            super.disconnect(reason);
            Live.core().guestClose(id, Texts.toBytes(reason == null ? Component.empty() : reason, this));
        }

        @Override
        public PlayerProfile getProfile() {
            return ((HostGuest) this).profile;
        }

        @Override
        public <T> T getClientOption(ClientOption<T> option) {
            return ClientOptions.find(option, ClientOptions.of(locale, hand, view, Compound.EMPTY));
        }

        @Override
        public String getClientBrandName() {
            return brand;
        }

        public void brand(String brand) {
            this.brand = brand;
        }

        /** What the core knows of the mods of the client, also when it is in the game already. */
        @Override
        Object told(String field) {
            HostPlayer player = joined ? Live.players().byUuid(uniqueId()) : null;
            return player != null ? player.field(field) : super.told(field);
        }

        @Override
        public Audience getAudience() {
            return this;
        }

        @Override
        public Pointers pointers() {
            Locale language = Translator.parseLocale(locale);
            return Pointers.builder().withStatic(Identity.UUID, uniqueId()).withStatic(Identity.NAME, getProfile().getName())
                    .withStatic(Identity.LOCALE, language == null ? Locale.US : language).build();
        }

        @Override
        public void clearChat() {
            Live.core().guestClearChat(id);
        }

        @Override
        public void completeReconfiguration() {
            Live.core().guestRelease(id);
        }

        // ---- what the client shows ----

        @Override
        public void showDialog(DialogLike dialog) {
            Live.core().guestDialog(id, NbtWriter.network(DialogValues.stored((Dialog) dialog)));
        }

        @Override
        public void closeDialog() {
            Live.core().guestDialog(id, NbtWriter.network(Compound.EMPTY));
        }

        @Override
        public void sendResourcePacks(ResourcePackRequest request) {
            if (request.replace()) {
                clearResourcePacks();
            }
            byte[] prompt = request.prompt() == null ? null : Texts.toBytes(request.prompt(), this);
            for (ResourcePackInfo info : request.packs()) {
                packs.put(info.id(), request.callback());
                Live.core().guestPack(id, info.id(), info.uri().toString(), info.hash(), request.required(), prompt);
            }
        }

        void unpacked(UUID pack, ResourcePackStatus status) {
            ResourcePackCallback callback = status.intermediate() ? packs.get(pack) : packs.remove(pack);
            if (callback != null) {
                callback.packEventReceived(pack, status, this);
            }
        }

        @Override
        public void removeResourcePacks(UUID pack, UUID... others) {
            Live.core().guestPack(id, pack, "", "", false, null);
            for (UUID other : others) {
                Live.core().guestPack(id, other, "", "", false, null);
            }
        }

        @Override
        public void clearResourcePacks() {
            Live.core().guestPack(id, Shown.EVERY_PACK, "", "", false, null);
        }

        // ---- channels, cookies and other servers ----

        /** A client may name as many channels as it likes. */
        public void listens(String channel, boolean on) {
            if (!on) {
                channels.remove(channel);
            } else if (!channel.isEmpty() && channel.length() <= Messenger.MAX_CHANNEL_SIZE && channels.size() < MOST_CHANNELS) {
                channels.add(channel);
            }
        }

        @Override
        public Set<String> getListeningPluginChannels() {
            return Set.copyOf(channels);
        }

        @Override
        public void sendPluginMessage(Plugin source, String channel, byte[] message) {
            StandardMessenger.validatePluginMessage(Bukkit.getMessenger(), source, channel, message);
            String name = StandardMessenger.validateAndCorrectChannel(channel);
            if (channels.contains(name)) {
                Live.core().guestPayload(id, name, message);
            }
        }

        @Override
        public CompletableFuture<byte[]> retrieveCookie(NamespacedKey key) {
            CompletableFuture<byte[]> answer = Live.cookies().ask(id, key);
            if (over) { // perhaps just now
                Live.cookies().forget(id);
            }
            return answer;
        }

        @Override
        public void storeCookie(NamespacedKey key, byte[] value) {
            Live.cookies().store(id, key, value);
        }

        @Override
        public void transfer(String host, int port) {
            Others.transfer(id, host, port);
        }

        @Override
        public void sendLinks(ServerLinks links) {
            Live.core().whoLinks(id, HostLinks.toWire(links));
        }

        @Override
        public void sendReportDetails(Map<String, String> details) {
            Others.details(id, details);
        }
    }
}
