package gopher.command;

import com.mojang.brigadier.CommandDispatcher;
import gopher.boot.HostContext;
import gopher.boot.HostServer;
import gopher.boot.HostSettings;
import gopher.plugin.Activity;
import gopher.plugin.LifecycleTypes;
import gopher.plugin.PluginHost;
import gopher.synth.Synthesizer;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import io.papermc.paper.plugin.bootstrap.BootstrapContext;
import io.papermc.paper.plugin.lifecycle.event.registrar.ReloadableRegistrarEvent;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.logging.Level;
import java.util.logging.Logger;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import org.bukkit.Server;
import org.bukkit.command.Command;
import org.bukkit.command.CommandException;
import org.bukkit.command.CommandSender;
import org.bukkit.command.PluginIdentifiableCommand;
import org.bukkit.command.RemoteConsoleCommandSender;
import org.bukkit.command.SimpleCommandMap;
import org.bukkit.command.defaults.PluginsCommand;
import org.bukkit.command.defaults.VersionCommand;
import org.bukkit.configuration.ConfigurationSection;
import org.bukkit.configuration.InvalidConfigurationException;
import org.bukkit.configuration.file.YamlConfiguration;
import org.bukkit.entity.Player;
import org.bukkit.event.command.UnknownCommandEvent;
import org.bukkit.event.server.RemoteServerCommandEvent;
import org.bukkit.event.server.ServerCommandEvent;
import org.bukkit.event.server.TabCompleteEvent;
import org.bukkit.plugin.Plugin;

/** All commands of the server: those of plugins, those of the API and those the core runs itself. */
public final class CommandHub {
    private static final String CORE_NAMESPACE = "minecraft:";
    private static final String ALIAS_FILE = "commands.yml";
    private static final String API_NAMESPACE = "bukkit";
    private static final String OWNER = "gopher.command";

    /** Runs a command that the core implements. */
    @FunctionalInterface
    public interface CoreDispatcher {
        boolean dispatch(CommandSender sender, String line);
    }

    /** A command of the core as the core describes it. An empty permission means that everyone may use it. */
    public record CoreCommand(String label, String description, String permission) {}

    private final Logger logger;
    private final Set<String> broken = new HashSet<>();
    private final HostServer server;
    private final Path aliasFile;
    private final ObservedCommands known = new ObservedCommands();
    private final Map<String, Command> shortForms = new LinkedHashMap<>();
    /** Commands that lost their label to a Brigadier command. They get it back when that is gone. */
    private final Map<String, Command> replaced = new LinkedHashMap<>();
    private final SimpleCommandMap commandMap;
    private Map<String, String[]> aliases;
    private PluginCommands registrar;
    private Runnable listener = () -> {};
    /** Whether plugins were asked for their commands already. */
    private boolean collected;
    private boolean finished;
    private boolean treeChanged;
    /** Null when plugins have to be asked again. */
    private OfferedTrees offered;
    private final Map<Player, TreeDraft> drafts = new HashMap<>();
    private boolean unreadable;

    public CommandHub(HostServer server, HostContext context) {
        this.server = server;
        logger = context.logger();
        aliasFile = context.serverFolder().resolve(ALIAS_FILE);
        commandMap = commandMap(context.synthesizer());
        known.clear();
        known.put(ClickCallbacks.LABEL, new ClickCallbacks.CallbackCommand());
        commandMap.register(API_NAMESPACE, new ReloadRefusal());
        commandMap.register(API_NAMESPACE, new PluginsCommand("plugins") {
            @Override
            public boolean execute(CommandSender sender, String label, String[] arguments) {
                super.execute(sender, label, arguments);
                if (sender.hasPermission(OWNER)) {
                    PluginHost.current().doubts().forEach(doubt -> sender.sendMessage(Component.text(doubt, NamedTextColor.YELLOW)));
                }
                return true;
            }
        });
        commandMap.register(API_NAMESPACE, new VersionCommand("version") {
            /** Without the name of a plugin the core answers, because the API does not know the version of this server. */
            @Override
            public boolean execute(CommandSender sender, String label, String[] arguments) {
                Command own = shortForms.get(getName());
                return arguments.length == 0 && own != null
                        ? own.execute(sender, label, arguments) : super.execute(sender, label, arguments);
            }
        });
    }

    /** Plugins look for the map of commands in the superclass, because servers have had a class of their own since 1.13. */
    private SimpleCommandMap commandMap(Synthesizer synthesizer) {
        try {
            return (SimpleCommandMap) synthesizer.load(HostClasses.COMMAND_MAP)
                    .getConstructor(Server.class, Map.class).newInstance(server, known);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException("cannot create the command map", e);
        }
    }

    public SimpleCommandMap commandMap() {
        return commandMap;
    }

    /** Called on the server thread, at most once per tick, after commands or permissions changed for everyone. */
    public void onTreeChange(Runnable listener) {
        this.listener = listener;
    }

    public void treeChanged() {
        treeChanged = true;
    }

    public void heartbeat() {
        if (collected && registrar.changed()) {
            enter(registrar);
        }
        if (known.changed() | treeChanged) {
            treeChanged = false;
            offered = null;
            listener.run();
        }
    }

    /**
     * Enters the commands of the core. Plugin commands with the same name win over the short form. While plugins are
     * still being enabled the short forms wait: a name that is taken could not be registered any more.
     */
    public void addCoreCommands(Collection<CoreCommand> commands, CoreDispatcher dispatcher) {
        for (CoreCommand description : commands) {
            Command command = new DelegatedCommand(description, dispatcher);
            command.register(commandMap);
            known.put(CORE_NAMESPACE + description.label(), command);
            shortForms.put(description.label(), command);
            if (finished) {
                known.putIfAbsent(description.label(), command);
            }
        }
        if (finished) {
            indexHelp();
        }
    }

    private void indexHelp() {
        ((HostHelpMap) server.getHelpMap()).index(commandMap);
    }

    /** Collects Brigadier commands from bootstrappers first, then from plugins. */
    public void collectPluginCommands(ReloadableRegistrarEvent.Cause cause) {
        withdraw();
        if (registrar == null || collected) {
            registrar = newRegistrar();
        }
        collected = true;
        registrar.open(label -> known.containsKey(label) && known.get(label) != shortForms.get(label));
        LifecycleTypes.fireCommands(BootstrapContext.class, registrar, registrar::handleAs, cause);
        LifecycleTypes.fireCommands(Plugin.class, registrar, registrar::handleAs, cause);
        enter(registrar);
    }

    private static PluginCommands newRegistrar() {
        return HostContext.current().synthesizer().create(PluginCommands.CLASS_NAME);
    }

    /** Some plugins put nodes into it themselves, also before anybody asks them for commands. */
    public CommandDispatcher<CommandSourceStack> dispatcher() {
        if (registrar == null) {
            registrar = newRegistrar();
        }
        return registrar.getDispatcher();
    }

    /** Takes all Brigadier commands out, and gives others their labels back. */
    private void withdraw() {
        known.values().removeIf(BrigadierCommand.class::isInstance);
        replaced.forEach((label, command) -> {
            Plugin owner = command instanceof PluginIdentifiableCommand owned ? owned.getPlugin() : null;
            if (owner == null || owner.isEnabled()) {
                known.putIfAbsent(label, command);
            }
        });
        replaced.clear();
    }

    private void enter(PluginCommands registrar) {
        withdraw();
        registrar.build().forEach((label, command) -> {
            command.register(commandMap);
            Command before = known.put(label, command);
            if (before != null) {
                replaced.put(label, before);
            }
        });
        if (finished) {
            addShortForms();
            indexHelp();
        }
        treeChanged();
    }

    private void addShortForms() {
        shortForms.forEach((label, command) -> {
            if (HostSettings.CORE_COMMANDS.contains(label)) {
                known.put(label, command);
            } else {
                known.putIfAbsent(label, command);
            }
        });
    }

    /** Commands that must not hide those of plugins, server aliases and help topics. */
    public void finish() {
        finished = true;
        commandMap.setFallbackCommands(); // with a /help that knows the topics of plugins
        addShortForms();
        commandMap.registerServerAliases();
        indexHelp();
        treeChanged();
        offered = null;
    }

    public Map<String, String[]> aliases() {
        if (aliases == null) {
            aliases = readAliases();
        }
        return aliases;
    }

    public boolean reloadAliases() {
        aliases = readAliases();
        commandMap.registerServerAliases();
        treeChanged();
        return true;
    }

    private Map<String, String[]> readAliases() {
        Map<String, String[]> result = new LinkedHashMap<>();
        if (!Files.exists(aliasFile)) {
            return result;
        }
        YamlConfiguration file = new YamlConfiguration();
        try {
            file.loadFromString(Files.readString(aliasFile));
        } catch (IOException | InvalidConfigurationException e) {
            logger.log(Level.WARNING, "Cannot read " + aliasFile + ", command aliases are not available", e);
            return result;
        }
        ConfigurationSection section = file.getConfigurationSection("aliases");
        if (section != null) {
            for (String alias : section.getKeys(false)) {
                List<String> targets = section.isList(alias)
                        ? section.getStringList(alias) : List.of(section.getString(alias, ""));
                result.put(alias, targets.toArray(String[]::new));
            }
        }
        return result;
    }

    /**
     * Runs a line that a player or the console entered, usually without the slash that opens it. Returns false when no
     * such command exists.
     */
    public boolean execute(CommandSender sender, String line) {
        String command = line;
        if (!(sender instanceof Player)) {
            ServerCommandEvent event = sender instanceof RemoteConsoleCommandSender
                    ? new RemoteServerCommandEvent(sender, line) : new ServerCommandEvent(sender, line);
            server.getPluginManager().callEvent(event);
            if (event.isCancelled()) {
                return true;
            }
            command = event.getCommand();
        }
        try {
            return runEither(sender, command);
        } catch (CommandException e) {
            Throwable reason = e.getCause() == null ? e : e.getCause();
            logger.log(Level.SEVERE, sender.getName() + " could not run the command: " + command, reason);
            sender.sendMessage(Component.translatable("command.failed", NamedTextColor.RED));
            return true;
        }
    }

    /** Runs the command of a sign for a player. Returns the line when the core has to do that, which lends it the rights of the sign, or null. */
    public String fromSign(CommandSender sender, String line) {
        String label = labelOf(line);
        if (commandMap.getCommand(label) instanceof DelegatedCommand command) {
            return command.getName() + line.substring(label.length());
        }
        execute(sender, line);
        return null;
    }

    /** Names like WorldEdit's /wand start with a slash of their own, so it only goes when there is no such command. */
    private boolean runEither(CommandSender sender, String line) {
        return run(sender, line) || line.startsWith("/") && run(sender, withoutSlash(line));
    }

    /** What plugins call. Failures of the command reach the caller. */
    public boolean dispatch(CommandSender sender, String line) {
        if (!server.isPrimaryThread()) {
            throw new IllegalStateException("Commands can only be dispatched from the server thread: " + line);
        }
        if (runEither(sender, line)) {
            return true;
        }
        Component message = unknownCommand(withoutSlash(line));
        UnknownCommandEvent event = new UnknownCommandEvent(CommandSource.of(sender), line, message);
        server.getPluginManager().callEvent(event);
        if (event.message() != null) {
            sender.sendMessage(event.message());
        }
        return false;
    }

    static Component unknownCommand(String line) {
        String own = HostSettings.UNKNOWN_COMMAND;
        if (own == null) {
            return Component.translatable("command.unknown.command", NamedTextColor.RED)
                    .append(Component.newline()).append(BrigadierCommand.position(line, 0));
        }
        return own.isEmpty() ? null : LegacyComponentSerializer.legacySection().deserialize(own);
    }

    private static String withoutSlash(String line) {
        return line.startsWith("/") ? line.substring(1) : line;
    }

    private static String labelOf(String input) {
        int space = input.indexOf(' ');
        return space < 0 ? input : input.substring(0, space);
    }

    /** Nobody learns that there is a command that is not for him. */
    private boolean run(CommandSender sender, String input) {
        Command command = commandMap.getCommand(labelOf(input));
        if (command == null || !command.testPermissionSilent(sender)) {
            return false;
        }
        Activity activity = PluginHost.current().activity();
        activity.enterCommand(command);
        try {
            return command instanceof BrigadierCommand brigadier
                    ? brigadier.execute(sender, input) : commandMap.dispatch(sender, input);
        } finally {
            activity.leave();
        }
    }

    public List<String> complete(CommandSender sender, String line) {
        String input = withoutSlash(line);
        Activity activity = PluginHost.current().activity();
        List<String> suggestions;
        activity.enterCommand(commandMap.getCommand(labelOf(input)));
        try {
            suggestions = commandMap.tabComplete(sender, input);
        } catch (CommandException e) {
            logger.log(Level.SEVERE, "Completing the command failed: " + line, e.getCause());
            suggestions = null;
        } finally {
            activity.leave();
        }
        TabCompleteEvent event = new TabCompleteEvent(sender, line,
                suggestions == null ? new ArrayList<>() : new ArrayList<>(suggestions), true, null);
        server.getPluginManager().callEvent(event);
        return event.isCancelled() ? List.of() : event.getCompletions();
    }

    /** The commands this sender may use, as the client needs them. */
    public List<TreeNode> tree(CommandSender sender) {
        if (offered == null) {
            offered = OfferedTrees.wanted() ? OfferedTrees.collect(known, this::isOwn) : new OfferedTrees();
        }
        if (!TreeDraft.wanted()) {
            drafts.clear();
        } else if (sender instanceof Player player) {
            try {
                return shown(player);
            } catch (RuntimeException e) {
                if (!unreadable) {
                    unreadable = true;
                    logger.log(Level.SEVERE, "What plugins have made of the commands of " + player.getName()
                            + " cannot be shown, so their changes do not count", e);
                }
            }
        }
        try {
            return new TreeWriter(sender, this::reportBroken).write(known, offered);
        } catch (RuntimeException e) {
            logger.log(Level.SEVERE, "A plugin offers a tree of commands that cannot be shown, so clients get none from it", e);
            offered = new OfferedTrees();
            return new TreeWriter(sender, this::reportBroken).write(known, offered);
        }
    }

    /** What plugins make of the commands of a player. The core does not wait while they are at it, but asks again. */
    private List<TreeNode> shown(Player player) {
        TreeDraft draft = drafts.get(player);
        if (draft == null) {
            drafts.keySet().removeIf(other -> !other.isConnected());
            drafts.put(player, new TreeDraft(player, new TreeWriter(player, this::reportBroken), known, offered));
            return TreeNode.LATER;
        }
        if (!draft.isReady() && !draft.takesTooLong()) {
            return TreeNode.LATER;
        }
        drafts.remove(player);
        return draft.finish();
    }

    private void reportBroken(String command, Throwable reason) {
        if (broken.add(command)) {
            logger.log(Level.SEVERE, "Nobody sees the command " + command + ", because it fails when it is asked who may use it", reason);
        }
    }

    /** Commands that do not come from plugins, or have a tree already. */
    private boolean isOwn(Command command) {
        return command instanceof BrigadierCommand || command instanceof DelegatedCommand
                || command instanceof ClickCallbacks.CallbackCommand;
    }

    public static final class DelegatedCommand extends Command {
        private final CoreDispatcher dispatcher;

        DelegatedCommand(CoreCommand description, CoreDispatcher dispatcher) {
            super(description.label());
            this.dispatcher = dispatcher;
            setDescription(description.description());
            setUsage("/" + description.label());
            setPermission(description.permission().isEmpty() ? null : description.permission());
        }

        @Override
        public boolean execute(CommandSender sender, String label, String[] arguments) {
            // The core believes that this was checked, so that plugins decide about its commands too.
            return !testPermission(sender) || dispatcher.dispatch(sender,
                    arguments.length == 0 ? getName() : getName() + ' ' + String.join(" ", arguments));
        }
    }

    public static final class ReloadRefusal extends Command {
        ReloadRefusal() {
            super("reload", "Explains how to reload plugins", "/reload", List.of("rl"));
            setPermission("bukkit.command.reload");
        }

        @Override
        public boolean execute(CommandSender sender, String label, String[] arguments) {
            if (testPermission(sender)) {
                sender.sendMessage(Component.text("Reloading all plugins inside a running server leaks memory and "
                        + "breaks plugins, so Gopher does not offer it. Restart the server instead. /minecraft:reload reads the datapacks again.",
                        NamedTextColor.RED));
            }
            return true;
        }
    }
}
