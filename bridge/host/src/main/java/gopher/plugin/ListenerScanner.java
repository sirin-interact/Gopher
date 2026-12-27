package gopher.plugin;

import java.lang.reflect.Method;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.bukkit.event.Event;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.plugin.EventExecutor;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.RegisteredListener;

/** Finds the @EventHandler methods of a listener. */
final class ListenerScanner {
    private ListenerScanner() {}

    static Map<Class<? extends Event>, Set<RegisteredListener>> scan(Listener listener, Plugin plugin, int index) {
        Set<Method> methods = new LinkedHashSet<>();
        try {
            methods.addAll(List.of(listener.getClass().getMethods()));
            methods.addAll(List.of(listener.getClass().getDeclaredMethods()));
        } catch (NoClassDefFoundError e) {
            plugin.getLogger().severe("Cannot register the events of " + listener.getClass().getName()
                    + " because " + e.getMessage() + " does not exist");
            return Map.of();
        }
        Map<Class<? extends Event>, Set<RegisteredListener>> listeners = new HashMap<>();
        for (Method method : methods) {
            EventHandler handler = method.getAnnotation(EventHandler.class);
            if (handler == null || method.isBridge() || method.isSynthetic()) {
                continue;
            }
            if (method.getParameterCount() != 1 || !Event.class.isAssignableFrom(method.getParameterTypes()[0])) {
                plugin.getLogger().severe("Ignoring the event handler " + method.toGenericString()
                        + ": it must take one event");
                continue;
            }
            Class<? extends Event> event = method.getParameterTypes()[0].asSubclass(Event.class);
            listeners.computeIfAbsent(event, ignored -> new HashSet<>()).add(new HostListener(listener,
                    EventExecutor.create(method, event), handler.priority(), plugin, handler.ignoreCancelled(),
                    index, event));
        }
        return listeners;
    }
}
