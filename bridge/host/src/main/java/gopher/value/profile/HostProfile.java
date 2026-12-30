package gopher.value.profile;

import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import java.util.AbstractSet;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import org.bukkit.profile.PlayerTextures;

/** Id, name and signed properties of a player who may be offline or not exist at all. */
public abstract class HostProfile implements PlayerProfile {
    private UUID id;
    private String name;
    private final Map<String, ProfileProperty> properties = new LinkedHashMap<>();

    void fill(UUID id, String name, Collection<ProfileProperty> properties) {
        this.id = id;
        this.name = name == null || name.isEmpty() ? null : name;
        properties.forEach(this::setProperty);
    }

    /** Takes over everything that another one knows. */
    public void copy(PlayerProfile other) {
        fill(other.getId(), other.getName(), other.getProperties());
    }

    @Override
    public UUID getUniqueId() {
        return id;
    }

    @Override
    public UUID getId() {
        return id;
    }

    @Override
    public UUID setId(UUID id) {
        UUID earlier = this.id;
        this.id = id;
        return earlier;
    }

    @Override
    public String getName() {
        return name;
    }

    @Override
    public String setName(String name) {
        String earlier = this.name;
        this.name = name;
        return earlier;
    }

    @Override
    public HostTextures getTextures() {
        return Profiles.textures(properties.get(HostTextures.PROPERTY));
    }

    @Override
    public void setTextures(PlayerTextures textures) {
        ProfileProperty property = textures == null ? null : ((HostTextures) textures).property();
        if (property == null) {
            properties.remove(HostTextures.PROPERTY);
        } else {
            setProperty(property);
        }
    }

    /** Changes to the set change the profile. */
    @Override
    public Set<ProfileProperty> getProperties() {
        return new AbstractSet<>() {
            @Override
            public Iterator<ProfileProperty> iterator() {
                return properties.values().iterator();
            }

            @Override
            public int size() {
                return properties.size();
            }

            @Override
            public boolean add(ProfileProperty property) {
                return !property.equals(properties.put(property.getName(), property));
            }
        };
    }

    @Override
    public boolean hasProperty(String property) {
        return properties.containsKey(property);
    }

    @Override
    public void setProperty(ProfileProperty property) {
        properties.put(property.getName(), property);
    }

    @Override
    public void setProperties(Collection<ProfileProperty> properties) {
        properties.forEach(this::setProperty);
    }

    @Override
    public boolean removeProperty(String property) {
        return properties.remove(property) != null;
    }

    @Override
    public void clearProperties() {
        properties.clear();
    }

    @Override
    public boolean isComplete() {
        return id != null && name != null && !name.isBlank();
    }

    @Override
    public boolean completeFromCache() {
        return completeFromCache(false);
    }

    @Override
    public boolean completeFromCache(boolean onlineMode) {
        return completeFromCache(true, onlineMode);
    }

    @Override
    public boolean completeFromCache(boolean lookupUUID, boolean onlineMode) {
        if (!isComplete()) {
            merge(Profiles.source().cached(id, name));
        }
        if (id == null && name != null && lookupUUID && !onlineMode) {
            id = Profiles.offlineId(name);
        }
        return isComplete();
    }

    @Override
    public boolean complete(boolean textures) {
        return complete(textures, Profiles.isOnlineMode());
    }

    /** Asks the session server, so it may take seconds. */
    @Override
    public boolean complete(boolean textures, boolean onlineMode) {
        boolean known = completeFromCache(true, onlineMode);
        if (onlineMode && (!known || textures && !hasTextures()) && (id != null || name != null)) {
            merge(Profiles.find(clone()));
        }
        return isComplete() && (!onlineMode || !textures || hasTextures());
    }

    private void merge(PlayerProfile found) {
        if (found != null) {
            id = found.getId() == null ? id : found.getId();
            name = found.getName() == null ? name : found.getName();
            setProperties(found.getProperties());
        }
    }

    @Override
    public CompletableFuture<PlayerProfile> update() {
        HostProfile updated = clone();
        return CompletableFuture.supplyAsync(() -> {
            updated.merge(Profiles.find(updated.clone()));
            return updated;
        }, Profiles.LOOKUPS);
    }

    @Override
    public HostProfile clone() {
        return Profiles.of(id, name, properties.values());
    }

    @Override
    public Map<String, Object> serialize() {
        Map<String, Object> map = new LinkedHashMap<>();
        if (id != null) {
            map.put("uniqueId", id.toString());
        }
        if (name != null) {
            map.put("name", name);
        }
        if (!properties.isEmpty()) {
            List<Object> list = new ArrayList<>();
            properties.values().forEach(property -> list.add(serialize(property)));
            map.put("properties", list);
        }
        return map;
    }

    private static Map<String, Object> serialize(ProfileProperty property) {
        Map<String, Object> map = new LinkedHashMap<>();
        map.put("name", property.getName());
        map.put("value", property.getValue());
        if (property.getSignature() != null) {
            map.put("signature", property.getSignature());
        }
        return map;
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostProfile profile && Objects.equals(id, profile.id)
                && Objects.equals(name, profile.name) && properties.equals(profile.properties);
    }

    @Override
    public int hashCode() {
        return Objects.hash(id, name, properties);
    }

    @Override
    public String toString() {
        return "PlayerProfile{id=" + id + ", name=" + name + ", properties=" + properties.keySet() + "}";
    }
}
