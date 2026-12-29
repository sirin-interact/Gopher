package gopher.command;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.io.IOException;
import java.lang.reflect.Proxy;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.bukkit.command.Command;
import org.bukkit.command.CommandMap;
import org.bukkit.command.CommandSender;
import org.bukkit.command.defaults.BukkitCommand;
import org.bukkit.help.HelpTopic;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

class HostHelpMapTest {
    @TempDir
    Path folder;

    private static final class Help extends HostHelpMap {}

    private static CommandSender sender(String... permissions) {
        Set<String> all = Set.of(permissions);
        return (CommandSender) Proxy.newProxyInstance(CommandSender.class.getClassLoader(), new Class<?>[] {CommandSender.class},
                (self, method, args) -> method.getName().equals("hasPermission") && all.contains(String.valueOf(args[0])));
    }

    private Help help(String file, String... commands) throws IOException {
        Files.writeString(folder.resolve("help.yml"), file);
        Map<String, Command> known = new HashMap<>();
        for (String name : commands) {
            known.put(name, new BukkitCommand(name, "About " + name, "/" + name, List.of()) {
                @Override
                public boolean execute(CommandSender sender, String label, String[] args) {
                    return true;
                }
            });
        }
        CommandMap map = (CommandMap) Proxy.newProxyInstance(CommandMap.class.getClassLoader(), new Class<?>[] {CommandMap.class},
                (self, method, args) -> method.getName().equals("getKnownCommands") ? known : known.get(args[0]));
        known.values().forEach(command -> command.register(map));
        Help help = new Help();
        help.open(folder.resolve("help.yml"));
        help.index(map);
        help.index(map);
        return help;
    }

    @Test
    void topicsOfTheAdministratorAppear() throws IOException {
        Help help = help("""
                general-topics:
                  Rules:
                    shortText: '&cThe rules'
                    fullText: Be nice.
                  Staff:
                    shortText: For the staff
                    fullText: Be nicer.
                    permission: topics.staff
                index-topics:
                  Homes:
                    shortText: All about homes
                    preamble: 'You can:'
                    commands: [/home, /sethome, /none]
                amended-topics:
                  /home:
                    shortText: <text>!
                    permission: homes.use
                """, "home", "sethome");
        CommandSender guest = sender();
        CommandSender staff = sender("topics.staff", "homes.use");
        HelpTopic rules = help.getHelpTopic("Rules");
        assertEquals("\u00a7cThe rules\nBe nice.", rules.getFullText(guest));
        assertTrue(rules.canSee(guest));
        assertFalse(help.getHelpTopic("Staff").canSee(guest));
        assertTrue(help.getHelpTopic("Staff").canSee(staff));
        assertEquals("About home!", help.getHelpTopic("/home").getShortText());
        assertFalse(help.getHelpTopic("/home").canSee(guest));
        String homes = help.getHelpTopic("Homes").getFullText(staff);
        assertTrue(homes.contains("You can:") && homes.contains("/home") && homes.contains("/sethome") && !homes.contains("/none"), homes);
        assertTrue(help.getHelpTopic("Bukkit").getFullText(staff).contains("/sethome"));
        String index = help.getHelpTopic("").getFullText(staff);
        assertTrue(index.contains("Rules") && index.contains("Staff") && index.contains("/sethome"), index);
    }

    @Test
    void commandsCanBeLeftOut() throws IOException {
        Help help = help("general-topics: {Rules: {shortText: Rules, fullText: Be nice}}\ncommand-topics-in-master-index: false\n", "home");
        String index = help.getHelpTopic("").getFullText(sender());
        assertTrue(index.contains("Rules") && !index.contains("/home"), index);
        assertTrue(help.getHelpTopic("/home") != null);
        for (String ignored : List.of("Bukkit", "All")) {
            Help none = help("ignore-plugins: [" + ignored + "]\n", "home");
            assertEquals(List.of(ignored), none.getIgnoredPlugins());
            assertEquals(null, none.getHelpTopic("/home"));
        }
    }

    @Test
    void brokenFilesDoNoHarm() throws IOException {
        assertTrue(help("a: b: c\n", "home").getHelpTopic("/home") != null);
    }
}
