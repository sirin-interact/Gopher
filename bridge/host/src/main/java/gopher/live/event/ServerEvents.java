package gopher.live.event;

import com.destroystokyo.paper.event.brigadier.AsyncPlayerSendSuggestionsEvent;
import com.destroystokyo.paper.event.server.AsyncTabCompleteEvent;
import com.destroystokyo.paper.event.server.GS4QueryEvent;
import com.destroystokyo.paper.event.server.GS4QueryEvent.QueryResponse;
import com.destroystokyo.paper.event.server.GS4QueryEvent.QueryResponse.PluginInformation;
import com.destroystokyo.paper.event.server.GS4QueryEvent.QueryType;
import com.destroystokyo.paper.event.server.PaperServerListPingEvent;
import com.destroystokyo.paper.event.server.ServerTickEndEvent;
import com.destroystokyo.paper.event.server.ServerTickStartEvent;
import com.destroystokyo.paper.network.StatusClient;
import com.destroystokyo.paper.profile.PlayerProfile;
import com.mojang.brigadier.context.StringRange;
import com.mojang.brigadier.suggestion.Suggestion;
import com.mojang.brigadier.suggestion.Suggestions;
import gopher.boot.HostContext;
import gopher.command.CommandSource;
import gopher.command.HostReports;
import gopher.gen.Admission;
import gopher.gen.Events;
import gopher.gen.Item;
import gopher.gen.Profile;
import gopher.live.Enums;
import gopher.live.HostIcon;
import gopher.live.Live;
import gopher.live.LiveModule;
import gopher.live.LiveServer;
import gopher.live.player.Addresses;
import gopher.live.player.HostGuest;
import gopher.synth.Constructors;
import gopher.synth.HostObject;
import gopher.value.Values;
import gopher.value.item.Stacks;
import gopher.value.profile.Profiles;
import io.papermc.paper.command.brigadier.MessageComponentSerializer;
import io.papermc.paper.connection.PlayerLoginConnection;
import io.papermc.paper.event.player.AsyncChatCommandDecorateEvent;
import io.papermc.paper.event.player.AsyncChatDecorateEvent;
import io.papermc.paper.event.player.AsyncChatEvent;
import io.papermc.paper.event.player.ChatEvent;
import io.papermc.paper.event.player.PlayerMapFilledEvent;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodType;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.SocketAddress;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.List;
import java.util.UUID;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Entity;
import org.bukkit.event.command.UnknownCommandEvent;
import org.bukkit.event.player.AsyncPlayerChatEvent;
import org.bukkit.event.player.AsyncPlayerPreLoginEvent;
import org.bukkit.event.player.PlayerChatEvent;
import org.bukkit.event.player.PlayerPreLoginEvent;
import org.bukkit.event.server.MapInitializeEvent;
import org.bukkit.event.server.ServerListPingEvent;
import org.bukkit.event.world.WorldSaveEvent;
import org.bukkit.util.CachedServerIcon;

/** Logins, lists and commands. Some of it runs beside the server thread. */
final class ServerEvents {
    private static final AsyncPlayerPreLoginEvent.Result[] LOGINS = Enums.table(
            AsyncPlayerPreLoginEvent.Result.class, Admission.values(), AsyncPlayerPreLoginEvent.Result.KICK_OTHER);
    /** The raw address and, in some versions, the contact have changed their types. */
    private static final MethodHandle PRE_LOGIN = Constructors.of(MethodType.methodType(AsyncPlayerPreLoginEvent.class,
            String.class, InetAddress.class, InetAddress.class, SocketAddress.class, UUID.class, boolean.class,
            PlayerProfile.class, String.class, PlayerLoginConnection.class));
    private static final MethodHandle PING = Constructors.of(MethodType.methodType(PaperServerListPingEvent.class,
            StatusClient.class, Component.class, int.class, int.class, String.class, int.class,
            CachedServerIcon.class, String.class));

    private static final int UNTOLD = -1;
    private static final int LAST_PORT = 65535;
    private static final double NANOS_PER_MILLI = 1e6;

    private ServerEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.AsyncPlayerPreLogin.NUMBER, ServerEvents::preLogin, AsyncPlayerPreLoginEvent.class, PlayerPreLoginEvent.class);
        bridge.on(Events.AsyncChat.NUMBER, Chat::handle, AsyncChatEvent.class,
                AsyncPlayerChatEvent.class, PlayerChatEvent.class, AsyncChatDecorateEvent.class, ChatEvent.class);
        bridge.on(Events.ChatDecorate.NUMBER, Chat::decorate, AsyncChatCommandDecorateEvent.class);
        bridge.on(Events.AsyncTabComplete.NUMBER, ServerEvents::complete, AsyncTabCompleteEvent.class);
        bridge.on(Events.WordsSend.NUMBER, ServerEvents::words, AsyncPlayerSendSuggestionsEvent.class);
        bridge.on(Events.UnknownCommand.NUMBER, ServerEvents::unknown, UnknownCommandEvent.class);
        bridge.on(Events.ServerListPing.NUMBER, ServerEvents::ping, ServerListPingEvent.class);
        bridge.on(Events.ServerQuery.NUMBER, ServerEvents::query, GS4QueryEvent.class);
        bridge.always(Events.ServerQuery.NUMBER);
        bridge.<Events.MapBegin>on(Events.MapBegin.NUMBER, e -> Live.maps().begin(e.info()), MapInitializeEvent.class);
        bridge.<Events.MapRender>on(Events.MapRender.NUMBER, e -> Live.maps().render(e.looks()));
        bridge.always(Events.MapRender.NUMBER);
        bridge.on(Events.MapFill.NUMBER, ServerEvents::mapFilled, PlayerMapFilledEvent.class);
        bridge.<Events.WorldSave>on(Events.WorldSave.NUMBER,
                e -> EventBridge.call(e, new WorldSaveEvent(Live.worlds().byId(e.w()))), WorldSaveEvent.class);
        bridge.on(Events.HostReport.NUMBER, HostReports::answer);
        bridge.always(Events.HostReport.NUMBER);
        bridge.on(Events.TickEnd.NUMBER, ServerEvents::tickEnded, ServerTickEndEvent.class);
    }

    static void tickBegins(int tick) {
        if (EventBridge.hasListener(ServerTickStartEvent.getHandlerList())) {
            Bukkit.getPluginManager().callEvent(new ServerTickStartEvent(tick));
        }
    }

    private static void tickEnded(Events.TickEnd e) {
        EventBridge.call(e, new ServerTickEndEvent((int) e.tick(), e.took() / NANOS_PER_MILLI, e.left()));
    }

    private static void mapFilled(Events.MapFill e) {
        PlayerMapFilledEvent event = new PlayerMapFilledEvent(Wire.player(e.p()), Wire.item(e.it()), Wire.item(e.made()));
        EventBridge.call(e, event);
        Item made = Stacks.toWire(event.getCreatedMap());
        if (!Wire.same(made, e.made())) {
            e.made(made);
        }
    }

    private static void preLogin(Events.AsyncPlayerPreLogin e) {
        InetSocketAddress address = Addresses.parse(e.address());
        PlayerProfile profile = Profiles.fromWire(e.profile());
        HostGuest.Login connection = HostGuest.login(e.id(), profile, e.address(), e.host(), e.transferred());
        AsyncPlayerPreLoginEvent event;
        try {
            event = (AsyncPlayerPreLoginEvent) PRE_LOGIN.invokeExact(e.profile().name(), address.getAddress(),
                    address.getAddress(), (SocketAddress) address, e.profile().id(), e.transferred(), profile, e.host(),
                    (PlayerLoginConnection) connection);
        } catch (Throwable failure) {
            throw Failures.unchecked(failure);
        }
        if (e.result() != Admission.ALLOWED.ordinal()) {
            event.disallow(LOGINS[e.result()], Wire.text(e.kick()));
        }
        EventBridge.call(e, event);
        connection.over();
        if (connection.refusal() != null) {
            event.disallow(AsyncPlayerPreLoginEvent.Result.KICK_OTHER, connection.refusal());
        }
        if (EventBridge.hasListener(PlayerPreLoginEvent.getHandlerList())) {
            askOldest(event);
        }
        if (event.getLoginResult() != LOGINS[e.result()]) {
            e.result(Enums.number(LOGINS, event.getLoginResult()));
        }
        if (event.getLoginResult() != AsyncPlayerPreLoginEvent.Result.ALLOWED) {
            e.kick(Wire.text(event.kickMessage()));
        }
        Profile now = Profiles.toWire(event.getPlayerProfile());
        if (!now.equals(e.profile())) {
            e.profile(now);
        }
    }

    /** The first event of this kind belongs on the server thread. */
    @SuppressWarnings("deprecation")
    private static void askOldest(AsyncPlayerPreLoginEvent now) {
        PlayerPreLoginEvent event = new PlayerPreLoginEvent(now.getName(), now.getAddress(), now.getUniqueId());
        if (now.getLoginResult() != AsyncPlayerPreLoginEvent.Result.ALLOWED) {
            event.disallow(PlayerPreLoginEvent.Result.valueOf(now.getLoginResult().name()), now.kickMessage());
        }
        EventBridge.callOnServerThread(event);
        if (event.getResult() == PlayerPreLoginEvent.Result.ALLOWED) {
            now.allow();
        } else {
            now.disallow(AsyncPlayerPreLoginEvent.Result.valueOf(event.getResult().name()), event.kickMessage());
        }
    }

    private static void complete(Events.AsyncTabComplete e) {
        CommandSender sender = LiveModule.senderOf(e.sender());
        if (sender == null) { // left meanwhile
            return;
        }
        Location at = sender instanceof Entity entity ? entity.getLocation() : null;
        AsyncTabCompleteEvent event = new AsyncTabCompleteEvent(
                sender, new ArrayList<>(e.list()), e.line(), e.line().startsWith("/"), at);
        event.setHandled(e.done());
        EventBridge.call(e, event);
        if (event.isHandled() != e.done()) {
            e.done(event.isHandled());
        }
        List<AsyncTabCompleteEvent.Completion> words = event.completions();
        List<String> names = words.stream().map(AsyncTabCompleteEvent.Completion::suggestion).toList();
        if (!names.equals(e.list())) {
            e.list(names);
        }
        if (words.stream().anyMatch(word -> word.tooltip() != null)) {
            e.tips(words.stream().map(word -> tip(word.tooltip())).toList());
        }
    }

    private static byte[] tip(Component tooltip) {
        return Wire.text(tooltip == null ? Component.empty() : tooltip);
    }

    /** What clients show beside words is a component here and a message for the library that reads commands. */
    private static void words(Events.WordsSend e) {
        StringRange range = StringRange.between(e.start(), e.start() + e.length());
        List<Suggestion> list = new ArrayList<>(e.list().size());
        for (int i = 0; i < e.list().size(); i++) {
            Component tooltip = i < e.tips().size() ? Wire.text(e.tips().get(i)) : Component.empty();
            list.add(new Suggestion(range, e.list().get(i), tooltip.equals(Component.empty()) ? null
                    : MessageComponentSerializer.message().serialize(tooltip)));
        }
        List<Suggestion> before = List.copyOf(list);
        Suggestions words = new Suggestions(range, list);
        AsyncPlayerSendSuggestionsEvent event = new AsyncPlayerSendSuggestionsEvent(Wire.player(e.p()), words, e.line());
        if (!EventBridge.call(e, event) || event.getSuggestions() == words && list.equals(before)) {
            return;
        }
        Suggestions now = event.getSuggestions();
        e.start(now.getRange().getStart());
        e.length(now.getRange().getLength());
        e.list(now.getList().stream().map(Suggestion::getText).toList());
        e.tips(now.getList().stream().map(word -> tip(word.getTooltip() == null
                ? null : MessageComponentSerializer.message().deserialize(word.getTooltip()))).toList());
    }

    private static void unknown(Events.UnknownCommand e) {
        Component message = Wire.text(e.message());
        UnknownCommandEvent event =
                new UnknownCommandEvent(CommandSource.of(LiveModule.senderOf(e.sender())), e.line(), message);
        EventBridge.call(e, event);
        if (event.message() != message) {
            e.message(Wire.text(event.message()));
        }
    }

    /** Somebody who looks at the server list. */
    public static final class ClientTraits {
        private record Client(InetSocketAddress address, String host, int protocol) {}

        private ClientTraits() {}

        private static Client client(Object self) {
            return HostObject.stateOf(self);
        }

        public static InetSocketAddress getAddress(Object self) {
            return client(self).address;
        }

        public static InetSocketAddress getSocketAddress(Object self) {
            return client(self).address;
        }

        public static int getProtocolVersion(Object self) {
            return client(self).protocol;
        }

        public static InetSocketAddress getVirtualHost(Object self) {
            String host = client(self).host;
            return host.isEmpty() ? null : InetSocketAddress.createUnresolved(host, Bukkit.getPort());
        }
    }

    /** Always runs, because only the host knows the plugins. */
    private static void query(Events.ServerQuery e) {
        String motd = LegacyComponentSerializer.legacySection().serialize(Wire.text(e.motd()));
        String software = Bukkit.getName() + " on " + Bukkit.getBukkitVersion();
        Collection<PluginInformation> plugins = !e.listed() ? List.of() : Arrays.stream(Bukkit.getPluginManager().getPlugins())
                .map(plugin -> PluginInformation.of(plugin.getName(), plugin.getPluginMeta().getVersion())).toList();
        if (EventBridge.hasListener(GS4QueryEvent.getHandlerList())) {
            QueryResponse usual = QueryResponse.builder().motd(motd).gameVersion(e.version()).map(e.map())
                    .currentPlayers(e.online()).maxPlayers(e.max()).hostname(e.host()).port(Math.clamp(e.port_(), 1, LAST_PORT)).players(e.names())
                    .serverVersion(software).plugins(plugins).build();
            GS4QueryEvent event = new GS4QueryEvent(e.full() ? QueryType.FULL : QueryType.BASIC,
                    Addresses.parse(e.address()).getAddress(), usual);
            Bukkit.getPluginManager().callEvent(event);
            QueryResponse answer = event.getResponse();
            motd = answer.getMotd();
            software = answer.getServerVersion();
            plugins = answer.getPlugins();
            e.version(answer.getGameVersion());
            e.map(answer.getMap());
            e.online(answer.getCurrentPlayers());
            e.max(answer.getMaxPlayers());
            e.host(answer.getHostname());
            e.port_(answer.getPort());
            e.names(List.copyOf(answer.getPlayers()));
        }
        e.line(motd);
        e.software(software);
        e.plugins(plugins.stream().map(plugin -> (plugin.getName() + ' ' + plugin.getVersion()).replace(';', ',')).toList());
    }

    private static void ping(Events.ServerListPing e) {
        StatusClient client = HostContext.current().synthesizer().create(StatusClient.class.getName(),
                new ClientTraits.Client(Addresses.parse(e.address()), e.host(), e.client()), ClientTraits.class.getName());
        Component motd = Wire.text(e.motd());
        CachedServerIcon icon = HostIcon.of(e.icon());
        String version = e.version().isEmpty() ? Bukkit.getName() + ' ' + Bukkit.getMinecraftVersion() : e.version();
        PaperServerListPingEvent event;
        try {
            event = (PaperServerListPingEvent) PING.invokeExact(client, motd, e.online(), e.max(),
                    version, e.protocol(), icon, ((LiveServer) Bukkit.getServer()).getContact());
        } catch (Throwable failure) {
            throw Failures.unchecked(failure);
        }
        for (Profile player : e.sample()) {
            event.getListedPlayers().add(new PaperServerListPingEvent.ListedPlayerInfo(player.name(), player.id()));
        }
        Bukkit.getPluginManager().callEvent(event);
        if (event.isCancelled()) {
            e.hidden(true);
        }
        if (!version.equals(event.getVersion())) {
            e.version(event.getVersion());
        }
        if (event.getProtocolVersion() != e.protocol()) {
            e.protocol(event.getProtocolVersion());
        }
        if (event.getServerIcon() != icon) {
            e.icon(HostIcon.bytesOf(event.getServerIcon()));
        }
        List<Profile> sample = event.getListedPlayers().stream()
                .map(player -> new Profile(player.id(), player.name(), List.of())).toList();
        if (!sample.equals(e.sample())) {
            e.sample(sample);
        }
        if (event.motd() != motd) {
            e.motd(Wire.text(event.motd()));
        }
        if (event.getMaxPlayers() != e.max()) {
            e.max(event.getMaxPlayers());
        }
        int online = event.shouldHidePlayers() ? UNTOLD : event.getNumPlayers();
        if (online != e.online()) {
            e.online(online);
        }
    }
}
