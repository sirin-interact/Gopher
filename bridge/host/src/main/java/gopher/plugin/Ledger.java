package gopher.plugin;

import java.util.ArrayDeque;
import java.util.Deque;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import org.bukkit.command.Command;
import org.bukkit.event.Event;

/** Adds up what plugins do on the server thread. What one of them has others do in between counts for those. */
public final class Ledger {
    /** The work of a plugin that is loaded, enabled or disabled. */
    static final String LIFE = "its start or end";
    private static final String LAMBDA = "$$Lambda";

    /** Something that a plugin does. The plugin is its index. */
    public record Work(int plugin, String what) {}

    public record Entry(Work work, long nanos) {}

    private final Map<Work, long[]> spent = new HashMap<>();
    private final Deque<Work> underWay = new ArrayDeque<>();
    private long since;

    void enter(int plugin, Object work, long now) {
        settle(now);
        underWay.push(new Work(plugin, nameOf(work)));
    }

    /** What was under way when the ledger was opened is not in it. */
    void leave(long now) {
        settle(now);
        underWay.poll();
    }

    private void settle(long now) {
        Work work = underWay.peek();
        if (work != null) {
            spent.computeIfAbsent(work, ignored -> new long[1])[0] += now - since;
        }
        since = now;
    }

    /** The most expensive first. */
    public List<Entry> entries() {
        return spent.entrySet().stream().map(entry -> new Entry(entry.getKey(), entry.getValue()[0]))
                .sorted((one, other) -> Long.compare(other.nanos(), one.nanos())).toList();
    }

    private static String nameOf(Object work) {
        return switch (work) {
            case Event event -> event.getEventName();
            case Command command -> "/" + command.getName();
            case String text -> text;
            default -> "task " + codeOf(work.getClass());
        };
    }

    /** The class in which the code stands, because nobody knows a lambda by its name. */
    private static String codeOf(Class<?> type) {
        String name = type.getName();
        int lambda = name.indexOf(LAMBDA);
        String outer = lambda < 0 ? name : name.substring(0, lambda);
        return outer.substring(outer.lastIndexOf('.') + 1);
    }
}
