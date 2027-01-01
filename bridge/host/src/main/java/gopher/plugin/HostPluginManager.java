package gopher.plugin;

import com.destroystokyo.paper.event.server.ServerExceptionEvent;
import com.destroystokyo.paper.exception.ServerEventException;
import io.papermc.paper.plugin.PermissionManager;
import io.papermc.paper.plugin.configuration.PluginMeta;
import java.io.File;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.util.List;
import java.util.Set;
import java.util.logging.Level;
import org.bukkit.Bukkit;
import org.bukkit.event.Event;
import org.bukkit.event.EventPriority;
import org.bukkit.event.HandlerList;
import org.bukkit.event.Listener;
import org.bukkit.permissions.Permissible;
import org.bukkit.permissions.Permission;
import org.bukkit.plugin.EventExecutor;
import org.bukkit.plugin.IllegalPluginAccessException;
import org.bukkit.plugin.InvalidPluginException;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.PluginLoader;
import org.bukkit.plugin.PluginManager;
import org.bukkit.plugin.RegisteredListener;
import org.bukkit.plugin.SimplePluginManager;

/** The object SimplePluginManager hands every call to. */
public abstract class HostPluginManager implements PluginManager {
    private PluginHost plugins;
    private Activity activity;
    private PermissionManager permissions;

    public void attach(SimplePluginManager shell, PluginHost plugins) {
        this.plugins = plugins;
        plugins.showIn(shell);
        activity = plugins.activity();
        permissions = new PermissionRegistry(shell);
    }

    @Override
    public void registerInterface(Class<? extends PluginLoader> loader) {
        throw new UnsupportedOperationException("Gopher loads plugins only from jar files");
    }

    @Override
    public Plugin getPlugin(String name) {
        return plugins.plugin(name);
    }

    @Override
    public Plugin[] getPlugins() {
        return plugins.plugins();
    }

    @Override
    public boolean isPluginEnabled(String name) {
        return isPluginEnabled(getPlugin(name));
    }

    @Override
    public boolean isPluginEnabled(Plugin plugin) {
        return plugin != null && plugin.isEnabled();
    }

    @Override
    public Plugin loadPlugin(File file) throws InvalidPluginException {
        return plugins.loadLate(file.toPath());
    }

    @Override
    public Plugin[] loadPlugins(File folder) {
        throw new UnsupportedOperationException("Gopher loads the plugin folder itself");
    }

    @Override
    public Plugin[] loadPlugins(File[] files) {
        throw new UnsupportedOperationException("Gopher loads the plugin folder itself");
    }

    @Override
    public void enablePlugin(Plugin plugin) {
        plugins.enable(plugin);
    }

    @Override
    public void disablePlugin(Plugin plugin) {
        plugins.disable(plugin);
    }

    @Override
    public void disablePlugins() {
        plugins.disableAll();
    }

    @Override
    public void clearPlugins() {
        disablePlugins();
        permissions.clearPermissions();
    }

    @Override
    public boolean isTransitiveDependency(PluginMeta plugin, PluginMeta dependency) {
        return plugins.dependsOn(plugin, dependency);
    }

    @Override
    public boolean useTimings() {
        return false;
    }

    @Override
    public void callEvent(Event event) {
        boolean onServerThread = Bukkit.isPrimaryThread();
        if (event.isAsynchronous() == onServerThread) {
            throw new IllegalStateException(event.getEventName() + " may only be triggered "
                    + (onServerThread ? "asynchronously." : "synchronously."));
        }
        for (RegisteredListener listener : event.getHandlers().getRegisteredListeners()) {
            if (listener.getPlugin().isEnabled()) {
                call(listener, event, onServerThread);
            }
        }
    }

    private void call(RegisteredListener listener, Event event, boolean onServerThread) {
        try {
            if (listener instanceof HostListener own) {
                own.dispatch(event, onServerThread ? activity : null);
                return;
            }
            activity.enter(plugins.indexOf(listener.getPlugin()), event);
            try {
                listener.callEvent(event);
            } finally {
                activity.leave();
            }
        } catch (Throwable e) {
            report(listener, event, e);
        }
    }

    private void report(RegisteredListener listener, Event event, Throwable failure) {
        Plugin plugin = listener.getPlugin();
        String message = "Could not pass event " + event.getEventName() + " to " + plugin.getPluginMeta().getDisplayName();
        PluginLog.failure(plugin, Level.SEVERE, message, failure);
        if (!(event instanceof ServerExceptionEvent)) {
            callEvent(new ServerExceptionEvent(
                    new ServerEventException(message, failure, plugin, listener.getListener(), event)));
        }
    }

    @Override
    public void registerEvents(Listener listener, Plugin plugin) {
        requireEnabled(plugin, listener);
        ListenerScanner.scan(listener, plugin, plugins.indexOf(plugin))
                .forEach((event, listeners) -> {
                    plugins.silence().listens(plugin, event);
                    handlersOf(event).registerAll(listeners);
                });
        plugins.subscriptionsChanged();
    }

    @Override
    public void registerEvent(Class<? extends Event> event, Listener listener, EventPriority priority,
            EventExecutor executor, Plugin plugin) {
        registerEvent(event, listener, priority, executor, plugin, false);
    }

    @Override
    public void registerEvent(Class<? extends Event> event, Listener listener, EventPriority priority,
            EventExecutor executor, Plugin plugin, boolean ignoreCancelled) {
        requireEnabled(plugin, event);
        plugins.silence().listens(plugin, event);
        handlersOf(event).register(new HostListener(
                listener, executor, priority, plugin, ignoreCancelled, plugins.indexOf(plugin), event, false));
        plugins.subscriptionsChanged();
    }

    private static void requireEnabled(Plugin plugin, Object what) {
        if (!plugin.isEnabled()) {
            throw new IllegalPluginAccessException("Plugin attempted to register " + what + " while not enabled");
        }
    }

    /** The list belongs to the nearest class that declares getHandlerList. */
    static HandlerList handlersOf(Class<? extends Event> event) {
        for (Class<?> type = event; Event.class.isAssignableFrom(type); type = type.getSuperclass()) {
            try {
                Method method = type.getDeclaredMethod("getHandlerList");
                method.setAccessible(true);
                return (HandlerList) method.invoke(null);
            } catch (NoSuchMethodException e) {
                continue;
            } catch (IllegalAccessException | InvocationTargetException e) {
                throw new IllegalPluginAccessException("Cannot get the handler list of " + type.getName() + ": " + e);
            }
        }
        throw new IllegalPluginAccessException("Unable to find handler list for event " + event.getName()
                + ". Static getHandlerList method required!");
    }

    @Override
    public void overridePermissionManager(Plugin plugin, PermissionManager manager) {
        plugin.getLogger().info("Replaces the permission manager of the server");
        permissions = manager;
    }

    @Override
    public Permission getPermission(String name) {
        return permissions.getPermission(name);
    }

    @Override
    public void addPermission(Permission permission) {
        permissions.addPermission(permission);
    }

    @Override
    public void addPermissions(List<Permission> added) {
        permissions.addPermissions(added);
    }

    @Override
    public void removePermission(Permission permission) {
        permissions.removePermission(permission);
    }

    @Override
    public void removePermission(String name) {
        permissions.removePermission(name);
    }

    @Override
    public void clearPermissions() {
        permissions.clearPermissions();
    }

    @Override
    public Set<Permission> getDefaultPermissions(boolean op) {
        return permissions.getDefaultPermissions(op);
    }

    @Override
    public void recalculatePermissionDefaults(Permission permission) {
        permissions.recalculatePermissionDefaults(permission);
    }

    @Override
    public void subscribeToPermission(String name, Permissible subscriber) {
        permissions.subscribeToPermission(name, subscriber);
    }

    @Override
    public void unsubscribeFromPermission(String name, Permissible subscriber) {
        permissions.unsubscribeFromPermission(name, subscriber);
    }

    @Override
    public Set<Permissible> getPermissionSubscriptions(String name) {
        return permissions.getPermissionSubscriptions(name);
    }

    @Override
    public void subscribeToDefaultPerms(boolean op, Permissible subscriber) {
        permissions.subscribeToDefaultPerms(op, subscriber);
    }

    @Override
    public void unsubscribeFromDefaultPerms(boolean op, Permissible subscriber) {
        permissions.unsubscribeFromDefaultPerms(op, subscriber);
    }

    @Override
    public Set<Permissible> getDefaultPermSubscriptions(boolean op) {
        return permissions.getDefaultPermSubscriptions(op);
    }

    @Override
    public Set<Permission> getPermissions() {
        return permissions.getPermissions();
    }
}
