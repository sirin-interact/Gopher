package gopher.plugin;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import org.bukkit.event.Event;
import org.bukkit.event.HandlerList;

/**
 * Tells the core which of its events anybody listens to. One core event may feed several Bukkit events. Plugins can
 * change handler lists behind our back, so all of them are compared once per tick.
 */
public final class Subscriptions {
    /** Switches one core event on or off. */
    @FunctionalInterface
    public interface Switch {
        void set(int coreEvent, boolean wanted);
    }

    private static final class Entry {
        private final int coreEvent;
        private final List<HandlerList> handlers = new ArrayList<>();
        private boolean always;
        private boolean wanted;

        Entry(int coreEvent) {
            this.coreEvent = coreEvent;
        }

        boolean hasListener() {
            if (always) {
                return true;
            }
            for (HandlerList list : handlers) {
                if (list.getRegisteredListeners().length > 0) {
                    return true;
                }
            }
            return false;
        }
    }

    private final Map<Integer, Entry> byEvent = new HashMap<>();
    private Entry[] entries = {};
    private Switch target = (event, wanted) -> {};

    /** Starts reporting to the target. Every event counts as switched off there. */
    public void sendTo(Switch target) {
        this.target = target;
        for (Entry entry : entries) {
            entry.wanted = false;
        }
        refresh();
    }

    public void feeds(int coreEvent, Class<? extends Event> event) {
        Entry entry = byEvent.computeIfAbsent(coreEvent, Entry::new);
        entry.handlers.add(HostPluginManager.handlersOf(event));
        entries = byEvent.values().toArray(Entry[]::new);
    }

    /** Asks for a core event even while no plugin listens, because the host has work of its own then. */
    public void always(int coreEvent) {
        byEvent.computeIfAbsent(coreEvent, Entry::new).always = true;
        entries = byEvent.values().toArray(Entry[]::new);
    }

    /** Server thread only. */
    public void refresh() {
        for (Entry entry : entries) {
            boolean wanted = entry.hasListener();
            if (wanted != entry.wanted) {
                entry.wanted = wanted;
                target.set(entry.coreEvent, wanted);
            }
        }
    }
}
