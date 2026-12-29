package gopher.live.player;

import com.destroystokyo.paper.ClientOption;
import gopher.boot.HostContext;
import io.papermc.paper.connection.PlayerGameConnection;
import java.net.InetSocketAddress;
import java.net.SocketAddress;
import java.util.Set;
import net.kyori.adventure.text.Component;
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
        return player.isOnline();
    }

    @Override
    public boolean isTransferred() {
        return false;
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
    public void sendPluginMessage(Plugin source, String channel, byte[] message) {
        player.sendPluginMessage(source, channel, message);
    }

    @Override
    public Set<String> getListeningPluginChannels() {
        return player.getListeningPluginChannels();
    }
}
