package gopher.boot;

import gopher.command.CommandHub;
import gopher.command.Conversations;
import gopher.command.HostHelpMap;
import gopher.plugin.HostPluginManager;
import gopher.plugin.PluginHost;
import gopher.synth.Synthesizer;
import io.papermc.paper.ServerBuildInfo;
import io.papermc.paper.event.server.ServerResourcesReloadedEvent;
import io.papermc.paper.plugin.lifecycle.event.registrar.ReloadableRegistrarEvent;
import io.papermc.paper.registry.RegistryAccess;
import java.io.File;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.logging.Logger;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.minimessage.MiniMessage;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import org.bukkit.Keyed;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.Server;
import org.bukkit.Tag;
import org.bukkit.UnsafeValues;
import org.bukkit.Warning;
import org.bukkit.command.CommandMap;
import org.bukkit.command.CommandSender;
import org.bukkit.command.ConsoleCommandSender;
import org.bukkit.command.PluginCommand;
import org.bukkit.command.SimpleCommandMap;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.help.HelpMap;
import org.bukkit.permissions.PermissibleBase;
import org.bukkit.plugin.PluginManager;
import org.bukkit.plugin.ServicesManager;
import org.bukkit.plugin.SimplePluginManager;
import org.bukkit.plugin.SimpleServicesManager;
import org.bukkit.plugin.messaging.Messenger;
import org.bukkit.plugin.messaging.StandardMessenger;

/** The part of the server that lives in this process alone. Worlds, players and items are added by a subclass. */
public abstract class HostServer implements Server {
    static final String CLASS_NAME = "org.bukkit.craftbukkit.CraftServer";
    static final String COMMAND_MAP_FIELD = "commandMap";
    private static final int TICKS_PER_SECOND = 20;

    /** What the tag methods of the API call a registry, where that is not simply its path. */
    private static final Map<String, String> TAG_REGISTRIES = Map.of(
            "blocks", "block",
            "items", "item",
            "fluids", "fluid",
            "entity_types", "entity_type",
            "game_events", "game_event",
            "damage_types", "damage_type");

    private final Logger logger = Logger.getLogger("Minecraft");
    private final Thread serverThread = Thread.currentThread();
    private final ServicesManager services = new SimpleServicesManager();
    private final Messenger messenger = new StandardMessenger();
    private final Spigot spigot = new Spigot() {};
    private final Map<String, Tag<?>> tags = new ConcurrentHashMap<>();
    private HostContext context;
    private UnsafeValues unsafe;
    private SimplePluginManager pluginManager;
    private CommandHub commands;
    private HostHelpMap helpMap;
    private ConsoleCommandSender console;
    private volatile StandIn standIn;
    private volatile boolean stopping;
    private volatile int currentTick;

    public abstract SimpleCommandMap field$commandMap();

    public abstract void field$commandMap(SimpleCommandMap commandMap);

    /** Values that the API asks for while the server object is being published. */
    void prepare(HostContext context) {
        this.context = context;
        unsafe = context.synthesizer().create(HostRuntime.UNSAFE_CLASS);
    }

    /** The console asks for the plugin manager, so it comes last. */
    void createManagers(PluginHost plugins) {
        Synthesizer synthesizer = context.synthesizer();
        commands = new CommandHub(this, context);
        field$commandMap(commands.commandMap());
        pluginManager = new SimplePluginManager(this, commands.commandMap());
        HostPluginManager manager = synthesizer.create(HostRuntime.PLUGIN_MANAGER_CLASS);
        manager.attach(pluginManager, plugins);
        pluginManager.paperPluginManager = manager;
        helpMap = synthesizer.create(HostRuntime.HELP_MAP_CLASS);
        helpMap.open(context.serverFolder().resolve("help.yml"));
        HostSender sender = synthesizer.instantiate(
                synthesizer.load(HostRuntime.CONSOLE_CLASS), new Conversations());
        sender.field$perm(new PermissibleBase(sender));
        console = (ConsoleCommandSender) sender;
    }

    public final CommandHub commands() {
        return commands;
    }

    final void stopping() {
        stopping = true;
    }

    final void tick(long tick) {
        currentTick = (int) tick;
        if (standIn != null && tick % TICKS_PER_SECOND == 0) {
            standIn.refresh(this);
        }
    }

    public void syncCommands() {
        commands.treeChanged();
    }

    /** Not public, because plugins that go through all methods by name must not find it next to the one of the official server. */
    protected Object getServer() {
        return standIn();
    }

    private StandIn standIn() {
        StandIn present = standIn;
        if (present == null) {
            present = new StandIn();
            present.refresh(this);
            standIn = present;
        }
        return present;
    }

    /** Methods that plugins look up on the very class of the server. */
    public static final class Traits {
        private Traits() {}

        public static void syncCommands(HostServer self) {
            self.commands.treeChanged();
        }

        public static CommandMap getCommandMap(HostServer self) {
            return self.field$commandMap();
        }

        public static Object getServer(HostServer self) {
            return self.standIn();
        }

        public static String getMinecraftVersion(HostServer self) {
            return self.context.version().minecraft();
        }
    }

    /** What plugins get that go around the API for the official server, when it is not there. */
    public static final class StandIn {
        /** Many read how fast the server is from here. */
        public final double[] recentTps = new double[3];

        private void refresh(HostServer server) {
            double[] now = server.getTPS();
            System.arraycopy(now, 0, recentTps, 0, Math.min(now.length, recentTps.length));
        }
    }

    @Override
    public String getName() {
        return BuildInfo.NAME;
    }

    @Override
    public String getVersion() {
        return ServerBuildInfo.buildInfo().asString(ServerBuildInfo.StringRepresentation.VERSION_FULL);
    }

    @Override
    public String getBukkitVersion() {
        return context.version().api();
    }

    @Override
    public String getMinecraftVersion() {
        return context.version().minecraft();
    }

    @Override
    public Logger getLogger() {
        return logger;
    }

    @Override
    public UnsafeValues getUnsafe() {
        return unsafe;
    }

    @Override
    public PluginManager getPluginManager() {
        return pluginManager;
    }

    @Override
    public CommandMap getCommandMap() {
        return field$commandMap();
    }

    @Override
    public ServicesManager getServicesManager() {
        return services;
    }

    @Override
    public Messenger getMessenger() {
        return messenger;
    }

    @Override
    public HelpMap getHelpMap() {
        return helpMap;
    }

    @Override
    public ConsoleCommandSender getConsoleSender() {
        return console;
    }

    @Override
    public Spigot spigot() {
        return spigot;
    }

    @Override
    public File getPluginsFolder() {
        return context.pluginFolder().toFile();
    }

    @Override
    public File getWorldContainer() {
        Path folder = HostContext.fromHere(context.serverFolder().resolve(HostSettings.WORLD_FOLDER));
        return folder.toString().isEmpty() ? new File(".") : folder.toFile();
    }

    @Override
    public String getUpdateFolder() {
        return HostSettings.UPDATE_FOLDER;
    }

    @Override
    public File getUpdateFolderFile() {
        return new File(getPluginsFolder(), getUpdateFolder());
    }

    @Override
    public boolean isPrimaryThread() {
        return Thread.currentThread() == serverThread;
    }

    @Override
    public boolean isGlobalTickThread() {
        return isPrimaryThread();
    }

    @Override
    public boolean isOwnedByCurrentRegion(Location location) {
        return isPrimaryThread();
    }

    @Override
    public boolean isOwnedByCurrentRegion(Entity entity) {
        return isPrimaryThread();
    }

    @Override
    public boolean isStopping() {
        return stopping;
    }

    @Override
    public int getCurrentTick() {
        return currentTick;
    }

    @Override
    public Warning.WarningState getWarningState() {
        return Warning.WarningState.DEFAULT;
    }

    @Override
    public PluginCommand getPluginCommand(String name) {
        return getCommandMap().getCommand(name) instanceof PluginCommand command ? command : null;
    }

    @Override
    public boolean dispatchCommand(CommandSender sender, String line) {
        return commands.dispatch(sender, line);
    }

    @Override
    public Map<String, String[]> getCommandAliases() {
        return commands.aliases();
    }

    @Override
    public boolean reloadCommandAliases() {
        return commands.reloadAliases();
    }

    @Override
    public void reloadPermissions() {
        PluginHost.current().permissionFile().reload();
    }

    /** Plugins count on being asked for their commands again. */
    @Override
    public void reloadData() {
        if (!isPrimaryThread()) {
            throw new IllegalStateException("The data can only be reloaded on the server thread");
        }
        PluginHost.current().collectCommands(ReloadableRegistrarEvent.Cause.RELOAD);
        getPluginManager().callEvent(new ServerResourcesReloadedEvent(ServerResourcesReloadedEvent.Cause.PLUGIN));
    }

    @Override
    public boolean suggestPlayerNamesWhenNullTabCompletions() {
        return HostSettings.SUGGEST_PLAYERS;
    }

    @Override
    public Component permissionMessage() {
        return MiniMessage.miniMessage().deserialize(HostSettings.REFUSAL);
    }

    @Override
    public String getPermissionMessage() {
        return LegacyComponentSerializer.legacySection().serialize(permissionMessage());
    }

    @Override
    public void reload() {
        logger.warning("Reloading all plugins inside a running server leaks memory and breaks plugins. "
                + "Restart the server instead.");
    }

    @Override
    public <T extends Keyed> Registry<T> getRegistry(Class<T> type) {
        return RegistryAccess.registryAccess().getRegistry(type);
    }

    @Override
    @SuppressWarnings("unchecked")
    public <T extends Keyed> Tag<T> getTag(String registry, NamespacedKey key, Class<T> type) {
        String id = registry + ' ' + key + ' ' + type.getName();
        Tag<?> known = tags.get(id);
        if (known == null) {
            Set<String> members = tagMembers(registry).get(key.toString());
            if (members == null) {
                return null;
            }
            Tag<?> earlier = tags.putIfAbsent(id, known = new ResolvedTag<>(key, resolve(members, type)));
            known = earlier == null ? known : earlier;
        }
        return (Tag<T>) known;
    }

    /** Whoever holds a tag of before keeps it as it was. */
    protected void forgetTags() {
        tags.clear();
    }

    @Override
    public <T extends Keyed> Iterable<Tag<T>> getTags(String registry, Class<T> type) {
        List<Tag<T>> all = new ArrayList<>();
        for (String name : tagMembers(registry).keySet()) {
            all.add(getTag(registry, NamespacedKey.fromString(name), type));
        }
        return all;
    }

    private Map<String, Set<String>> tagMembers(String registry) {
        return context.pack().tags(TAG_REGISTRIES.getOrDefault(registry, registry));
    }

    private <T extends Keyed> Set<T> resolve(Set<String> members, Class<T> type) {
        Set<T> values = new LinkedHashSet<>();
        for (String member : members) {
            NamespacedKey key = NamespacedKey.fromString(member);
            T value = type == Material.class ? type.cast(Materials.BY_KEY.get(key)) : registryOf(type).get(key);
            if (value != null) {
                values.add(value);
            }
        }
        return Collections.unmodifiableSet(values);
    }

    /** Filled at the first tag of materials. */
    private static final class Materials {
        private static final Map<NamespacedKey, Material> BY_KEY = new HashMap<>();

        static {
            for (Material material : Material.values()) {
                if (!material.isLegacy()) {
                    BY_KEY.put(material.getKey(), material);
                }
            }
        }
    }

    @SuppressWarnings("unchecked")
    private <T extends Keyed> Registry<T> registryOf(Class<T> type) {
        return type == EntityType.class ? (Registry<T>) Registry.ENTITY_TYPE : getRegistry(type);
    }

    private record ResolvedTag<T extends Keyed>(NamespacedKey key, Set<T> values) implements Tag<T> {
        @Override
        public NamespacedKey getKey() {
            return key;
        }

        @Override
        public boolean isTagged(T item) {
            return values.contains(item);
        }

        @Override
        public Set<T> getValues() {
            return values;
        }
    }

    @Override
    public String toString() {
        return getName() + "{serverVersion=" + getMinecraftVersion() + "}";
    }
}
