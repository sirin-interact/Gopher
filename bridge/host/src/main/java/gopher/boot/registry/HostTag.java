package gopher.boot.registry;

import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.TypedKey;
import io.papermc.paper.registry.tag.Tag;
import io.papermc.paper.registry.tag.TagKey;
import java.util.Collection;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.Map;
import org.bukkit.Keyed;
import org.bukkit.Registry;

/** A resolved tag of one registry. */
final class HostTag<T extends Keyed> implements Tag<T> {
    private final TagKey<T> key;
    private final Map<TypedKey<T>, T> members = new LinkedHashMap<>();

    HostTag(TagKey<T> key, Collection<T> values) {
        this.key = key;
        for (T value : values) {
            members.put(TypedKey.create(key.registryKey(), value.key()), value);
        }
    }

    @Override
    public TagKey<T> tagKey() {
        return key;
    }

    @Override
    public RegistryKey<T> registryKey() {
        return key.registryKey();
    }

    @Override
    public Collection<TypedKey<T>> values() {
        return Collections.unmodifiableSet(members.keySet());
    }

    @Override
    public Collection<T> resolve() {
        return Collections.unmodifiableCollection(members.values());
    }

    @Override
    public Collection<T> resolve(Registry<T> registry) {
        return resolve();
    }

    @Override
    public boolean contains(TypedKey<T> value) {
        return members.containsKey(value);
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostTag<?> tag && key.equals(tag.key) && members.equals(tag.members);
    }

    @Override
    public int hashCode() {
        return key.hashCode();
    }

    @Override
    public String toString() {
        return "#" + key.key().asString();
    }
}
