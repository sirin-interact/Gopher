package gopher.live.player;

import com.destroystokyo.paper.ClientOption;
import gopher.boot.HostContext;
import gopher.live.Live;
import io.papermc.paper.connection.PlayerGameConnection;
import java.net.InetSocketAddress;
import java.net.SocketAddress;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.CompletableFuture;
import net.kyori.adventure.text.Component;
import org.bukkit.NamespacedKey;
import org.bukkit.ServerLinks;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;

/** The connection of a player who is in the game. */
public abstract class HostConnection implements PlayerGameConnection {
    static final String CLASS = "io.papermc.paper.connection.PaperPlayerGameConnection";

    private HostPlayer player;

    static HostConnection of(HostPlayer player) {
        HostConnection connection = HostContext.current().synthesizer().create(CLASS);
        connection.player = player;
        return connection;
    }

    @Override
    public Player getPlayer() {
        return player;
    }

    @Override
    public void disconnect(Component reason) {
        player.kick(reason);
    }

    @Override
    public boolean isConnected() {
        return Live.players().isCurrent(player);
    }

    @Override
    public boolean isTransferred() {
        return player.isTransferred();
    }

    @Override
    public <T> T getClientOption(ClientOption<T> option) {
        return player.getClientOption(option);
    }

    @Override
    public SocketAddress getAddress() {
        return player.getAddress();
    }

    @Override
    public InetSocketAddress getClientAddress() {
        return player.getAddress();
    }

    @Override
    public InetSocketAddress getVirtualHost() {
        return player.getVirtualHost();
    }

    @Override
    public InetSocketAddress getHAProxyAddress() {
        return player.getHAProxyAddress();
    }

    @Override
    public String getClientBrandName() {
        return player.getClientBrandName();
    }

    @Override
    public CompletableFuture<byte[]> retrieveCookie(NamespacedKey key) {
        return player.retrieveCookie(key);
    }

    @Override
    public void storeCookie(NamespacedKey key, byte[] value) {
        player.storeCookie(key, value);
    }

    @Override
    public void transfer(String host, int port) {
        player.transfer(host, port);
    }

    @Override
    public void sendLinks(ServerLinks links) {
        player.sendLinks(links);
    }

    @Override
    public void sendReportDetails(Map<String, String> details) {
        if (isConnected()) {
            Others.details(player.getEntityId(), details);
        }
    }

    @Override
    public void reenterConfiguration() {
        player.change(core -> core.playerReconfigure(player.getEntityId()));
    }

    @Override
    public void sendPluginMessage(Plugin source, String channel, byte[] message) {
        player.sendPluginMessage(source, channel, message);
    }

    @Override
    public Set<String> getListeningPluginChannels() {
        return player.getListeningPluginChannels();
    }
}
