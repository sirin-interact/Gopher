package gopher.plugin;

import io.papermc.paper.plugin.PermissionManager;
import java.util.Collections;
import java.util.HashSet;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.WeakHashMap;
import java.util.function.Supplier;
import org.bukkit.permissions.Permissible;
import org.bukkit.permissions.Permission;
import org.bukkit.plugin.SimplePluginManager;

/**
 * Permissions and who waits for changes to them. The maps stay in the fields of SimplePluginManager: permission plugins
 * replace them there, so they are looked up on every call and only through get, put and remove. Plugins also ask for
 * permissions on threads of their own. Nobody is told of a change under the lock, because plugins have locks as well.
 */
public final class PermissionRegistry implements PermissionManager {
    private static final boolean[] OP_LEVELS = {true, false};

    private final SimplePluginManager fields;

    PermissionRegistry(SimplePluginManager fields) {
        this.fields = fields;
    }

    private static String normal(String name) {
        return name.toLowerCase(Locale.ROOT);
    }

    @Override
    public synchronized Permission getPermission(String name) {
        return fields.permissions.get(normal(name));
    }

    @Override
    public synchronized Set<Permission> getPermissions() {
        return new HashSet<>(fields.permissions.values());
    }

    @Override
    public void addPermission(Permission permission) {
        enter(permission);
        for (boolean op : OP_LEVELS) {
            if (permission.getDefault().getValue(op)) {
                recalculate(op);
            }
        }
    }

    /** Subscribers recalculate once for the whole list. */
    @Override
    public void addPermissions(List<Permission> permissions) {
        permissions.forEach(this::enter);
        for (boolean op : OP_LEVELS) {
            recalculate(op);
        }
    }

    private synchronized void enter(Permission permission) {
        String name = normal(permission.getName());
        if (fields.permissions.containsKey(name)) {
            throw new IllegalArgumentException("The permission " + name + " is already defined!");
        }
        fields.permissions.put(name, permission);
        enterDefault(permission);
    }

    private void enterDefault(Permission permission) {
        for (boolean op : OP_LEVELS) {
            if (permission.getDefault().getValue(op)) {
                fields.defaultPerms.get(op).add(permission);
            }
        }
    }

    private void recalculate(boolean op) {
        getDefaultPermSubscriptions(op).forEach(Permissible::recalculatePermissions);
    }

    @Override
    public void removePermission(Permission permission) {
        removePermission(permission.getName());
    }

    @Override
    public synchronized void removePermission(String name) {
        Permission removed = fields.permissions.remove(normal(name));
        if (removed != null) {
            fields.defaultPerms.values().forEach(defaults -> defaults.remove(removed));
        }
    }

    @Override
    public synchronized void clearPermissions() {
        fields.permissions.clear();
        fields.defaultPerms.values().forEach(Set::clear);
    }

    @Override
    public synchronized Set<Permission> getDefaultPermissions(boolean op) {
        return Collections.unmodifiableSet(new LinkedHashSet<>(fields.defaultPerms.get(op)));
    }

    /** Some plugins ask for the permission of something that is gone. */
    @Override
    public void recalculatePermissionDefaults(Permission permission) {
        if (permission == null || !renewDefault(permission)) {
            return;
        }
        for (boolean op : OP_LEVELS) {
            recalculate(op);
        }
    }

    private synchronized boolean renewDefault(Permission permission) {
        if (!fields.permissions.containsKey(normal(permission.getName()))) {
            return false;
        }
        for (boolean op : OP_LEVELS) {
            fields.defaultPerms.get(op).remove(permission);
        }
        enterDefault(permission);
        return true;
    }

    @Override
    public synchronized void subscribeToPermission(String name, Permissible subscriber) {
        String key = normal(name);
        Map<Permissible, Boolean> subscribers = fields.permSubs.get(key);
        if (subscribers == null) {
            subscribers = new WeakHashMap<>();
            fields.permSubs.put(key, subscribers);
        }
        subscribers.remove(subscriber); // the object of an earlier visit equals the new one and would stay the key
        subscribers.put(subscriber, true);
    }

    @Override
    public synchronized void unsubscribeFromPermission(String name, Permissible subscriber) {
        Map<Permissible, Boolean> subscribers = fields.permSubs.get(normal(name));
        if (subscribers != null) {
            subscribers.remove(subscriber);
            if (subscribers.isEmpty()) {
                fields.permSubs.remove(normal(name));
            }
        }
    }

    @Override
    public Set<Permissible> getPermissionSubscriptions(String name) {
        return namesIn(() -> fields.permSubs.get(normal(name)));
    }

    /** A map of a plugin asks every player for his permissions when somebody reads its keys. That may take locks of the plugin. */
    private Set<Permissible> namesIn(Supplier<Map<Permissible, Boolean>> source) {
        Map<Permissible, Boolean> subscribers;
        synchronized (this) {
            subscribers = source.get();
            if (subscribers == null) {
                return Set.of();
            }
            if (subscribers instanceof WeakHashMap) {
                return Set.copyOf(subscribers.keySet());
            }
        }
        return Set.copyOf(subscribers.keySet());
    }

    @Override
    public synchronized void subscribeToDefaultPerms(boolean op, Permissible subscriber) {
        fields.defSubs.computeIfAbsent(op, ignored -> new WeakHashMap<>()).put(subscriber, true);
    }

    @Override
    public synchronized void unsubscribeFromDefaultPerms(boolean op, Permissible subscriber) {
        Map<Permissible, Boolean> subscribers = fields.defSubs.get(op);
        if (subscribers != null) {
            subscribers.remove(subscriber);
        }
    }

    @Override
    public Set<Permissible> getDefaultPermSubscriptions(boolean op) {
        return namesIn(() -> fields.defSubs.get(op));
    }
}
