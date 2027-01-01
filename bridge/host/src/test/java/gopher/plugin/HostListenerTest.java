package gopher.plugin;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

import java.lang.reflect.Proxy;
import java.util.ArrayList;
import java.util.List;
import org.bukkit.event.Cancellable;
import org.bukkit.event.Event;
import org.bukkit.event.EventException;
import org.bukkit.event.EventPriority;
import org.bukkit.event.HandlerList;
import org.bukkit.event.Listener;
import org.bukkit.plugin.EventExecutor;
import org.bukkit.plugin.Plugin;
import org.junit.jupiter.api.Test;

class HostListenerTest {
    private static class Change extends Event implements Cancellable {
        private static final HandlerList HANDLERS = new HandlerList();
        int checks;
        boolean cancelled;

        @Override
        public HandlerList getHandlers() {
            return HANDLERS;
        }

        @Override
        public boolean isCancelled() {
            checks++;
            return cancelled;
        }

        @Override
        public void setCancelled(boolean cancelled) {
            this.cancelled = cancelled;
        }
    }

    private static final class Special extends Change {}

    private int reads;
    private long now;
    private final Activity activity = new Activity(null, () -> {
        reads++;
        return now;
    }, (work, times, within, longest) -> {});

    private static HostListener handler(boolean annotated, EventExecutor target) {
        Plugin plugin = (Plugin) Proxy.newProxyInstance(Plugin.class.getClassLoader(),
                new Class<?>[] {Plugin.class}, (self, method, arguments) -> "Test");
        return new HostListener(new Listener() {}, target, EventPriority.NORMAL, plugin, true, 3, Special.class, annotated);
    }

    @Test
    void ignoredListenersNeverReadTheClock() throws EventException {
        HostListener listener = handler(true, (self, event) -> { throw new AssertionError(); });
        Special cancelled = new Special();
        cancelled.setCancelled(true);
        listener.dispatch(cancelled, activity);
        listener.dispatch(new Change(), activity);
        assertEquals(1, cancelled.checks);
        assertEquals(0, reads);
        assertEquals(0, listener.timing().calls());
    }

    @Test
    void customExecutorsReceiveTheWholeListAndShareTheWatchdogClock() throws EventException {
        HostListener listener = handler(false, (self, event) -> now += 71);
        Change change = new Change();
        activity.open();
        listener.dispatch(change, activity);
        assertEquals(1, change.checks);
        assertEquals(2, reads);
        assertEquals(1, listener.timing().calls());
        assertEquals(71, listener.timing().nanos());
        assertEquals(List.of(new Ledger.Entry(new Ledger.Work(3, change.getEventName()), 71)), activity.close().entries());
        listener.callEvent(change);
        assertEquals(2, listener.timing().calls());
        assertEquals(2, reads);
    }

    @Test
    void aFailureStillRestoresTheParentAndChargesNestedWorkSeparately() {
        List<Integer> running = new ArrayList<>();
        activity.sendTo((plugin, since, depth) -> running.add(plugin));
        HostListener listener = handler(true, (self, event) -> {
            now += 7;
            activity.enter(5, "nested");
            now += 11;
            activity.leave();
            throw new EventException();
        });
        Special event = new Special();
        activity.open();
        activity.enter(1, "parent");
        assertThrows(EventException.class, () -> listener.dispatch(event, activity));
        activity.leave();
        assertEquals(List.of(1, 3, 5, 3, 1, Activity.NOBODY), running);
        assertEquals(18, listener.timing().nanos());
        assertEquals(7, activity.close().entries().get(1).nanos());
    }
}
