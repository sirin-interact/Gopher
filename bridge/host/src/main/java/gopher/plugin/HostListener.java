package gopher.plugin;

import org.bukkit.event.Event;
import org.bukkit.event.EventException;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.plugin.EventExecutor;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.RegisteredListener;

/** A listener that knows its plugin's index and adds up its own time. */
public final class HostListener extends RegisteredListener {
    final int plugin;
    final Class<? extends Event> event;
    /** Its executor leaves out other events of the same list. That of a plugin may want them all. */
    final boolean isPicky;
    private long calls;
    private long nanos;

    HostListener(Listener listener, EventExecutor executor, EventPriority priority, Plugin plugin,
            boolean ignoreCancelled, int index, Class<? extends Event> event, boolean isPicky) {
        super(listener, executor, priority, plugin, ignoreCancelled);
        this.plugin = index;
        this.event = event;
        this.isPicky = isPicky;
    }

    /** Async events may lose a count here. The numbers are for people, not for accounting. */
    @Override
    public void callEvent(Event event) throws EventException {
        long start = System.nanoTime();
        try {
            super.callEvent(event);
        } finally {
            calls++;
            nanos += System.nanoTime() - start;
        }
    }

    HandlerTiming timing() {
        return new HandlerTiming(getPlugin().getName(), event.getSimpleName(),
                getListener().getClass().getName(), calls, nanos);
    }
}
