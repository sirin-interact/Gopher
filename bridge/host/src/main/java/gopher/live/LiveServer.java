package gopher.live;

import com.google.gson.JsonObject;
import gopher.boot.HostContext;
import gopher.command.Selection;
import gopher.gen.Err;
import gopher.gen.OpException;
import gopher.gen.Renewal;
import gopher.live.board.Boards;
import gopher.live.board.HostCriteria;
import gopher.live.boss.Bars;
import gopher.live.boss.HostBossBar;
import gopher.live.entity.HostMobGoals;
import gopher.live.entity.Snapshots;
import gopher.live.loot.LootTraits;
import gopher.live.player.HostBanList;
import gopher.live.player.HostLinks;
import gopher.live.player.Whitelist;
import gopher.live.recipe.HostBrewer;
import gopher.live.recipe.Recipes;
import gopher.live.structure.HostStructures;
import gopher.live.terrain.Terrain;
import gopher.live.terrain.Terrains;
import gopher.live.trade.Merchants;
import gopher.live.world.HostBorder;
import gopher.live.world.HostWorld;
import gopher.live.world.WorldSearches;
import gopher.live.world.Worlds;
import gopher.relink.RemovedMembers;
import gopher.value.ValueServer;
import gopher.value.nbt.Nbt;
import gopher.value.profile.HostProfile;
import gopher.value.profile.Profiles;
import gopher.value.text.Texts;
import io.papermc.paper.ban.BanListType;
import io.papermc.paper.configuration.ServerConfiguration;
import io.papermc.paper.datapack.DatapackManager;
import io.papermc.paper.math.Position;
import io.papermc.paper.threadedregions.scheduler.AsyncScheduler;
import io.papermc.paper.threadedregions.scheduler.GlobalRegionScheduler;
import io.papermc.paper.threadedregions.scheduler.RegionScheduler;
import java.awt.image.BufferedImage;
import java.io.File;
import java.io.IOException;
import java.net.InetAddress;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.Date;
import java.util.HashSet;
import java.util.Iterator;
import java.util.List;
import java.util.Locale;
import java.util.Optional;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.locks.LockSupport;
import java.util.function.Consumer;
import net.kyori.adventure.audience.Audience;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import net.md_5.bungee.api.chat.BaseComponent;
import org.bukkit.BanList;
import org.bukkit.GameMode;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.OfflinePlayer;
import org.bukkit.Server;
import org.bukkit.ServerLinks;
import org.bukkit.ServerTickManager;
import org.bukkit.World;
import org.bukkit.WorldBorder;
import org.bukkit.WorldCreator;
import org.bukkit.advancement.Advancement;
import org.bukkit.boss.BarColor;
import org.bukkit.boss.BarFlag;
import org.bukkit.boss.BarStyle;
import org.bukkit.boss.BossBar;
import org.bukkit.boss.KeyedBossBar;
import org.bukkit.command.CommandSender;
import org.bukkit.configuration.file.YamlConfiguration;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityFactory;
import org.bukkit.entity.Player;
import org.bukkit.entity.SpawnCategory;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.event.server.BroadcastMessageEvent;
import org.bukkit.generator.ChunkGenerator;
import org.bukkit.generator.structure.Structure;
import org.bukkit.generator.structure.StructureType;
import org.bukkit.inventory.BlastingRecipe;
import org.bukkit.inventory.FurnaceRecipe;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemCraftResult;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.Merchant;
import org.bukkit.inventory.Recipe;
import org.bukkit.inventory.SmokingRecipe;
import org.bukkit.loot.LootTable;
import org.bukkit.map.MapCursor;
import org.bukkit.map.MapView;
import org.bukkit.packs.ResourcePack;
import org.bukkit.permissions.Permissible;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.messaging.StandardMessenger;
import org.bukkit.potion.PotionBrewer;
import org.bukkit.scheduler.BukkitScheduler;
import org.bukkit.scoreboard.Criteria;
import org.bukkit.scoreboard.ScoreboardManager;
import org.bukkit.structure.StructureManager;
import org.bukkit.util.CachedServerIcon;

/** The server with everything that lives in the core. */
public abstract class LiveServer extends ValueServer {
    private final HostMobGoals goals = new HostMobGoals();
    private static final long PAUSE = TimeUnit.MILLISECONDS.toNanos(1);
    private static final String OPERATORS = "ops";
    private static final double NANOS_PER_MILLI = 1e6;
    private static final int FARTHEST = 29_999_984;

    private final TickClock clock = new TickClock();
    private final Set<Plugin> sleepless = new HashSet<>();
    private ServerLinks links;
    private Recipes recipes;
    private ScoreboardManager scoreboards;
    private StructureManager structures;
    private Optional<CachedServerIcon> icon;

    TickClock clock() {
        return clock;
    }

    @Override
    public synchronized ServerLinks getServerLinks() {
        if (links == null) {
            links = HostLinks.ofServer();
        }
        return links;
    }

    // ---- schedulers and threads ----

    @Override
    public BukkitScheduler getScheduler() {
        return Live.schedulers().ticks();
    }

    @Override
    public GlobalRegionScheduler getGlobalRegionScheduler() {
        return Live.schedulers().global();
    }

    @Override
    public RegionScheduler getRegionScheduler() {
        return Live.schedulers().regions();
    }

    @Override
    public AsyncScheduler getAsyncScheduler() {
        return Live.schedulers().timed();
    }

    @Override
    public boolean isOwnedByCurrentRegion(Location location, int squareRadiusChunks) {
        return isPrimaryThread();
    }

    @Override
    public boolean isOwnedByCurrentRegion(World world, Position position) {
        return isPrimaryThread();
    }

    @Override
    public boolean isOwnedByCurrentRegion(World world, Position position, int radius) {
        return isPrimaryThread();
    }

    @Override
    public boolean isOwnedByCurrentRegion(World world, int chunkX, int chunkZ) {
        return isPrimaryThread();
    }

    @Override
    public boolean isOwnedByCurrentRegion(World world, int chunkX, int chunkZ, int radius) {
        return isPrimaryThread();
    }

    @Override
    public boolean isOwnedByCurrentRegion(World world, int minX, int minZ, int maxX, int maxZ) {
        return isPrimaryThread();
    }

    @Override
    public double[] getTPS() {
        return clock.averages();
    }

    @Override
    public long[] getTickTimes() {
        return ServerState.tickTimes();
    }

    @Override
    public double getAverageTickTime() {
        return Arrays.stream(getTickTimes()).average().orElse(0) / NANOS_PER_MILLI;
    }

    @Override
    public boolean isTickingWorlds() {
        return ServerState.ticking();
    }

    @Override
    public boolean isPaused() {
        return ServerState.settings().paused();
    }

    /** The server only pauses while no plugin objects. */
    @Override
    public void allowPausing(Plugin plugin, boolean allowed) {
        boolean changed = allowed ? sleepless.remove(plugin) : sleepless.add(plugin);
        if (changed) {
            ServerState.set("awake", Nbt.flag(!sleepless.isEmpty()));
        }
    }

    @Override
    public void setPauseWhenEmptyTime(int seconds) {
        ServerState.set("pauseWhenEmpty", seconds);
    }

    @Override
    public void shutdown() {
        Live.core().serverStop();
    }

    @Override
    public void restart() {
        Live.core().serverRestart();
    }

    // ---- players ----

    @Override
    public Collection<? extends Player> getOnlinePlayers() {
        return Live.players().online();
    }

    @Override
    public Player getPlayer(UUID id) {
        return Live.players().byUuid(id);
    }

    @Override
    public Player getPlayer(String name) {
        return Live.players().byStart(name);
    }

    @Override
    public Player getPlayerExact(String name) {
        return Live.players().byName(name);
    }

    @Override
    public List<Player> matchPlayer(String part) {
        List<Player> matches = new ArrayList<>();
        for (Player player : getOnlinePlayers()) {
            if (player.getName().equalsIgnoreCase(part)) {
                return new ArrayList<>(List.of(player));
            }
            if (player.getName().toLowerCase(Locale.ROOT).contains(part.toLowerCase(Locale.ROOT))) {
                matches.add(player);
            }
        }
        return matches;
    }

    @Override
    public UUID getPlayerUniqueId(String name) {
        OfflinePlayer known = getOfflinePlayerIfCached(name);
        return known == null ? lookUp(name) : known.getUniqueId();
    }

    @Override
    public OfflinePlayer getOfflinePlayer(UUID id) {
        return Live.players().offline(id);
    }

    @Override
    public OfflinePlayer getOfflinePlayerIfCached(String name) {
        return Live.players().cached(name);
    }

    /** Mojang may be asked about somebody unknown, which takes a while. Servers in offline mode make an id of the name. */
    private UUID lookUp(String name) {
        HostProfile profile = (HostProfile) createProfileExact(null, name);
        profile.complete(false);
        return profile.getId();
    }

    @Override
    @SuppressWarnings("deprecation")
    public OfflinePlayer getOfflinePlayer(String name) {
        OfflinePlayer known = getOfflinePlayerIfCached(name);
        if (known != null) {
            return known;
        }
        UUID id = lookUp(name);
        return Live.players().unknown(id == null ? Profiles.offlineId(name) : id, name);
    }

    @Override
    public OfflinePlayer[] getOfflinePlayers() {
        return Live.players().all();
    }

    @Override
    public Entity getEntity(UUID id) {
        return Live.entities().byUuid(id);
    }

    @Override
    public List<Entity> selectEntities(CommandSender sender, String selector) {
        return Selection.of(sender, selector);
    }

    @Override
    public EntityFactory getEntityFactory() {
        return Snapshots::parse;
    }

    @Override
    public Set<OfflinePlayer> getOperators() {
        return Whitelist.players(OPERATORS);
    }

    @Override
    public Set<OfflinePlayer> getBannedPlayers() {
        return Whitelist.players("players");
    }

    @Override
    public Set<OfflinePlayer> getWhitelistedPlayers() {
        return Whitelist.all();
    }

    @Override
    public boolean hasWhitelist() {
        return ServerState.settings().whitelist();
    }

    @Override
    public void setWhitelist(boolean on) {
        ServerState.set("whitelist", Nbt.flag(on));
    }

    @Override
    public void setWhitelistEnforced(boolean on) {
        ServerState.set("enforceWhitelist", Nbt.flag(on));
    }

    @Override
    public boolean isWhitelistEnforced() {
        return ServerState.settings().enforceWhitelist();
    }

    @Override
    @SuppressWarnings({"unchecked", "rawtypes"})
    public <T extends BanList<?>> T getBanList(BanList.Type type) {
        return (T) (BanList) (type == BanList.Type.IP ? HostBanList.addresses() : HostBanList.players());
    }

    @Override
    @SuppressWarnings("unchecked")
    public <B extends BanList<E>, E> B getBanList(BanListType<B> type) {
        return (B) (type == BanListType.IP ? HostBanList.addresses() : HostBanList.players());
    }

    @Override
    public void reloadWhitelist() {
        dispatchCommand(getConsoleSender(), "minecraft:whitelist reload");
    }

    /** Commands of the core work with the items of players, too. */
    @Override
    public boolean dispatchCommand(CommandSender sender, String line) {
        Lent.collect();
        try {
            return super.dispatchCommand(sender, line);
        } finally {
            Lent.changed();
        }
    }

    @Override
    public void savePlayers() {
        getOnlinePlayers().forEach(Player::saveData);
    }

    @Override
    public Set<String> getIPBans() {
        Set<String> addresses = new HashSet<>();
        HostBanList.addresses().getEntries().forEach(entry -> addresses.add(entry.getTarget()));
        return addresses;
    }

    @Override
    @SuppressWarnings("deprecation")
    public void banIP(String address) {
        HostBanList.addresses().addBan(address, null, (Date) null, null);
    }

    @Override
    public void banIP(InetAddress address) {
        banIP(address.getHostAddress());
    }

    @Override
    @SuppressWarnings("deprecation")
    public void unbanIP(String address) {
        HostBanList.addresses().pardon(address);
    }

    @Override
    public void unbanIP(InetAddress address) {
        unbanIP(address.getHostAddress());
    }

    // ---- messages ----

    /** Goes to everybody with the permission, the console included. */
    @Override
    public int broadcast(Component message, String permission) {
        Set<CommandSender> receivers = new HashSet<>();
        for (Permissible subscriber : getPluginManager().getPermissionSubscriptions(permission)) {
            if (subscriber instanceof CommandSender sender && sender.hasPermission(permission)) {
                receivers.add(sender);
            }
        }
        BroadcastMessageEvent event = new BroadcastMessageEvent(!isPrimaryThread(), message, receivers);
        getPluginManager().callEvent(event);
        if (event.isCancelled()) {
            return 0;
        }
        event.getRecipients().forEach(receiver -> receiver.sendMessage(event.message()));
        return event.getRecipients().size();
    }

    @Override
    public Iterable<? extends Audience> audiences() {
        List<Audience> audiences = new ArrayList<>(getOnlinePlayers());
        audiences.add(getConsoleSender());
        return audiences;
    }

    @Override
    public void sendPluginMessage(Plugin source, String channel, byte[] message) {
        StandardMessenger.validatePluginMessage(getMessenger(), source, channel, message);
        getOnlinePlayers().forEach(player -> player.sendPluginMessage(source, channel, message));
    }

    @Override
    public Set<String> getListeningPluginChannels() {
        Set<String> channels = new HashSet<>();
        getOnlinePlayers().forEach(player -> channels.addAll(player.getListeningPluginChannels()));
        return channels;
    }

    // ---- worlds ----

    @Override
    public List<World> getWorlds() {
        return Live.worlds().all();
    }

    @Override
    public World getWorld(String name) {
        return Live.worlds().byName(name);
    }

    @Override
    public World getWorld(UUID id) {
        return Live.worlds().byUid(id);
    }

    @Override
    public World getWorld(Key key) {
        return Live.worlds().byKey(new NamespacedKey(key.namespace(), key.value()));
    }

    @Override
    public World createWorld(WorldCreator creator) {
        if (getWorlds().isEmpty()) {
            throw new IllegalStateException("No world can be created before the main one is there");
        }
        World known = getWorld(creator.name());
        World same = getWorld(creator.key());
        if (known != same) {
            throw new IllegalArgumentException("The name " + creator.name() + " or the key " + creator.key()
                    + " belongs to another world");
        }
        if (known == null) {
            return Terrains.create(creator);
        }
        Terrains.resume((HostWorld) known, creator);
        return known;
    }

    @Override
    public ChunkGenerator.ChunkData createChunkData(World world) {
        return Terrain.blank(world);
    }

    @Override
    public boolean unloadWorld(String name, boolean save) {
        return unloadWorld(getWorld(name), save);
    }

    @Override
    public boolean unloadWorld(World world, boolean save) {
        if (world == null) {
            return false;
        }
        try {
            return Live.core().worldUnload(Worlds.idOf(world), save);
        } catch (OpException e) {
            if (e.code != Err.GONE) { // another plugin has closed it already
                Live.requireRefusal(e);
            }
            return false;
        }
    }

    @Override
    public World getRespawnWorld() {
        World chosen = ServerState.respawnWorld();
        return chosen == null ? getWorlds().getFirst() : chosen;
    }

    /** It counts until the server stops. */
    @Override
    public void setRespawnWorld(World world) {
        ServerState.respawnWorld(world);
    }

    @Override
    public WorldBorder createWorldBorder() {
        return HostBorder.free();
    }

    public Path getLevelDirectory() {
        return getWorldContainer().toPath().resolve(ServerState.settings().level());
    }

    // ---- inventories and bars ----

    @Override
    public Inventory createInventory(InventoryHolder holder, InventoryType type) {
        return createInventory(holder, type, (Component) null);
    }

    @Override
    public Inventory createInventory(InventoryHolder holder, InventoryType type, Component title) {
        return Live.inventories().create(holder, type, title);
    }

    @Override
    public Inventory createInventory(InventoryHolder holder, InventoryType type, String title) {
        return createInventory(holder, type, title == null ? null : Texts.fromPlainLegacy(title));
    }

    @Override
    public Inventory createInventory(InventoryHolder holder, int size) {
        return createInventory(holder, size, (Component) null);
    }

    @Override
    public Inventory createInventory(InventoryHolder holder, int size, Component title) {
        return Live.inventories().create(holder, size, title);
    }

    @Override
    public Inventory createInventory(InventoryHolder holder, int size, String title) {
        return createInventory(holder, size, title == null ? null : Texts.fromPlainLegacy(title));
    }

    @Override
    public BossBar createBossBar(String title, BarColor color, BarStyle style, BarFlag... flags) {
        return HostBossBar.of(title, color, style, flags);
    }

    @Override
    public KeyedBossBar createBossBar(
            NamespacedKey key, String title, BarColor color, BarStyle style, BarFlag... flags) {
        return Bars.create(key, title, color, style, flags);
    }

    @Override
    public Iterator<KeyedBossBar> getBossBars() {
        return Bars.named().iterator();
    }

    @Override
    public KeyedBossBar getBossBar(NamespacedKey key) {
        return Bars.get(key);
    }

    @Override
    public boolean removeBossBar(NamespacedKey key) {
        return Bars.remove(key);
    }

    // ---- settings ----

    @Override
    public ResourcePack getServerResourcePack() {
        return ServerFile.pack();
    }

    @Override
    public String getResourcePack() {
        return ServerFile.text("resource-pack");
    }

    @Override
    public String getResourcePackHash() {
        return ServerFile.text("resource-pack-sha1");
    }

    @Override
    public String getResourcePackPrompt() {
        return ServerFile.text("resource-pack-prompt");
    }

    @Override
    public boolean isResourcePackRequired() {
        return ServerFile.flag("require-resource-pack", false);
    }

    @Override
    public boolean isAcceptingTransfers() {
        return ServerFile.flag("accepts-transfers", false);
    }

    @Override
    public boolean getHideOnlinePlayers() {
        return ServerFile.flag("hide-online-players", false);
    }

    @Override
    public boolean isLoggingIPs() {
        return ServerFile.flag("log-ips", true);
    }

    @Override
    public int getMaxChainedNeighborUpdates() {
        return ServerFile.number("max-chained-neighbor-updates", 1_000_000);
    }

    @Override
    public boolean forcesDefaultGameMode() {
        return ServerFile.flag("force-gamemode", false);
    }

    @Override
    public boolean getOnlineMode() {
        return ServerState.settings().onlineMode();
    }

    @Override
    public boolean isEnforcingSecureProfiles() {
        return ServerState.settings().secureChat();
    }

    @Override
    public ServerConfiguration getServerConfig() {
        return new ServerConfiguration() {
            @Override
            public boolean isProxyOnlineMode() {
                return ServerState.settings().proxyOnlineMode();
            }

            @Override
            public boolean isProxyEnabled() {
                return ServerState.settings().velocity() || ServerState.settings().bungee();
            }
        };
    }

    @Override
    public int getMaxPlayers() {
        return ServerState.settings().maxPlayers();
    }

    @Override
    public void setMaxPlayers(int most) {
        ServerState.set("maxPlayers", most);
    }

    @Override
    public int getPort() {
        return ServerState.settings().listenPort();
    }

    @Override
    public String getIp() {
        return ServerState.settings().ip();
    }

    @Override
    public int getViewDistance() {
        return ServerState.settings().viewDistance();
    }

    @Override
    public int getSimulationDistance() {
        return ServerState.settings().simulationDistance();
    }

    @Override
    public boolean isHardcore() {
        return ServerState.settings().hardcore();
    }

    @Override
    public boolean getAllowFlight() {
        return ServerState.settings().allowFlight();
    }

    @Override
    public int getMaxWorldSize() {
        return Math.clamp(ServerFile.number("max-world-size", FARTHEST), 1, FARTHEST);
    }

    @Override
    public List<String> getInitialEnabledPacks() {
        return ServerFile.list("initial-enabled-packs", "vanilla");
    }

    @Override
    public List<String> getInitialDisabledPacks() {
        return ServerFile.list("initial-disabled-packs", "");
    }

    @Override
    public String getContact() {
        String contact = ServerFile.text("status-contact-details");
        return contact.isEmpty() ? null : contact;
    }

    @Override
    public int getSpawnLimit(SpawnCategory category) {
        return getWorlds().getFirst().getSpawnLimit(category);
    }

    @Override
    public int getTicksPerSpawns(SpawnCategory category) {
        return (int) getWorlds().getFirst().getTicksPerSpawns(category);
    }

    @Override
    public boolean getGenerateStructures() {
        return getWorlds().getFirst().canGenerateStructures();
    }

    @Override
    @SuppressWarnings("deprecation")
    public String getWorldType() {
        return "minecraft:" + getWorlds().getFirst().getWorldType().getName().toLowerCase(Locale.ROOT);
    }

    /** There is no such pause here. */
    @Override
    public long getConnectionThrottle() {
        return -1;
    }

    @Override
    public Component shutdownMessage() {
        return Component.text("Server closed");
    }

    @Override
    @SuppressWarnings("deprecation")
    public String getShutdownMessage() {
        return Texts.toLegacy(shutdownMessage());
    }

    @Override
    public boolean getAllowNether() {
        return ServerState.settings().allowNether();
    }

    @Override
    public boolean getAllowEnd() {
        return ServerState.settings().allowEnd();
    }

    @Override
    public int getIdleTimeout() {
        return ServerState.settings().idleTimeout();
    }

    @Override
    @SuppressWarnings("deprecation")
    public GameMode getDefaultGameMode() {
        return GameMode.getByValue(ServerState.settings().gameMode());
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setDefaultGameMode(GameMode mode) {
        ServerState.set("gameMode", mode.getValue());
    }

    @Override
    public void setIdleTimeout(int minutes) {
        ServerState.set("idleTimeout", minutes);
    }

    @Override
    public Component motd() {
        return Texts.fromPlainLegacy(ServerState.settings().motd());
    }

    @Override
    public void motd(Component motd) {
        ServerState.set("motd", Texts.toLegacy(motd));
    }

    @Override
    @SuppressWarnings("deprecation")
    public String getMotd() {
        return Texts.toLegacy(motd());
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setMotd(String motd) {
        motd(Texts.fromPlainLegacy(motd));
    }

    @Override
    public int getPauseWhenEmptyTime() {
        return ServerState.settings().pauseWhenEmpty();
    }

    /** How far the protection of the spawn reaches, not the game rule about where players appear. */
    @Override
    public int getSpawnRadius() {
        return ServerState.settings().spawnProtection();
    }

    @Override
    public void setSpawnRadius(int radius) {
        ServerState.set("spawnProtection", radius);
    }

    @Override
    public synchronized ScoreboardManager getScoreboardManager() {
        if (scoreboards == null) {
            scoreboards = Boards.manager();
        }
        return scoreboards;
    }

    @Override
    public Criteria getScoreboardCriteria(String name) {
        return HostCriteria.of(name);
    }

    // ---- maps ----

    @Override
    @SuppressWarnings("deprecation")
    public MapView getMap(int id) {
        return Live.maps().byId(id);
    }

    @Override
    @SuppressWarnings("deprecation")
    public MapView createMap(World world) {
        Location spawn = world.getSpawnLocation();
        return Live.maps().create(((HostWorld) world).id(), spawn.getBlockX(), spawn.getBlockZ(), MapView.Scale.FAR.getValue());
    }

    @Override
    public ItemStack createExplorerMap(World world, Location from, Structure structure, MapCursor.Type icon, int radius, boolean unexplored) {
        return WorldSearches.explorerMap((HostWorld) world, from, structure, icon, radius, unexplored);
    }

    @Override
    public ItemStack createExplorerMap(World world, Location from, StructureType type, MapCursor.Type icon, int radius, boolean unexplored) {
        return WorldSearches.explorerMap((HostWorld) world, from, type, icon, radius, unexplored);
    }

    @Override
    @SuppressWarnings("deprecation")
    public ItemStack createExplorerMap(World world, Location from, org.bukkit.StructureType type, int radius, boolean unexplored) {
        return WorldSearches.explorerMap((HostWorld) world, from, type, radius, unexplored);
    }

    // ---- advancements and recipes ----

    @Override
    public Advancement getAdvancement(NamespacedKey key) {
        return Live.advancements().byName(key.toString());
    }

    @Override
    public Iterator<Advancement> advancementIterator() {
        return Live.advancements().all();
    }

    private final HostBrewer brewer = new HostBrewer();

    private synchronized Recipes recipes() {
        if (recipes == null) {
            recipes = new Recipes();
        }
        return recipes;
    }

    /** Takes over the datapacks as they are now. */
    public void dataRenewed(byte[] files) {
        HostContext.current().pack().renew(files);
        forgetTags();
        Live.advancements().renew();
        synchronized (this) {
            if (recipes != null) {
                recipes.renew();
            }
        }
    }

    /** Waits until the server has read the datapacks again. */
    @Override
    public void reloadData() {
        if (!isPrimaryThread()) {
            throw new IllegalStateException("The data can only be reloaded on the server thread");
        }
        try {
            Renewal renewal = Live.core().dataRenew(0);
            while (!renewal.done()) {
                LockSupport.parkNanos(PAUSE);
                renewal = Live.core().dataRenew(renewal.ticket());
            }
            if (renewal.file().length > 0) {
                getLogger().severe("The datapacks stay as they are: " + new String(renewal.file(), StandardCharsets.UTF_8));
            }
        } catch (OpException e) {
            Live.requireRefusal(e);
        }
        super.reloadData();
    }

    @Override
    public List<Recipe> getRecipesFor(ItemStack result) {
        return recipes().resultingIn(result);
    }

    @Override
    public Recipe getRecipe(NamespacedKey key) {
        return recipes().byKey(key);
    }

    @Override
    public boolean hasRecipe(NamespacedKey key) {
        return getRecipe(key) != null;
    }

    @Override
    public boolean addRecipe(Recipe recipe) {
        return recipes().add(recipe);
    }

    @Override
    public boolean removeRecipe(NamespacedKey key) {
        return recipes().remove(key);
    }

    /** Adds what a datapack would have in a file. */
    public boolean addRecipe(NamespacedKey key, JsonObject form) {
        return recipes().add(key, form);
    }

    @Override
    public boolean addRecipe(Recipe recipe, boolean resend) {
        return addRecipe(recipe);
    }

    @Override
    public boolean addRecipes(Iterable<Recipe> added) {
        boolean all = true;
        for (Recipe recipe : added) {
            all &= addRecipe(recipe);
        }
        return all;
    }

    @Override
    public boolean removeRecipe(NamespacedKey key, boolean resend) {
        return removeRecipe(key);
    }

    @Override
    public boolean removeRecipes(Iterable<NamespacedKey> keys) {
        boolean all = true;
        for (NamespacedKey key : keys) {
            all &= removeRecipe(key);
        }
        return all;
    }

    @Override
    public void clearRecipes() {
        recipes().clear();
    }

    @Override
    public void resetRecipes() {
        recipes().reset();
    }

    /** Every change is sent at once. */
    @Override
    public void updateRecipes() {}

    @Override
    public void updateResources() {}

    /** The recipe with a name that the core has told. */
    public Recipe crafted(String recipe) {
        return recipes().crafted(recipe);
    }

    /** Whether a furnace of this type makes something of an item. */
    public boolean cooks(InventoryType furnace, ItemStack item) {
        return recipes().cooks(switch (furnace) {
            case BLAST_FURNACE -> BlastingRecipe.class;
            case SMOKER -> SmokingRecipe.class;
            default -> FurnaceRecipe.class;
        }, item);
    }

    /** The recipe for what lies on a smithing table, or null. */
    public Recipe forged(ItemStack template, ItemStack base, ItemStack addition) {
        return recipes().forged(template, base, addition);
    }

    @Override
    public HostMobGoals getMobGoals() {
        return goals;
    }

    @Override
    public PotionBrewer getPotionBrewer() {
        return brewer;
    }

    @Override
    public Recipe getCraftingRecipe(ItemStack[] grid, World world) {
        return recipes().crafting(grid);
    }

    @Override
    public ItemCraftResult craftItemResult(ItemStack[] grid, World world) {
        return recipes().craft(grid);
    }

    @Override
    public ItemCraftResult craftItemResult(ItemStack[] grid, World world, Player player) {
        return recipes().craft(grid);
    }

    // ---- merchants, loot and structures ----

    @Override
    public Merchant createMerchant() {
        return Merchants.create(null);
    }

    @Override
    public Merchant createMerchant(Component title) {
        return Merchants.create(title);
    }

    @Override
    public Merchant createMerchant(String title) {
        return Merchants.create(title == null ? null : Texts.fromPlainLegacy(title));
    }

    @Override
    public LootTable getLootTable(NamespacedKey key) {
        return LootTraits.of(key);
    }

    @Override
    public synchronized StructureManager getStructureManager() {
        if (structures == null) {
            structures = new HostStructures(getLevelDirectory());
        }
        return structures;
    }

    // ---- the look of the server ----

    @Override
    public CachedServerIcon getServerIcon() {
        if (icon == null) {
            Path file = HostContext.current().serverFolder().resolve("server-icon.png");
            try {
                icon = Optional.ofNullable(Files.exists(file) ? HostIcon.read(file) : null);
            } catch (IOException | IllegalArgumentException e) {
                icon = Optional.empty();
            }
        }
        return icon.orElse(null);
    }

    @Override
    public CachedServerIcon loadServerIcon(File file) throws IOException {
        if (!file.isFile()) {
            throw new IllegalArgumentException(file + " is not a file");
        }
        return HostIcon.read(file.toPath());
    }

    @Override
    public CachedServerIcon loadServerIcon(BufferedImage image) throws IOException {
        return HostIcon.of(image);
    }

    @Override
    public CommandSender createCommandSender(Consumer<? super Component> feedback) {
        return FeedbackTraits.of(feedback);
    }

    @Override
    public ServerTickManager getServerTickManager() {
        return part(ServerTickManager.class, ServerTraits.Ticking.class);
    }

    @Override
    public DatapackManager getDatapackManager() {
        return part(DatapackManager.class, ServerTraits.Packs.class);
    }

    private static <T> T part(Class<T> type, Class<?> traits) {
        return HostContext.current().synthesizer().create(type.getName(), null, traits.getName());
    }

    @Override
    public Iterator<Recipe> recipeIterator() {
        return recipes().iterator();
    }

    @Override
    public Server.Spigot spigot() {
        return new Server.Spigot() {
            /** The API up to 26.1 declares this and the next three. */
            public YamlConfiguration getConfig() {
                return RemovedMembers.spigotConfig(this);
            }

            public YamlConfiguration getBukkitConfig() {
                return RemovedMembers.bukkitConfig(this);
            }

            public YamlConfiguration getSpigotConfig() {
                return RemovedMembers.spigotConfig(this);
            }

            public YamlConfiguration getPaperConfig() {
                return RemovedMembers.paperConfig(this);
            }

            @Override
            public void restart() {
                Live.core().serverRestart();
            }

            @Override
            public void broadcast(BaseComponent component) {
                getOnlinePlayers().forEach(player -> player.spigot().sendMessage(component));
            }

            @Override
            public void broadcast(BaseComponent... components) {
                getOnlinePlayers().forEach(player -> player.spigot().sendMessage(components));
            }
        };
    }
}
