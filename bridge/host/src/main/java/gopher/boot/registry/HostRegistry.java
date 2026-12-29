package gopher.boot.registry;

import gopher.synth.Synthesizer;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.tag.Tag;
import io.papermc.paper.registry.tag.TagKey;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.stream.Stream;
import net.kyori.adventure.key.Key;
import org.bukkit.Keyed;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;

/**
 * Published before it has elements: creating one initialises its API type, whose constants look up this same registry.
 */
public abstract class HostRegistry<T extends Keyed> implements Registry<T> {
    /** Turns a key into an element. */
    interface Source {
        /** The class to initialise before the element is created. */
        Class<?> implementation(NamespacedKey key);

        Object create(Class<?> implementation, NamespacedKey key, int id);

        boolean allowsUnknown(NamespacedKey key);
    }

    private volatile Map<NamespacedKey, Integer> ids = Map.of();
    private final Map<NamespacedKey, T> elements = new ConcurrentHashMap<>();
    private RegistryKey<T> registryKey;
    private Class<?> apiType;
    private Source source;

    void open(RegistryKey<T> registryKey, Class<?> apiType, Iterable<NamespacedKey> keys, Source source) {
        this.registryKey = registryKey;
        this.apiType = apiType;
        this.source = source;
        ids = numbered(keys);
    }

    private static Map<NamespacedKey, Integer> numbered(Iterable<NamespacedKey> keys) {
        Map<NamespacedKey, Integer> numbers = new LinkedHashMap<>();
        keys.forEach(key -> numbers.putIfAbsent(key, numbers.size()));
        return numbers;
    }

    /** Plugins have changed what there is. Those that were there stay the same objects. */
    void renew(Iterable<NamespacedKey> keys) {
        ids = numbered(keys);
        elements.forEach((key, element) -> Element.of(element).renew(ids.getOrDefault(key, -1)));
    }

    String path() {
        return registryKey.key().value();
    }

    /**
     * The initialiser of an API type holds its class lock and then comes here, so both classes are initialised before
     * the element is entered into the map.
     */
    @Override
    public T get(NamespacedKey key) {
        T element = elements.get(key);
        if (element != null) {
            return element;
        }
        if (!ids.containsKey(key) && !source.allowsUnknown(key)) {
            return null;
        }
        Synthesizer.initialise(apiType);
        Class<?> implementation = source.implementation(key);
        Synthesizer.initialise(implementation);
        return elements.computeIfAbsent(key, k -> create(implementation, k));
    }

    @SuppressWarnings("unchecked")
    private T create(Class<?> implementation, NamespacedKey key) {
        return (T) source.create(implementation, key, ids.getOrDefault(key, -1));
    }

    @Override
    public NamespacedKey getKey(T value) {
        return value.getKey();
    }

    @Override
    public Stream<T> stream() {
        return ids.keySet().stream().map(this::get);
    }

    @Override
    public Stream<NamespacedKey> keyStream() {
        return ids.keySet().stream();
    }

    @Override
    public Iterator<T> iterator() {
        return stream().iterator();
    }

    @Override
    public int size() {
        return ids.size();
    }

    @Override
    public boolean hasTag(TagKey<T> tag) {
        return RegistryCatalog.tags(path()).containsKey(tag.key().asString());
    }

    @Override
    public Tag<T> getTag(TagKey<T> tag) {
        if (!hasTag(tag)) {
            throw new IllegalArgumentException("No tag " + tag.key() + " in registry " + path());
        }
        return new HostTag<>(tag, resolve(RegistryCatalog.members(path(), tag.key())));
    }

    @Override
    public Collection<Tag<T>> getTags() {
        List<Tag<T>> tags = new ArrayList<>();
        RegistryCatalog.tags(path()).forEach((name, members) ->
                tags.add(new HostTag<>(TagKey.create(registryKey, Key.key(name)), resolve(members))));
        return tags;
    }

    private List<T> resolve(Set<String> members) {
        List<T> values = new ArrayList<>(members.size());
        for (String member : members) {
            NamespacedKey key = NamespacedKey.fromString(member);
            if (ids.containsKey(key)) {
                values.add(get(key));
            }
        }
        return values;
    }

    @Override
    public String toString() {
        return "Registry[" + path() + "]";
    }
}
