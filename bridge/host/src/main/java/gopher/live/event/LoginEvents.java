package gopher.live.event;

import com.destroystokyo.paper.event.player.PlayerConnectionCloseEvent;
import com.destroystokyo.paper.event.profile.ProfileWhitelistVerifyEvent;
import gopher.gen.Admission;
import gopher.gen.Events;
import gopher.live.Enums;
import gopher.live.Live;
import gopher.live.player.HostGuest;
import gopher.live.player.HostPlayer;
import gopher.live.world.Places;
import gopher.synth.Constructors;
import gopher.value.profile.Profiles;
import io.papermc.paper.event.connection.PlayerConnectionValidateLoginEvent;
import io.papermc.paper.event.connection.configuration.AsyncPlayerConnectionConfigureEvent;
import io.papermc.paper.event.player.AsyncPlayerSpawnLocationEvent;
import io.papermc.paper.event.player.PlayerServerFullCheckEvent;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodType;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.SocketAddress;
import java.util.UUID;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.event.player.PlayerLoginEvent;
import org.bukkit.inventory.MainHand;

/** Whether somebody may join, until he is in the world. */
final class LoginEvents {
    private static final PlayerLoginEvent.Result[] LOGINS =
            Enums.table(PlayerLoginEvent.Result.class, Admission.values(), PlayerLoginEvent.Result.KICK_OTHER);
    /** The address has changed its type. */
    private static final MethodHandle CLOSED = Constructors.of(MethodType.methodType(PlayerConnectionCloseEvent.class,
            UUID.class, String.class, InetAddress.class, SocketAddress.class, boolean.class));

    private LoginEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.PlayerLogin.NUMBER, LoginEvents::login, PlayerLoginEvent.class, ProfileWhitelistVerifyEvent.class,
                PlayerServerFullCheckEvent.class, PlayerConnectionValidateLoginEvent.class);
        bridge.on(Events.PlayerConfigured.NUMBER, LoginEvents::configured, AsyncPlayerConnectionConfigureEvent.class,
                AsyncPlayerSpawnLocationEvent.class);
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
    private static void configured(Events.PlayerConfigured e) {
        HostGuest.Configuration connection =
                HostGuest.configuration(Profiles.fromWire(e.profile()), e.address(), e.host(), e.transferred())
                        .with(e.locale(), e.left() ? MainHand.LEFT : MainHand.RIGHT, e.view());
        if (EventBridge.hasListener(AsyncPlayerConnectionConfigureEvent.getHandlerList())) {
            EventBridge.call(e, new AsyncPlayerConnectionConfigureEvent(connection));
        }
        if (connection.isConnected() && EventBridge.hasListener(AsyncPlayerSpawnLocationEvent.getHandlerList())) {
            Location at = Wire.location(e.at());
            AsyncPlayerSpawnLocationEvent event = new AsyncPlayerSpawnLocationEvent(connection, at.clone(), e.fresh());
            EventBridge.call(e, event);
            if (event.getSpawnLocation().getWorld() != null && !event.getSpawnLocation().equals(at)) {
                e.at(Places.toWire(event.getSpawnLocation()));
            }
        }
        if (connection.refusal() != null) {
            e.kick(Wire.text(connection.refusal()));
        }
    }

    static void closed(HostPlayer player) {
        if (!EventBridge.hasListener(PlayerConnectionCloseEvent.getHandlerList())) {
            return;
        }
        InetSocketAddress address = player.getAddress();
        try {
            Bukkit.getPluginManager().callEvent((PlayerConnectionCloseEvent) CLOSED.invokeExact(
                    player.getUniqueId(), player.getName(), address.getAddress(), (SocketAddress) address, false));
        } catch (Throwable e) {
            throw Failures.unchecked(e);
        }
    }
}
