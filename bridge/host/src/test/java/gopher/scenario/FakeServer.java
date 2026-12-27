package gopher.scenario;

import com.destroystokyo.paper.profile.PlayerProfile;
import gopher.boot.HostContext;
import gopher.boot.HostServer;
import io.papermc.paper.threadedregions.scheduler.AsyncScheduler;
import io.papermc.paper.threadedregions.scheduler.GlobalRegionScheduler;
import io.papermc.paper.threadedregions.scheduler.RegionScheduler;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Collections;
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import net.kyori.adventure.audience.Audience;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import org.bukkit.NamespacedKey;
import org.bukkit.OfflinePlayer;
import org.bukkit.World;
import org.bukkit.entity.Player;
import org.bukkit.event.world.WorldInitEvent;
import org.bukkit.event.world.WorldLoadEvent;
import org.bukkit.inventory.ItemFactory;
import org.bukkit.inventory.Recipe;

/** Server methods that the core answers in the real host. */
public abstract class FakeServer extends HostServer {
    private final List<World> worlds = new ArrayList<>();
    private final Map<UUID, Player> players = new LinkedHashMap<>();
    private final FakeScheduler scheduler = HostContext.current().synthesizer().create(FakeModule.SCHEDULER);
    private final ItemFactory items = HostContext.current().synthesizer().create(FakeModule.ITEMS);

    public void addWorld(String name, NamespacedKey key, World.Environment environment) {
        FakeWorld world = HostContext.current().synthesizer().create(FakeModule.WORLD);
        world.describe(name, key, environment);
        worlds.add(world);
        getPluginManager().callEvent(new WorldInitEvent(world));
        getPluginManager().callEvent(new WorldLoadEvent(world));
    }

    void add(Player player) {
        players.put(player.getUniqueId(), player);
    }

    void remove(Player player) {
        players.remove(player.getUniqueId());
    }

    private static <T> T scheduler(Class<T> type, Class<?> traits) {
        return HostContext.current().synthesizer().create(type.getName(), null, traits.getName());
    }

    @Override
    public FakeScheduler getScheduler() {
        return scheduler;
    }

    @Override
    public RegionScheduler getRegionScheduler() {
        return scheduler(RegionScheduler.class, FakeRegions.Region.class);
    }

    @Override
    public GlobalRegionScheduler getGlobalRegionScheduler() {
        return scheduler(GlobalRegionScheduler.class, FakeRegions.Global.class);
    }

    @Override
    public AsyncScheduler getAsyncScheduler() {
        return scheduler(AsyncScheduler.class, FakeRegions.Async.class);
    }

    @Override
    public ItemFactory getItemFactory() {
        return items;
    }

    @Override
    public List<World> getWorlds() {
        return List.copyOf(worlds);
    }

    @Override
    public World getWorld(String name) {
        return worlds.stream().filter(world -> world.getName().equalsIgnoreCase(name)).findFirst().orElse(null);
    }

    @Override
    public World getWorld(UUID id) {
        return worlds.stream().filter(world -> world.getUID().equals(id)).findFirst().orElse(null);
    }

    @Override
    public World getWorld(Key key) {
        return worlds.stream().filter(world -> world.getKey().equals(key)).findFirst().orElse(null);
    }

    @Override
    public Collection<? extends Player> getOnlinePlayers() {
        return Collections.unmodifiableCollection(players.values());
    }

    @Override
    public Player getPlayer(UUID id) {
        return players.get(id);
    }

    @Override
    public Player getPlayer(String name) {
        return getPlayerExact(name);
    }

    @Override
    public Player getPlayerExact(String name) {
        return players.values().stream().filter(player -> player.getName().equalsIgnoreCase(name))
                .findFirst().orElse(null);
    }

    @Override
    public List<Player> matchPlayer(String name) {
        Player player = getPlayer(name);
        return player == null ? List.of() : List.of(player);
    }

    @Override
    public OfflinePlayer[] getOfflinePlayers() {
        return new OfflinePlayer[0];
    }

    @Override
    public PlayerProfile createProfile(UUID id) {
        return FakeProfile.of(id, null);
    }

    @Override
    public PlayerProfile createProfile(String name) {
        return FakeProfile.of(null, name);
    }

    @Override
    public PlayerProfile createProfile(UUID id, String name) {
        return FakeProfile.of(id, name);
    }

    @Override
    public PlayerProfile createProfileExact(UUID id, String name) {
        return FakeProfile.of(id, name);
    }

    @Override
    public int broadcast(Component message, String permission) {
        getConsoleSender().sendMessage(message);
        return 1;
    }

    @Override
    public Iterable<? extends Audience> audiences() {
        return List.of(getConsoleSender());
    }

    @Override
    public Iterator<Recipe> recipeIterator() {
        return Collections.emptyIterator();
    }

    @Override
    public int getMaxPlayers() {
        return 20;
    }

    @Override
    public int getPort() {
        return 25565;
    }

    @Override
    public String getIp() {
        return "";
    }

    @Override
    public boolean getOnlineMode() {
        return true;
    }

    @Override
    public double[] getTPS() {
        return new double[] {20, 20, 20};
    }
}
