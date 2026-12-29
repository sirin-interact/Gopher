package doorman;

import com.destroystokyo.paper.ClientOption;
import com.destroystokyo.paper.event.brigadier.AsyncPlayerSendCommandsEvent;
import com.destroystokyo.paper.event.player.PlayerConnectionCloseEvent;
import com.destroystokyo.paper.event.profile.ProfileWhitelistVerifyEvent;
import io.papermc.paper.connection.PlayerLoginConnection;
import io.papermc.paper.event.connection.PlayerConnectionValidateLoginEvent;
import io.papermc.paper.event.connection.configuration.AsyncPlayerConnectionConfigureEvent;
import io.papermc.paper.event.player.AsyncPlayerSpawnLocationEvent;
import io.papermc.paper.event.player.PlayerServerFullCheckEvent;
import net.kyori.adventure.text.Component;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.plugin.java.JavaPlugin;

/** Decides about players before they are in the world. */
public final class Doorman extends JavaPlugin implements Listener {
    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
    }

    private void say(String text) {
        getLogger().info(text + (getServer().isPrimaryThread() ? "" : " aside"));
    }

    @EventHandler
    public void onWhitelist(ProfileWhitelistVerifyEvent event) {
        if ("Friend".equals(event.getPlayerProfile().getName())) {
            say("Friend was listed: " + event.isWhitelisted());
            event.setWhitelisted(true);
        }
    }

    @EventHandler
    public void onFull(PlayerServerFullCheckEvent event) {
        if ("Owner".equals(event.getPlayerProfile().getName())) {
            say("room for Owner: " + event.isAllowed());
            event.allow(true);
        }
    }

    @EventHandler
    public void onLogin(PlayerConnectionValidateLoginEvent event) {
        PlayerLoginConnection connection = (PlayerLoginConnection) event.getConnection();
        String name = connection.getAuthenticatedProfile().getName();
        say(name + " knocks from " + connection.getClientAddress().getHostString() + " at " + connection.getVirtualHost().getHostString()
                + ", allowed: " + event.isAllowed());
        if (name.equals("Rogue")) {
            event.kickMessage(Component.text("Not under this name"));
        }
    }

    @EventHandler
    public void onConfigure(AsyncPlayerConnectionConfigureEvent event) throws InterruptedException {
        String name = event.getConnection().getProfile().getName();
        say(name + " gets ready, speaks " + event.getConnection().getClientOption(ClientOption.LOCALE));
        if (name.equals("Slow")) {
            Thread.sleep(500);
            event.getConnection().disconnect(Component.text("Come back later"));
        }
    }

    @EventHandler
    public void onPlace(AsyncPlayerSpawnLocationEvent event) {
        say(event.getConnection().getProfile().getName() + " begins, new: " + event.isNewPlayer());
        event.setSpawnLocation(event.getSpawnLocation().set(100.5, -60, 100.5));
    }

    @EventHandler
    public void onCommands(AsyncPlayerSendCommandsEvent<?> event) {
        if (event.isAsynchronous() || !event.hasFiredAsync()) {
            event.getCommandNode().getChildren().removeIf(node -> node.getName().endsWith("teammsg"));
        }
    }

    @EventHandler
    public void onQuit(PlayerQuitEvent event) {
        say(event.getPlayer().getName() + " leaves");
    }

    @EventHandler
    public void onClose(PlayerConnectionCloseEvent event) {
        say(event.getPlayerName() + " has gone, " + event.getIpAddress().getHostAddress());
    }
}
