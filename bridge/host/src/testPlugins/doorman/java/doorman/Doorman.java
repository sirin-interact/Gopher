package doorman;

import com.destroystokyo.paper.ClientOption;
import com.destroystokyo.paper.event.brigadier.AsyncPlayerSendCommandsEvent;
import com.destroystokyo.paper.event.player.PlayerConnectionCloseEvent;
import com.destroystokyo.paper.event.profile.ProfileWhitelistVerifyEvent;
import io.papermc.paper.connection.PlayerConfigurationConnection;
import io.papermc.paper.connection.PlayerConnection;
import io.papermc.paper.connection.PlayerGameConnection;
import io.papermc.paper.connection.PlayerLoginConnection;
import io.papermc.paper.event.connection.PlayerConnectionValidateLoginEvent;
import io.papermc.paper.event.connection.configuration.AsyncPlayerConnectionConfigureEvent;
import io.papermc.paper.event.connection.configuration.PlayerConnectionInitialConfigureEvent;
import io.papermc.paper.event.connection.configuration.PlayerConnectionReconfigureEvent;
import io.papermc.paper.event.player.AsyncPlayerSpawnLocationEvent;
import io.papermc.paper.event.player.PlayerCustomClickEvent;
import io.papermc.paper.event.player.PlayerServerFullCheckEvent;
import java.lang.reflect.Method;
import java.net.InetSocketAddress;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.TimeUnit;
import net.kyori.adventure.text.Component;
import org.bukkit.NamespacedKey;
import org.bukkit.ServerLinks;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.player.AsyncPlayerPreLoginEvent;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.event.player.PlayerKickEvent;
import org.bukkit.event.player.PlayerLinksSendEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.event.server.ServerListPingEvent;
import org.bukkit.plugin.java.JavaPlugin;

/** Decides about players before they are in the world. */
public final class Doorman extends JavaPlugin implements Listener {
    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
        getServer().getMessenger().registerOutgoingPluginChannel(this, Talk.CHANNEL);
        getServer().getMessenger().registerIncomingPluginChannel(this, Talk.CHANNEL, new Talk.Ear(this::say));
    }

    private void say(String text) {
        getLogger().info(text + (getServer().isPrimaryThread() ? "" : " aside"));
    }

    /** A proxy in front of the server speaks for the clients behind it. */
    private void through(String step, PlayerConnection connection) {
        InetSocketAddress proxy = connection.getHAProxyAddress();
        if (proxy != null) {
            say(step + " through " + proxy.getHostString() + ":" + proxy.getPort() + " for " + connection.getClientAddress().getHostString());
        }
    }

    @EventHandler
    public void onWhitelist(ProfileWhitelistVerifyEvent event) {
        if ("Friend".equals(event.getPlayerProfile().getName())) {
            say("Friend was listed: " + event.isWhitelisted());
            event.setWhitelisted(true);
        }
    }

    @EventHandler
    public void onPing(ServerListPingEvent event) throws ReflectiveOperationException {
        for (Method method : event.getClass().getMethods()) {
            if (method.getName().equals("getContact")) { // new in 26.4.1
                say("ask " + method.invoke(event) + " about the server");
            }
        }
    }

    @EventHandler
    public void onFull(PlayerServerFullCheckEvent event) {
        if ("Owner".equals(event.getPlayerProfile().getName())) {
            say("room for Owner: " + event.isAllowed());
            event.allow(true);
        }
    }

    /** A client that was sent here from elsewhere may bring something along. */
    @EventHandler
    public void onKnock(AsyncPlayerPreLoginEvent event) throws Exception {
        through("early", event.getConnection());
        if (event.getName().equals("Traveller")) {
            byte[] seal = ((PlayerLoginConnection) event.getConnection()).retrieveCookie(new NamespacedKey(this, "seal")).get(1, TimeUnit.MINUTES);
            say("Traveller shows " + (seal == null ? "nothing" : new String(seal, StandardCharsets.UTF_8)));
        }
    }

    @EventHandler
    public void onLogin(PlayerConnectionValidateLoginEvent event) {
        PlayerLoginConnection connection = (PlayerLoginConnection) event.getConnection();
        through("late", connection);
        String name = connection.getAuthenticatedProfile().getName();
        say(name + " knocks from " + connection.getClientAddress().getHostString() + " at " + connection.getVirtualHost().getHostString()
                + ", allowed: " + event.isAllowed());
        if (name.equals("Rogue")) {
            event.kickMessage(Component.text("Not under this name"));
        }
    }

    @EventHandler
    public void onConfigure(AsyncPlayerConnectionConfigureEvent event) throws InterruptedException {
        through("guest", event.getConnection());
        String name = event.getConnection().getProfile().getName();
        say(name + " gets ready, speaks " + event.getConnection().getClientOption(ClientOption.LOCALE));
        if (name.equals("Slow")) {
            event.getConnection().disconnect(Component.text("Come back later"));
            Thread.sleep(500);
        } else if (name.equals("Nomad")) {
            event.getConnection().transfer("next.example", 25566);
            Thread.sleep(500);
        } else if (name.equals("Traveller")) {
            Talk.with(event.getConnection(), this, this::say);
        }
    }

    @EventHandler
    public void onBegin(PlayerConnectionInitialConfigureEvent event) {
        if ("Traveller".equals(event.getConnection().getProfile().getName())) {
            say("Traveller comes");
        }
    }

    @EventHandler
    public void onLinks(PlayerLinksSendEvent event) {
        ServerLinks.ServerLink bugs = event.getLinks().getLink(ServerLinks.Type.REPORT_BUG);
        say("links with " + (bugs == null ? "nothing" : bugs.getUrl() + " " + bugs.getDisplayName()));
        event.getLinks().addLink("Map", URI.create("https://map.example"));
    }

    @EventHandler
    public void onReturn(PlayerConnectionReconfigureEvent event) {
        PlayerConfigurationConnection connection = event.getConnection();
        say(connection.getProfile().getName() + " is back, online: " + (getServer().getPlayer(connection.getProfile().getId()) != null));
        getServer().getScheduler().runTaskLater(this, () -> {
            say("goes on, connected: " + connection.isConnected());
            connection.completeReconfiguration();
        }, 20);
    }

    @EventHandler
    public void onClick(PlayerCustomClickEvent event) {
        Talk.clicked(event);
        if (event.getCommonConnection() instanceof PlayerGameConnection game) {
            say(game.getPlayer().getName() + " clicks " + event.getIdentifier().asString());
        }
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        Player player = getServer().getPlayerExact(arguments[0]);
        if (label.equals("show")) {
            Show.to(player, getServer().getPlayerExact(arguments[1]), this::say);
            return true;
        }
        PlayerGameConnection connection = player.getConnection();
        connection.retrieveCookie(new NamespacedKey(this, "seal")).thenAccept(value -> {
            say("cookie of " + player.getName() + ": " + (value == null ? "none" : new String(value, StandardCharsets.UTF_8)));
            if (arguments.length > 1) {
                player.transfer(arguments[1], 25567);
            } else {
                connection.reenterConfiguration();
            }
        });
        player.storeCookie(new NamespacedKey(this, "seal"), "wax".getBytes(StandardCharsets.UTF_8));
        return true;
    }

    @EventHandler
    public void onPlace(AsyncPlayerSpawnLocationEvent event) {
        say(event.getConnection().getProfile().getName() + " begins, new: " + event.isNewPlayer());
        event.setSpawnLocation(event.getSpawnLocation().set(100.5, -60, 100.5));
    }

    @EventHandler
    public void onCommands(AsyncPlayerSendCommandsEvent<?> event) {
        if (event.isAsynchronous() || !event.hasFiredAsync()) {
            event.getCommandNode().getChildren().removeIf(node -> node.getName().endsWith("random"));
        }
    }

    @EventHandler
    public void onJoin(PlayerJoinEvent event) {
        through("player", event.getPlayer().getConnection());
        if (event.getPlayer().getName().equals("Traveller")) {
            say("Traveller listens in the game to " + event.getPlayer().getListeningPluginChannels());
        }
    }

    @EventHandler
    public void onKick(PlayerKickEvent event) {
        say(event.getPlayer().getName() + " is sent away for " + event.getCause());
    }

    @EventHandler
    public void onQuit(PlayerQuitEvent event) {
        say(event.getPlayer().getName() + " leaves, " + event.getReason());
    }

    @EventHandler
    public void onClose(PlayerConnectionCloseEvent event) {
        say(event.getPlayerName() + " has gone, " + event.getIpAddress().getHostAddress());
    }
}
