package gopher.live.player;

import com.destroystokyo.paper.ClientOption;
import com.destroystokyo.paper.profile.PlayerProfile;
import gopher.boot.HostContext;
import gopher.value.nbt.Compound;
import io.papermc.paper.connection.PlayerConfigurationConnection;
import io.papermc.paper.connection.PlayerConnection;
import io.papermc.paper.connection.PlayerLoginConnection;
import java.net.InetSocketAddress;
import java.net.SocketAddress;
import java.util.Set;
import net.kyori.adventure.audience.Audience;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.inventory.MainHand;

/** The connection of somebody who is not in the game yet. It lives as long as the event that shows it. */
public abstract class HostGuest implements PlayerConnection {
    static final String LOGIN = "io.papermc.paper.connection.PaperPlayerLoginConnection";
    static final String CONFIGURATION = "io.papermc.paper.connection.PaperPlayerConfigurationConnection";

    private PlayerProfile profile;
    private InetSocketAddress address;
    private String host;
    private boolean transferred;
    private volatile Component refusal;

    public static Login login(PlayerProfile profile, String address, String host, boolean transferred) {
        return fill(HostContext.current().synthesizer().create(LOGIN), profile, address, host, transferred);
    }

    public static Configuration configuration(PlayerProfile profile, String address, String host, boolean transferred) {
        return fill(HostContext.current().synthesizer().create(CONFIGURATION), profile, address, host, transferred);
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
        int colon = host.lastIndexOf(':');
        return host.isEmpty() ? null : colon < 0 ? InetSocketAddress.createUnresolved(host, Bukkit.getPort())
                : InetSocketAddress.createUnresolved(host.substring(0, colon), Integer.parseInt(host.substring(colon + 1)));
    }

    @Override
    public InetSocketAddress getHAProxyAddress() {
        return null;
    }

    /** While the server decides who may join. */
    public abstract static class Login extends HostGuest implements PlayerLoginConnection {
        @Override
        public PlayerProfile getAuthenticatedProfile() {
            return ((HostGuest) this).profile;
        }

        @Override
        public PlayerProfile getUnsafeProfile() {
            return ((HostGuest) this).profile;
        }
    }

    /** Before the player comes into the world. */
    public abstract static class Configuration extends HostGuest implements PlayerConfigurationConnection {
        private String locale;
        private MainHand hand;
        private int view;

        public Configuration with(String locale, MainHand hand, int view) {
            this.locale = locale;
            this.hand = hand;
            this.view = view;
            return this;
        }

        @Override
        public PlayerProfile getProfile() {
            return ((HostGuest) this).profile;
        }

        @Override
        public <T> T getClientOption(ClientOption<T> option) {
            return ClientOptions.find(option, locale, hand, view, Compound.EMPTY);
        }

        @Override
        public Audience getAudience() {
            return Audience.empty();
        }

        @Override
        public void clearChat() {}

        @Override
        public void completeReconfiguration() {}

        @Override
        public Set<String> getListeningPluginChannels() {
            return Set.of();
        }
    }
}
