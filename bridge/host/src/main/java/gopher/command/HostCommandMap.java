package gopher.command;

import java.util.Map;
import org.bukkit.Server;
import org.bukkit.command.Command;
import org.bukkit.command.SimpleCommandMap;

/** The map of all commands. Some plugins look for its getter in the class itself. */
public abstract class HostCommandMap extends SimpleCommandMap {
    protected HostCommandMap(Server server, Map<String, Command> known) {
        super(server, known);
    }

    /** The bodies of what the generated class declares. */
    public static final class Traits {
        private Traits() {}

        public static Map<String, Command> getKnownCommands(HostCommandMap self) {
            return self.knownCommands;
        }
    }
}
