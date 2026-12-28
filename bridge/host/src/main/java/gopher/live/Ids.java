package gopher.live;

import gopher.boot.HostContext;
import java.util.ArrayList;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;
import org.bukkit.Keyed;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;

/** Entries of a registry by the numbers that they have in the core. */
public final class Ids<T extends Keyed> {
    private final String registry;
    private final List<T> entries = new ArrayList<>();
    private final Map<T, Integer> numbers = new IdentityHashMap<>();

    public Ids(String registry, Registry<T> source) {
        this.registry = registry;
        for (String name : HostContext.current().pack().keys(registry)) {
            T entry = source.get(NamespacedKey.fromString(name));
            if (entry != null) {
                numbers.put(entry, entries.size());
            }
            entries.add(entry);
        }
    }

    /** The entry, or null when the API does not know it. */
    public T get(int id) {
        return id < 0 || id >= entries.size() ? null : entries.get(id);
    }

    public int of(T entry) {
        Integer number = numbers.get(entry);
        if (number == null) {
            throw new IllegalArgumentException(entry + " is not part of the registry " + registry);
        }
        return number;
    }
}
