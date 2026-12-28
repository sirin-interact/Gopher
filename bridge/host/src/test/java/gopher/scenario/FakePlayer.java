package gopher.scenario;

import com.destroystokyo.paper.profile.PlayerProfile;
import gopher.boot.HostContext;
import gopher.boot.HostSender;
import gopher.value.profile.Profiles;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.util.Locale;
import java.util.UUID;
import java.util.logging.Logger;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import org.bukkit.Bukkit;
import org.bukkit.GameMode;
import org.bukkit.Location;
import org.bukkit.Server;
import org.bukkit.World;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.HumanEntity;
import org.bukkit.entity.Player;
import org.bukkit.event.player.AsyncPlayerPreLoginEvent;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.event.player.PlayerLoginEvent;
import org.bukkit.permissions.PermissibleBase;

/** A player whose messages end up in the log. */
public abstract class FakePlayer extends HostSender implements HumanEntity {
    private static final Logger CHAT = Logger.getLogger("chat");

    private UUID id;
    private String name;
    private boolean op;
    private Location location;

    /** Logs a player in the way the core does. Returns null when a plugin refuses. */
    @SuppressWarnings("deprecation")
    public static Player join(FakeServer server, String name) throws InterruptedException {
        UUID id = UUID.nameUUIDFromBytes(name.getBytes(StandardCharsets.UTF_8));
        InetAddress address = InetAddress.getLoopbackAddress();
        AsyncPlayerPreLoginEvent early = new AsyncPlayerPreLoginEvent(
                name, address, address, id, false, Profiles.of(id, name));
        Thread authenticator = new Thread(() -> server.getPluginManager().callEvent(early), "Authenticator");
        authenticator.start();
        authenticator.join();
        if (early.getLoginResult() != AsyncPlayerPreLoginEvent.Result.ALLOWED) {
            return null;
        }
        FakePlayer human = HostContext.current().synthesizer().create(FakeModule.PLAYER);
        human.id = id;
        human.name = name;
        human.location = new Location(server.getWorlds().getFirst(), 0, 64, 0);
        human.field$perm(new PermissibleBase(human));
        Player player = (Player) human;
        PlayerLoginEvent login = new PlayerLoginEvent(player, "localhost", address, address);
        server.getPluginManager().callEvent(login);
        if (login.getResult() != PlayerLoginEvent.Result.ALLOWED) {
            return null;
        }
        server.add(player);
        server.getPluginManager().callEvent(new PlayerJoinEvent(player, Component.text(name + " joined")));
        return player;
    }

    @Override
    public UUID getUniqueId() {
        return id;
    }

    @Override
    public String getName() {
        return name;
    }

    @Override
    public Component name() {
        return Component.text(name);
    }

    @Override
    public boolean isOp() {
        return op;
    }

    @Override
    public void setOp(boolean value) {
        op = value;
        recalculatePermissions();
    }

    @Override
    public Location getLocation() {
        return location.clone();
    }

    @Override
    public World getWorld() {
        return location.getWorld();
    }

    @Override
    public EntityType getType() {
        return EntityType.PLAYER;
    }

    @Override
    public GameMode getGameMode() {
        return GameMode.SURVIVAL;
    }

    @Override
    public int getEntityId() {
        return 1;
    }

    @Override
    public boolean isValid() {
        return true;
    }

    /** The methods that only Player has. */
    public static final class Traits {
        private Traits() {}

        public static void sendMessage(Player self, String message) {
            CHAT.info(self.getName() + " <- " + message);
        }

        public static void sendMessage(Player self, String... messages) {
            for (String message : messages) {
                sendMessage(self, message);
            }
        }

        public static void sendMessage(Player self, Component message) {
            sendMessage(self, LegacyComponentSerializer.legacySection().serialize(message));
        }

        public static void sendRawMessage(Player self, String message) {
            sendMessage(self, message);
        }

        public static Player.Spigot spigot(Player self) {
            return new Player.Spigot() {};
        }

        public static boolean isOnline(Player self) {
            return true;
        }

        public static boolean hasPlayedBefore(Player self) {
            return true;
        }

        public static boolean canSee(Player self, Player other) {
            return true;
        }

        public static Player getPlayer(Player self) {
            return self;
        }

        public static PlayerProfile getPlayerProfile(Player self) {
            return Profiles.of(self.getUniqueId(), self.getName());
        }

        public static String getDisplayName(Player self) {
            return self.getName();
        }

        public static Component displayName(Player self) {
            return self.name();
        }

        public static InetSocketAddress getAddress(Player self) {
            return new InetSocketAddress(InetAddress.getLoopbackAddress(), 25565);
        }

        public static Locale locale(Player self) {
            return Locale.US;
        }

        public static String getLocale(Player self) {
            return "en_us";
        }
    }

    @Override
    public Server getServer() {
        return Bukkit.getServer();
    }
}
