package gopher.plugin;

import gopher.gen.Layout;
import java.util.ArrayList;
import java.util.List;
import java.util.function.BooleanSupplier;
import org.bukkit.event.Event;
import org.bukkit.event.HandlerList;
import org.bukkit.plugin.RegisteredListener;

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

    // Siblings such as the two vehicle collisions share a HandlerList. A feed may include subclasses
    // (e.g. damage by an entity). Whoever registers directly on the list or brings an executor may want all of it.
    private record Feed(Class<? extends Event> type, HandlerList handlers) {
        boolean hasListener() {
            for (RegisteredListener listener : handlers.getRegisteredListeners()) {
                if (!(listener instanceof HostListener own) || !own.isPicky || own.event.isAssignableFrom(type)
                        || type.isAssignableFrom(own.event)) {
                    return true;
                }
            }
            return false;
        }
    }

    private static final class Entry {
        private final int coreEvent;
        private final List<Feed> feeds = new ArrayList<>();
        private BooleanSupplier needed = () -> false;
        private boolean wanted;

        Entry(int coreEvent) {
            this.coreEvent = coreEvent;
        }

        boolean hasListener() {
            if (needed.getAsBoolean()) {
                return true;
            }
            for (int i = 0; i < feeds.size(); i++) {
                if (feeds.get(i).hasListener()) {
                    return true;
                }
            }
            return false;
        }
    }

    private final Entry[] byEvent = new Entry[Layout.WANTED_BITS];
    // Keep the tick's scan compact even when several Bukkit events feed the same core event.
    private final List<Entry> entries = new ArrayList<>();
    private Switch target = (event, wanted) -> {};

    private Entry entry(int number) {
        Entry entry = byEvent[number];
        if (entry == null) {
            byEvent[number] = entry = new Entry(number);
            entries.add(entry);
        }
        return entry;
    }

    /** Starts reporting to the target. Every event counts as switched off there. */
    public void sendTo(Switch target) {
        this.target = target;
        for (Entry entry : entries) {
            entry.wanted = false;
        }
        refresh();
    }

    public void feeds(int coreEvent, Class<? extends Event> event) {
        entry(coreEvent).feeds.add(new Feed(event, HostPluginManager.handlersOf(event)));
    }

    /** Asks for a core event even while no plugin listens, because the host has work of its own then. */
    public void always(int coreEvent) {
        when(coreEvent, () -> true);
    }

    /** The same for as long as the host has such work. It is asked once per tick, too. */
    public void when(int coreEvent, BooleanSupplier needed) {
        entry(coreEvent).needed = needed;
    }

    /** Server thread only. */
    public void refresh() {
        for (int i = 0; i < entries.size(); i++) {
            Entry entry = entries.get(i);
            boolean wanted = entry.hasListener();
            if (wanted != entry.wanted) {
                entry.wanted = wanted;
                target.set(entry.coreEvent, wanted);
            }
        }
    }
}
