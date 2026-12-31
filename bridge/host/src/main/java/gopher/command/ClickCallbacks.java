package gopher.command;

import gopher.value.data.CallbackUses;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicInteger;
import net.kyori.adventure.audience.Audience;
import net.kyori.adventure.text.event.ClickCallback;
import net.kyori.adventure.text.event.ClickEvent;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;

/** Click events that run plugin code. The click carries the id of the callback as a hidden command. */
public abstract class ClickCallbacks implements ClickCallback.Provider {
    public static final String SERVICE = "net.kyori.adventure.text.event.ClickCallback$Provider";
    static final String LABEL = "gopher:callback";
    private static final int CLEANUP_INTERVAL = 256;
    private static final Map<UUID, Callback> CALLBACKS = new ConcurrentHashMap<>();
    private static final AtomicInteger CREATED = new AtomicInteger();

    private record Callback(ClickCallback<Audience> action, CallbackUses uses) {}

    @Override
    public ClickEvent<?> create(ClickCallback<Audience> action, ClickCallback.Options options) {
        UUID id = UUID.randomUUID();
        CALLBACKS.put(id, new Callback(action, new CallbackUses(options)));
        if (CREATED.incrementAndGet() % CLEANUP_INTERVAL == 0) {
            CALLBACKS.values().removeIf(callback -> callback.uses.expired());
        }
        return ClickEvent.runCommand("/" + LABEL + " " + id);
    }

    /** The command behind the clicks. It never shows up in the tree or in completions. */
    public static final class CallbackCommand extends Command {
        CallbackCommand() {
            super(LABEL);
        }

        @Override
        public boolean testPermissionSilent(CommandSender sender) {
            return true;
        }

        @Override
        public boolean execute(CommandSender sender, String label, String[] arguments) {
            UUID id;
            try {
                id = UUID.fromString(arguments.length == 1 ? arguments[0] : "");
            } catch (IllegalArgumentException e) {
                return true;
            }
            Callback callback = CALLBACKS.get(id);
            boolean allowed = callback != null && !callback.uses.expired() && callback.uses.use();
            if (!allowed || callback.uses.usedUp()) {
                CALLBACKS.remove(id);
            }
            if (allowed) {
                callback.action.accept(sender);
            }
            return true;
        }

        @Override
        public List<String> tabComplete(CommandSender sender, String alias, String[] arguments) {
            return List.of();
        }
    }
}
