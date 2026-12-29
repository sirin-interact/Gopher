package gopher.command;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Collections;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.logging.Level;
import java.util.logging.Logger;
import org.bukkit.ChatColor;
import org.bukkit.command.CommandSender;
import org.bukkit.configuration.ConfigurationSection;
import org.bukkit.configuration.InvalidConfigurationException;
import org.bukkit.configuration.file.YamlConfiguration;
import org.bukkit.help.HelpTopic;
import org.bukkit.help.IndexHelpTopic;

/** What an administrator has written into help.yml. */
final class HelpFile {
    static final HelpFile EMPTY = new HelpFile(new YamlConfiguration());

    private final YamlConfiguration file;
    private final Set<HelpTopic> amended = Collections.newSetFromMap(new IdentityHashMap<>());

    private HelpFile(YamlConfiguration file) {
        this.file = file;
    }

    static HelpFile read(Path path, Logger logger) {
        if (!Files.exists(path)) {
            return EMPTY;
        }
        YamlConfiguration file = new YamlConfiguration();
        file.options().pathSeparator('\0'); // names of topics have dots
        try {
            file.loadFromString(Files.readString(path));
        } catch (IOException | InvalidConfigurationException e) {
            logger.log(Level.WARNING, "Cannot read " + path + ", so /help shows what the plugins say", e);
            return EMPTY;
        }
        return new HelpFile(file);
    }

    List<String> ignoredPlugins() {
        return file.getStringList("ignore-plugins");
    }

    boolean listsCommands() {
        return file.getBoolean("command-topics-in-master-index", true);
    }

    /** Topics with a text of their own. */
    List<HelpTopic> texts() {
        List<HelpTopic> topics = new ArrayList<>();
        each("general-topics", (name, about) -> topics.add(new Text(name, text(about, "shortText"), text(about, "fullText"),
                about.getString("permission", ""))));
        return topics;
    }

    /** Topics that list others, which may come later. */
    List<HelpTopic> lists(Map<String, HelpTopic> all) {
        List<HelpTopic> topics = new ArrayList<>();
        each("index-topics", (name, about) -> topics.add(new Listing(name, text(about, "shortText"), text(about, "preamble"),
                about.getString("permission", ""), about.getStringList("commands"), all)));
        return topics;
    }

    void amend(Map<String, HelpTopic> all) {
        each("amended-topics", (name, about) -> {
            HelpTopic topic = all.get(name);
            if (topic == null || !amended.add(topic)) {
                return;
            }
            topic.amendTopic(text(about, "shortText"), text(about, "fullText"));
            if (!about.getString("permission", "").isEmpty()) {
                topic.amendCanSee(about.getString("permission"));
            }
        });
    }

    private interface Reader {
        void read(String name, ConfigurationSection about);
    }

    private void each(String group, Reader reader) {
        ConfigurationSection all = file.getConfigurationSection(group);
        if (all == null) {
            return;
        }
        for (String name : all.getKeys(false)) {
            ConfigurationSection about = all.getConfigurationSection(name);
            if (about != null) {
                reader.read(name, about);
            }
        }
    }

    private static String text(ConfigurationSection about, String key) {
        return ChatColor.translateAlternateColorCodes('&', about.getString(key, ""));
    }

    private static final class Text extends HelpTopic {
        private final String permission;

        Text(String name, String shortText, String fullText, String permission) {
            this.name = name;
            this.shortText = shortText;
            this.fullText = shortText + "\n" + fullText;
            this.permission = permission;
        }

        @Override
        public boolean canSee(CommandSender sender) {
            String needed = amendedPermission != null ? amendedPermission : permission;
            return needed.isEmpty() || sender.hasPermission(needed);
        }
    }

    private static final class Listing extends IndexHelpTopic {
        private final List<String> names;
        private final Map<String, HelpTopic> all;

        Listing(String name, String shortText, String preamble, String permission, List<String> names, Map<String, HelpTopic> all) {
            super(name, shortText, permission.isEmpty() ? null : permission, List.of(), preamble);
            this.names = names;
            this.all = all;
        }

        @Override
        public boolean canSee(CommandSender sender) {
            find();
            return super.canSee(sender);
        }

        @Override
        public String getFullText(CommandSender sender) {
            find();
            return super.getFullText(sender);
        }

        private void find() {
            setTopicsCollection(names.stream().map(all::get).filter(topic -> topic != null).toList());
        }
    }
}
