package gopher.live.event;

import com.destroystokyo.paper.event.player.PlayerConnectionCloseEvent;
import com.destroystokyo.paper.event.player.PlayerHandshakeEvent;
import com.destroystokyo.paper.event.profile.ProfileWhitelistVerifyEvent;
import gopher.gen.Admission;
import gopher.gen.Events;
import gopher.gen.PackStatus;
import gopher.live.Enums;
import gopher.live.Live;
import gopher.live.player.HostGuest;
import gopher.live.player.HostLinks;
import gopher.live.player.HostPlayer;
import gopher.live.world.Places;
import gopher.synth.Constructors;
import gopher.value.data.DialogCallbacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import io.papermc.paper.event.connection.PlayerConnectionValidateLoginEvent;
import io.papermc.paper.event.connection.configuration.AsyncPlayerConnectionConfigureEvent;
import io.papermc.paper.event.connection.configuration.PlayerConnectionInitialConfigureEvent;
import io.papermc.paper.event.connection.configuration.PlayerConnectionReconfigureEvent;
import io.papermc.paper.event.player.AsyncPlayerSpawnLocationEvent;
import io.papermc.paper.event.player.PlayerCustomClickEvent;
import io.papermc.paper.event.player.PlayerServerFullCheckEvent;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodType;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.SocketAddress;
import java.nio.charset.StandardCharsets;
import java.util.Objects;
import java.util.UUID;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.resource.ResourcePackStatus;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.ServerLinks;
import org.bukkit.event.player.PlayerLinksSendEvent;
import org.bukkit.event.player.PlayerLoginEvent;
import org.bukkit.plugin.messaging.Messenger;

/** Whether somebody may join, until he is in the world. */
final class LoginEvents {
    private static final PlayerLoginEvent.Result[] LOGINS =
            Enums.table(PlayerLoginEvent.Result.class, Admission.values(), PlayerLoginEvent.Result.KICK_OTHER);
    private static final ResourcePackStatus[] PACKS =
            Enums.table(ResourcePackStatus.class, PackStatus.values(), ResourcePackStatus.DECLINED);
    /** The address has changed its type. */
    private static final MethodHandle CLOSED = Constructors.of(MethodType.methodType(PlayerConnectionCloseEvent.class,
            UUID.class, String.class, InetAddress.class, SocketAddress.class, boolean.class));

    private LoginEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.PlayerHandshake.NUMBER, LoginEvents::greeted, PlayerHandshakeEvent.class);
        bridge.on(Events.PlayerLogin.NUMBER, LoginEvents::login, PlayerLoginEvent.class, ProfileWhitelistVerifyEvent.class,
                PlayerServerFullCheckEvent.class, PlayerConnectionValidateLoginEvent.class);
        bridge.on(Events.GuestArrival.NUMBER, LoginEvents::arrived, PlayerConnectionInitialConfigureEvent.class,
                AsyncPlayerConnectionConfigureEvent.class, PlayerConnectionReconfigureEvent.class);
        bridge.on(Events.PlayerConfigured.NUMBER, LoginEvents::configured, AsyncPlayerSpawnLocationEvent.class);
        bridge.on(Events.LinksSend.NUMBER, LoginEvents::linked, PlayerLinksSendEvent.class);
        if (EventBridge.exists("io.papermc.paper.event.connection.configuration.PlayerCodeOfConductSendEvent")) {
            NewerLoginEvents.register(bridge);
        }
        bridge.on(Events.GuestGone.NUMBER, LoginEvents::gone, PlayerConnectionCloseEvent.class);
        bridge.on(Events.GuestClick.NUMBER, LoginEvents::clicked, PlayerCustomClickEvent.class);
        bridge.on(Events.GuestMessage.NUMBER, LoginEvents::heard);
        bridge.on(Events.GuestPack.NUMBER, LoginEvents::unpacked);
        bridge.on(Events.GuestSettings.NUMBER, LoginEvents::changed);
        bridge.on(Events.CookieAnswer.NUMBER, (Events.CookieAnswer e) -> Live.cookies().answered(e.who(), e.key(), e.data()));
    }

    /** Without a proxy that tells who the players are, nothing counts until a listener takes the refusal back. */
    private static void greeted(Events.PlayerHandshake e) {
        PlayerHandshakeEvent event = new PlayerHandshakeEvent(e.original(), e.from(), !e.forwarded());
        if (!EventBridge.call(e, event)) {
            return;
        }
        if (event.isFailed()) {
            e.refusal(Wire.text(Objects.requireNonNullElse(event.failMessage(), Component.empty())));
            return;
        }
        e.host(Objects.requireNonNullElse(event.getServerHostname(), ""));
        e.address(Objects.requireNonNullElse(event.getSocketAddressHostname(), ""));
        e.id(event.getUniqueId());
        e.props(Objects.requireNonNullElse(event.getPropertiesJson(), ""));
    }

    /** Each listener sees what the ones before it have decided. */
    private static void login(Events.PlayerLogin e) {
        HostPlayer player = Live.players().login(e.info());
        if (EventBridge.hasListener(ProfileWhitelistVerifyEvent.getHandlerList())) {
            whitelist(e, player);
        }
        if (EventBridge.hasListener(PlayerServerFullCheckEvent.getHandlerList())) {
            room(e, player);
        }
        if (EventBridge.hasListener(PlayerLoginEvent.getHandlerList())) {
            bukkit(e, player);
        }
        if (EventBridge.hasListener(PlayerConnectionValidateLoginEvent.getHandlerList())) {
            validate(e, player);
        }
        if (!is(e, Admission.ALLOWED)) {
            Live.players().refused(player);
        }
    }

    private static boolean is(Events.PlayerLogin e, Admission result) {
        return e.result() == result.ordinal();
    }

    private static void decide(Events.PlayerLogin e, Admission result, Component reason) {
        if (!is(e, result)) {
            e.result(result.ordinal());
        }
        if (result != Admission.ALLOWED) {
            e.kick(Wire.text(reason == null ? Component.empty() : reason));
        }
    }

    private static void whitelist(Events.PlayerLogin e, HostPlayer player) {
        boolean refused = is(e, Admission.KICKWHITELIST);
        if (!refused && !is(e, Admission.ALLOWED)) {
            return;
        }
        ProfileWhitelistVerifyEvent event = new ProfileWhitelistVerifyEvent(
                player.getPlayerProfile(), Bukkit.hasWhitelist(), !refused, player.isOp(), refused ? Wire.text(e.kick()) : null);
        EventBridge.call(e, event);
        if (event.isWhitelisted() == refused || refused) {
            decide(e, event.isWhitelisted() ? Admission.ALLOWED : Admission.KICKWHITELIST, event.kickMessage());
        }
    }

    private static void room(Events.PlayerLogin e, HostPlayer player) {
        boolean full = is(e, Admission.KICKFULL);
        if (!full && !is(e, Admission.ALLOWED)) {
            return;
        }
        PlayerServerFullCheckEvent event = new PlayerServerFullCheckEvent(
                player.getPlayerProfile(), full ? Wire.text(e.kick()) : Component.empty(), full);
        EventBridge.call(e, event);
        if (event.isAllowed() == full || full) {
            decide(e, event.isAllowed() ? Admission.ALLOWED : Admission.KICKFULL, event.kickMessage());
        }
    }

    private static void bukkit(Events.PlayerLogin e, HostPlayer player) {
        InetSocketAddress address = player.getAddress();
        PlayerLoginEvent event = new PlayerLoginEvent(player, e.host(), address.getAddress(), address.getAddress());
        if (!is(e, Admission.ALLOWED)) {
            event.disallow(LOGINS[e.result()], Wire.text(e.kick()));
        }
        Component message = event.kickMessage();
        EventBridge.call(e, event);
        if (event.getResult() != LOGINS[e.result()]) {
            e.result(Enums.number(LOGINS, event.getResult()));
        }
        if (!event.kickMessage().equals(message)) {
            e.kick(Wire.text(event.kickMessage()));
        }
    }

    private static void validate(Events.PlayerLogin e, HostPlayer player) {
        boolean allowed = is(e, Admission.ALLOWED);
        HostGuest.Login connection = HostGuest.login(player.getPlayerProfile(), e.info().address(), e.host(), false);
        PlayerConnectionValidateLoginEvent event =
                new PlayerConnectionValidateLoginEvent(connection, allowed ? null : Wire.text(e.kick()));
        EventBridge.call(e, event);
        if (connection.refusal() != null) {
            decide(e, Admission.KICKOTHER, connection.refusal());
        } else if (event.isAllowed()) {
            decide(e, Admission.ALLOWED, null);
        } else {
            decide(e, allowed ? Admission.KICKOTHER : Admission.values()[e.result()], event.getKickMessage());
        }
    }

    /** Runs beside the server thread, and the player waits for it. */
    private static void arrived(Events.GuestArrival e) {
        HostGuest.Configuration connection = Live.guests().meet(e.who());
        if (connection == null) {
            return;
        }
        if (e.again()) {
            if (EventBridge.hasListener(PlayerConnectionReconfigureEvent.getHandlerList())) {
                EventBridge.call(e, new PlayerConnectionReconfigureEvent(connection));
            } else {
                connection.completeReconfiguration();
            }
            return;
        }
        if (EventBridge.hasListener(PlayerConnectionInitialConfigureEvent.getHandlerList())) {
            EventBridge.call(e, new PlayerConnectionInitialConfigureEvent(connection));
        }
        if (connection.isConnected() && EventBridge.hasListener(AsyncPlayerConnectionConfigureEvent.getHandlerList())) {
            EventBridge.call(e, new AsyncPlayerConnectionConfigureEvent(connection));
        }
    }

    private static void linked(Events.LinksSend e) {
        ServerLinks links = HostLinks.of(e.links());
        EventBridge.call(e, new PlayerLinksSendEvent(Live.guests().meet(e.who()), links));
        e.links(HostLinks.toWire(links));
    }

    /** Runs beside the server thread as well. */
    private static void configured(Events.PlayerConfigured e) {
        HostGuest.Configuration connection = Live.guests().meet(e.who());
        if (connection == null) {
            return;
        }
        Location at = Wire.location(e.at());
        AsyncPlayerSpawnLocationEvent event = new AsyncPlayerSpawnLocationEvent(connection, at.clone(), e.fresh());
        EventBridge.call(e, event);
        if (event.getSpawnLocation().getWorld() != null && !event.getSpawnLocation().equals(at)) {
            e.at(Places.toWire(event.getSpawnLocation()));
        }
        if (connection.refusal() != null) {
            e.kick(Wire.text(connection.refusal()));
        }
    }

    private static void gone(Events.GuestGone e) {
        HostGuest.Configuration connection = Live.guests().part(e.who(), e.joined());
        if (!e.joined()) {
            closed(connection.uniqueId(), e.who().profile().name(), connection.getClientAddress());
        }
    }

    private static void clicked(Events.GuestClick e) {
        HostGuest.Configuration connection = Live.guests().find(e.id());
        Object payload = e.data() == null || e.data().length == 0 ? null : NbtReader.network(e.data());
        if (connection != null && !DialogCallbacks.run(e.key(), payload instanceof Compound answers ? answers : Compound.EMPTY, connection)
                && EventBridge.hasListener(PlayerCustomClickEvent.getHandlerList())) {
            EventBridge.call(e, new CustomClick(Key.key(e.key()), connection, payload));
        }
    }

    private static void heard(Events.GuestMessage e) {
        HostGuest.Configuration connection = Live.guests().find(e.id());
        if (connection == null) {
            return;
        }
        switch (e.channel()) {
            case PlayerEvents.REGISTER, PlayerEvents.UNREGISTER -> {
                for (String channel : new String(e.data(), StandardCharsets.UTF_8).split("\0")) {
                    connection.listens(channel, e.channel().equals(PlayerEvents.REGISTER));
                }
            }
            case "minecraft:brand" -> {}
            default -> {
                if (e.channel().length() <= Messenger.MAX_CHANNEL_SIZE) {
                    Bukkit.getMessenger().dispatchIncomingMessage(connection, e.channel(), e.data());
                }
            }
        }
    }

    private static void unpacked(Events.GuestPack e) {
        Live.guests().unpacked(e.id(), e.pack(), PACKS[e.status()]);
    }

    private static void changed(Events.GuestSettings e) {
        HostGuest.Configuration connection = Live.guests().find(e.id());
        if (connection != null) {
            connection.settings(e.locale(), e.left(), e.view());
        }
    }

    static void closed(HostPlayer player) {
        closed(player.getUniqueId(), player.getName(), player.getAddress());
    }

    private static void closed(UUID id, String name, InetSocketAddress address) {
        if (!EventBridge.hasListener(PlayerConnectionCloseEvent.getHandlerList())) {
            return;
        }
        try {
            Bukkit.getPluginManager().callEvent((PlayerConnectionCloseEvent) CLOSED.invokeExact(
                    id, name, address.getAddress(), (SocketAddress) address, false));
        } catch (Throwable e) {
            throw Failures.unchecked(e);
        }
    }
}
