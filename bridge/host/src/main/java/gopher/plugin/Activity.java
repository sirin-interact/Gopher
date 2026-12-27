package gopher.plugin;

import java.util.Arrays;
import org.bukkit.command.Command;
import org.bukkit.command.PluginIdentifiableCommand;
import org.bukkit.plugin.Plugin;

/** Which plugin the server thread is busy with. The core watches this to name the culprit when a tick hangs. */
public final class Activity {
    public static final int NOBODY = -1;

    /** Receives every change. Called on the server thread, so it must be cheap. */
    @FunctionalInterface
    public interface Sink {
        void update(int plugin, long since, int depth);
    }

    private final PluginHost plugins;
    private final Thread serverThread = Thread.currentThread();
    private int[] stack = new int[16];
    private long[] since = new long[16];
    private int depth;
    private Sink sink = (plugin, start, level) -> {};

    Activity(PluginHost plugins) {
        this.plugins = plugins;
    }

    public void sendTo(Sink sink) {
        this.sink = sink;
    }

    public void enter(Plugin plugin) {
        enter(plugins.indexOf(plugin));
    }

    public void enterCommand(Command command) {
        enter(command instanceof PluginIdentifiableCommand owned ? plugins.indexOf(owned.getPlugin()) : NOBODY);
    }

    void enter(int plugin) {
        if (Thread.currentThread() != serverThread) {
            return;
        }
        if (depth == stack.length) {
            stack = Arrays.copyOf(stack, 2 * depth);
            since = Arrays.copyOf(since, 2 * depth);
        }
        long now = System.nanoTime();
        stack[depth] = plugin;
        since[depth] = now;
        // Last, because nobody leaves when the stack overflows in here.
        sink.update(plugin, now, depth + 1);
        depth++;
    }

    public void leave() {
        if (Thread.currentThread() != serverThread) {
            return;
        }
        depth--;
        if (depth == 0) {
            sink.update(NOBODY, 0, 0);
        } else {
            sink.update(stack[depth - 1], since[depth - 1], depth);
        }
    }
}
