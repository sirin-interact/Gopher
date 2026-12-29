package gopher.command;

import java.nio.file.Path;
import java.util.Collection;
import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.TreeSet;
import java.util.logging.Level;
import java.util.logging.Logger;
import org.bukkit.command.Command;
import org.bukkit.command.CommandMap;
import org.bukkit.command.PluginCommand;
import org.bukkit.command.PluginIdentifiableCommand;
import org.bukkit.command.defaults.BukkitCommand;
import org.bukkit.help.GenericCommandHelpTopic;
import org.bukkit.help.HelpMap;
import org.bukkit.help.HelpTopic;
import org.bukkit.help.HelpTopicComparator;
import org.bukkit.help.HelpTopicFactory;
import org.bukkit.help.IndexHelpTopic;

/** Topics behind /help: one per command, one per plugin and an index over everything. */
public abstract class HostHelpMap implements HelpMap {
    private static final Logger LOG = Logger.getLogger("Gopher");
    private static final String EVERYTHING = "All";

    private final Map<String, HelpTopic> topics =
            Collections.synchronizedMap(new TreeMap<>(HelpTopicComparator.topicNameComparatorInstance()));
    private final Map<Class<?>, HelpTopicFactory<Command>> factories = new HashMap<>();
    private HelpFile file = HelpFile.EMPTY;

    /** Topics of the administrator come first, so that no plugin takes their names. */
    public synchronized void open(Path path) {
        file = HelpFile.read(path, LOG);
        file.texts().forEach(this::addTopic);
        file.lists(topics).forEach(this::addTopic);
    }

    @Override
    public synchronized HelpTopic getHelpTopic(String name) {
        return topics.get(name);
    }

    /** Plugins take topics out of this to replace them. */
    @Override
    public Collection<HelpTopic> getHelpTopics() {
        return topics.values();
    }

    @Override
    public synchronized void addTopic(HelpTopic topic) {
        topics.putIfAbsent(topic.getName(), topic);
    }

    @Override
    public synchronized void clear() {
        topics.clear();
    }

    @Override
    public List<String> getIgnoredPlugins() {
        return file.ignoredPlugins();
    }

    @Override
    @SuppressWarnings("unchecked")
    public synchronized void registerHelpTopicFactory(Class<?> commandClass, HelpTopicFactory<?> factory) {
        factories.put(commandClass, (HelpTopicFactory<Command>) factory);
    }

    /** Adds what the command map offers. Topics that plugins added themselves stay. */
    synchronized void index(CommandMap commands) {
        List<String> silent = getIgnoredPlugins();
        boolean none = silent.contains(EVERYTHING);
        Map<String, Collection<HelpTopic>> byPlugin = new TreeMap<>();
        for (Command command : commands.getKnownCommands().values()) {
            boolean hidden = none || commands.getCommand(command.getLabel()) != command || silent.contains(ownerOf(command));
            HelpTopic topic = hidden ? null : topicOf(command);
            if (topic == null) {
                continue;
            }
            topics.putIfAbsent(topic.getName(), topic);
            if (command instanceof PluginIdentifiableCommand owned && owned.getPlugin() != null) {
                byPlugin.computeIfAbsent(owned.getPlugin().getName(), ignored -> newTopicSet()).add(topic);
            }
        }
        byPlugin.forEach((plugin, own) -> topics.putIfAbsent(plugin, new IndexHelpTopic(
                plugin, "All commands for " + plugin, null, own, "Below is a list of all " + plugin + " commands:")));
        file.amend(topics);
        Collection<HelpTopic> all = newTopicSet();
        topics.forEach((name, topic) -> {
            if (!name.isEmpty() && (file.listsCommands() || !name.startsWith("/"))) {
                all.add(topic);
            }
        });
        topics.put("", new IndexHelpTopic("Index", null, null, all, "Use /help [n] to get page n of help."));
    }

    /** Who a command belongs to in the words of help.yml. */
    private static String ownerOf(Command command) {
        if (command instanceof PluginIdentifiableCommand owned && owned.getPlugin() != null) {
            return owned.getPlugin().getName();
        }
        return command instanceof BukkitCommand ? "Bukkit" : "Minecraft";
    }

    private static Collection<HelpTopic> newTopicSet() {
        return new TreeSet<>(HelpTopicComparator.helpTopicComparatorInstance());
    }

    /** Null when there is nothing to show, or when the code of the plugin behind it fails. */
    private HelpTopic topicOf(Command command) {
        try {
            return createTopic(command);
        } catch (RuntimeException | LinkageError e) {
            LOG.log(Level.WARNING, "No help for the command " + command.getName(), e);
            return null;
        }
    }

    private HelpTopic createTopic(Command command) {
        for (Map.Entry<Class<?>, HelpTopicFactory<Command>> entry : factories.entrySet()) {
            boolean matches = entry.getKey().isInstance(command) || command instanceof PluginCommand own
                    && entry.getKey().isInstance(own.getExecutor());
            if (matches) {
                return entry.getValue().createTopic(command);
            }
        }
        return new GenericCommandHelpTopic(command);
    }
}
