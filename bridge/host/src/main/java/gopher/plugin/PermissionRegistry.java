package gopher.plugin;

import io.papermc.paper.plugin.PermissionManager;
import java.util.Collections;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.WeakHashMap;
import org.bukkit.permissions.Permissible;
import org.bukkit.permissions.Permission;
import org.bukkit.plugin.SimplePluginManager;

/**
 * Permissions and who waits for changes to them. The maps stay in the fields of SimplePluginManager: permission plugins
 * replace them there, so they are looked up on every call and only through get, put and remove.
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
    public Permission getPermission(String name) {
        return fields.permissions.get(normal(name));
    }

    @Override
    public Set<Permission> getPermissions() {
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

    private void enter(Permission permission) {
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
    public void removePermission(String name) {
        Permission removed = fields.permissions.remove(normal(name));
        if (removed != null) {
            fields.defaultPerms.values().forEach(defaults -> defaults.remove(removed));
        }
    }

    @Override
    public void clearPermissions() {
        fields.permissions.clear();
        fields.defaultPerms.values().forEach(Set::clear);
    }

    @Override
    public Set<Permission> getDefaultPermissions(boolean op) {
        return Collections.unmodifiableSet(fields.defaultPerms.get(op));
    }

    /** Some plugins ask for the permission of something that is gone. */
    @Override
    public void recalculatePermissionDefaults(Permission permission) {
        if (permission == null || !fields.permissions.containsKey(normal(permission.getName()))) {
            return;
        }
        for (boolean op : OP_LEVELS) {
            fields.defaultPerms.get(op).remove(permission);
        }
        enterDefault(permission);
        for (boolean op : OP_LEVELS) {
            recalculate(op);
        }
    }

    @Override
    public void subscribeToPermission(String name, Permissible subscriber) {
        String key = normal(name);
        Map<Permissible, Boolean> subscribers = fields.permSubs.get(key);
        if (subscribers == null) {
            subscribers = new WeakHashMap<>();
            fields.permSubs.put(key, subscribers);
        }
        subscribers.put(subscriber, true);
    }

    @Override
    public void unsubscribeFromPermission(String name, Permissible subscriber) {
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
        Map<Permissible, Boolean> subscribers = fields.permSubs.get(normal(name));
        return subscribers == null ? Set.of() : Set.copyOf(subscribers.keySet());
    }

    @Override
    public void subscribeToDefaultPerms(boolean op, Permissible subscriber) {
        fields.defSubs.computeIfAbsent(op, ignored -> new WeakHashMap<>()).put(subscriber, true);
    }

    @Override
    public void unsubscribeFromDefaultPerms(boolean op, Permissible subscriber) {
        Map<Permissible, Boolean> subscribers = fields.defSubs.get(op);
        if (subscribers != null) {
            subscribers.remove(subscriber);
        }
    }

    @Override
    public Set<Permissible> getDefaultPermSubscriptions(boolean op) {
        Map<Permissible, Boolean> subscribers = fields.defSubs.get(op);
        return subscribers == null ? Set.of() : Set.copyOf(subscribers.keySet());
    }
}
