package gopher.plugin;

import java.util.Arrays;
import java.util.concurrent.TimeUnit;
import java.util.function.LongSupplier;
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
    private final LongSupplier clock;
    private final Delays delays;
    private final Thread serverThread = Thread.currentThread();
    private int[] stack = new int[16];
    private Object[] works = new Object[16];
    private long[] since = new long[16];
    /** The time that others took in between. */
    private long[] others = new long[16];
    private int depth;
    private Sink sink = (plugin, start, level) -> {};
    /** Null while nobody wants to know what takes how long. */
    private Ledger ledger;

    Activity(PluginHost plugins) {
        this(plugins, System::nanoTime, (work, times, within, longest) -> plugins.logger().warning(
                sentence(plugins.nameOf(work.plugin()), work.what(), times, within, longest)));
    }

    static String sentence(String plugin, String what, int times, long within, long longest) {
        long seconds = TimeUnit.NANOSECONDS.toSeconds(within);
        return plugin + " has held up the server " + times + " times in " + (seconds < 2 ? "a second" : seconds + " seconds") + ", for up to "
                + TimeUnit.NANOSECONDS.toMillis(longest) + " ms: " + what + ". Players notice that, because a tick has only 50 ms";
    }

    Activity(PluginHost plugins, LongSupplier clock, Delays.Listener slow) {
        this.plugins = plugins;
        this.clock = clock;
        delays = new Delays(slow);
    }

    public void sendTo(Sink sink) {
        this.sink = sink;
    }

    /** Adds up from now on what takes how long. Server thread only, like close. */
    public void open() {
        ledger = new Ledger();
    }

    /** Returns what has been added up, or null when nobody has begun. */
    public Ledger close() {
        Ledger full = ledger;
        ledger = null;
        return full;
    }

    /** The work is the object that the server calls, which tells a reader of a report what it is. */
    public void enter(Plugin plugin, Object work) {
        enter(plugins.indexOf(plugin), work);
    }

    public void enterCommand(Command command) {
        enter(command instanceof PluginIdentifiableCommand owned ? plugins.indexOf(owned.getPlugin()) : NOBODY, command);
    }

    void enter(int plugin, Object work) {
        if (Thread.currentThread() != serverThread) {
            return;
        }
        if (depth == stack.length) {
            stack = Arrays.copyOf(stack, 2 * depth);
            works = Arrays.copyOf(works, 2 * depth);
            since = Arrays.copyOf(since, 2 * depth);
            others = Arrays.copyOf(others, 2 * depth);
        }
        long now = clock.getAsLong();
        stack[depth] = plugin;
        works[depth] = work;
        since[depth] = now;
        others[depth] = 0;
        // Last, because nobody leaves when the stack overflows in here.
        sink.update(plugin, now, depth + 1);
        if (ledger != null) {
            ledger.enter(plugin, work, now);
        }
        depth++;
    }

    public void leave() {
        leave(null);
    }

    void leave(HostListener listener) {
        if (Thread.currentThread() != serverThread) {
            return;
        }
        depth--;
        long now = clock.getAsLong();
        if (listener != null) {
            listener.took(now - since[depth]);
        }
        if (ledger != null) {
            ledger.leave(now);
        }
        if (depth == 0) {
            sink.update(NOBODY, 0, 0);
        } else {
            sink.update(stack[depth - 1], since[depth - 1], depth);
            others[depth - 1] += now - since[depth];
        }
        Object work = works[depth];
        works[depth] = null;
        delays.add(stack[depth], work, now - since[depth] - others[depth], now);
    }
}
