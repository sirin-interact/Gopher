package gopher.command;

import java.lang.invoke.MethodHandles;
import java.lang.invoke.VarHandle;
import java.util.Map;
import org.bukkit.command.Command;
import org.bukkit.command.SimpleCommandMap;

/** Some plugins look for this getter in the class of the command map itself. */
public final class KnownCommands {
    private static final VarHandle KNOWN = known();

    private KnownCommands() {}

    private static VarHandle known() {
        try {
            return MethodHandles.privateLookupIn(SimpleCommandMap.class, MethodHandles.lookup())
                    .findVarHandle(SimpleCommandMap.class, "knownCommands", Map.class);
        } catch (ReflectiveOperationException e) {
            throw new ExceptionInInitializerError(e);
        }
    }

    @SuppressWarnings("unchecked")
    public static Map<String, Command> getKnownCommands(SimpleCommandMap self) {
        return (Map<String, Command>) KNOWN.get(self);
    }
}
