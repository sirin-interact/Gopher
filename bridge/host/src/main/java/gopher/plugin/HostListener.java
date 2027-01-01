package gopher.plugin;

import org.bukkit.event.Cancellable;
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
    private final EventExecutor target;
    private long calls;
    private long nanos;

    HostListener(Listener listener, EventExecutor executor, EventPriority priority, Plugin plugin,
            boolean ignoreCancelled, int index, Class<? extends Event> event, boolean isPicky) {
        super(listener, executor, priority, plugin, ignoreCancelled);
        target = executor;
        this.plugin = index;
        this.event = event;
        this.isPicky = isPicky;
    }

    /** Custom executors may want all events on a shared list. Test cancellation just once, before timing. */
    void dispatch(Event incoming, Activity activity) throws EventException {
        if ((isPicky && !event.isInstance(incoming))
                || (isIgnoringCancelled() && incoming instanceof Cancellable c && c.isCancelled())) {
            return;
        }
        if (activity == null) {
            long start = System.nanoTime();
            try {
                target.execute(getListener(), incoming);
            } finally {
                took(System.nanoTime() - start);
            }
            return;
        }
        activity.enter(plugin, incoming);
        try {
            target.execute(getListener(), incoming);
        } finally {
            activity.leave(this);
        }
    }

    /** Async events may lose a count here. The numbers are for people, not for accounting. */
    void took(long elapsed) {
        calls++;
        nanos += elapsed;
    }

    /** Direct calls and asynchronous events run outside the server's activity stack. */
    @Override
    public void callEvent(Event event) throws EventException {
        dispatch(event, null);
    }

    HandlerTiming timing() {
        return new HandlerTiming(getPlugin().getName(), event.getSimpleName(),
                getListener().getClass().getName(), calls, nanos);
    }
}
