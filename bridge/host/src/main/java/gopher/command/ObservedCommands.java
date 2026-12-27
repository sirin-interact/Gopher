package gopher.command;

import java.util.Collection;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.Set;
import java.util.function.BiFunction;
import java.util.function.Function;
import org.bukkit.command.Command;

/**
 * The knownCommands map of the command map. Plugins edit it directly, also through its views, so every access that
 * could lead to a change marks it for comparison.
 */
final class ObservedCommands extends LinkedHashMap<String, Command> {
    private transient boolean touched;
    private transient long seen;

    /** Whether the commands differ from the last call. */
    boolean changed() {
        if (!touched) {
            return false;
        }
        long now = fingerprint();
        touched = false;
        boolean changed = now != seen;
        seen = now;
        return changed;
    }

    private long fingerprint() {
        long sum = size();
        for (Map.Entry<String, Command> entry : super.entrySet()) {
            sum += entry.getKey().hashCode() * 31L ^ (long) System.identityHashCode(entry.getValue()) << 20;
        }
        return sum;
    }

    @Override
    public Command put(String label, Command command) {
        touched = true;
        return super.put(label, command);
    }

    @Override
    public Command remove(Object label) {
        touched = true;
        return super.remove(label);
    }

    @Override
    public boolean remove(Object label, Object command) {
        touched = true;
        return super.remove(label, command);
    }

    @Override
    public void putAll(Map<? extends String, ? extends Command> commands) {
        touched = true;
        super.putAll(commands);
    }

    @Override
    public Command putIfAbsent(String label, Command command) {
        touched = true;
        return super.putIfAbsent(label, command);
    }

    @Override
    public Command computeIfAbsent(String label, Function<? super String, ? extends Command> source) {
        touched = true;
        return super.computeIfAbsent(label, source);
    }

    @Override
    public Command computeIfPresent(
            String label, BiFunction<? super String, ? super Command, ? extends Command> change) {
        touched = true;
        return super.computeIfPresent(label, change);
    }

    @Override
    public Command compute(String label, BiFunction<? super String, ? super Command, ? extends Command> change) {
        touched = true;
        return super.compute(label, change);
    }

    @Override
    public Command merge(
            String label, Command command, BiFunction<? super Command, ? super Command, ? extends Command> change) {
        touched = true;
        return super.merge(label, command, change);
    }

    @Override
    public Command replace(String label, Command command) {
        touched = true;
        return super.replace(label, command);
    }

    @Override
    public boolean replace(String label, Command expected, Command command) {
        touched = true;
        return super.replace(label, expected, command);
    }

    @Override
    public void replaceAll(BiFunction<? super String, ? super Command, ? extends Command> change) {
        touched = true;
        super.replaceAll(change);
    }

    @Override
    public void clear() {
        touched = true;
        super.clear();
    }

    @Override
    public Set<String> keySet() {
        touched = true;
        return super.keySet();
    }

    @Override
    public Collection<Command> values() {
        touched = true;
        return super.values();
    }

    @Override
    public Set<Map.Entry<String, Command>> entrySet() {
        touched = true;
        return super.entrySet();
    }
}
