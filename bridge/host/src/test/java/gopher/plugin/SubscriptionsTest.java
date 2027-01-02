package gopher.plugin;

import static org.junit.jupiter.api.Assertions.assertEquals;

import java.lang.reflect.Proxy;
import java.util.ArrayList;
import java.util.List;
import org.bukkit.event.Event;
import org.bukkit.event.EventPriority;
import org.bukkit.event.HandlerList;
import org.bukkit.event.Listener;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.RegisteredListener;
import org.junit.jupiter.api.Test;

class SubscriptionsTest {
    private static class Hit extends Event {
        private static final HandlerList HANDLERS = new HandlerList();

        @Override
        public HandlerList getHandlers() {
            return HANDLERS;
        }

        public static HandlerList getHandlerList() {
            return HANDLERS;
        }
    }

    private static final class Arrow extends Hit {}

    private static final class Sword extends Hit {}

    private final List<String> told = new ArrayList<>();
    private final Plugin plugin = (Plugin) Proxy.newProxyInstance(Plugin.class.getClassLoader(),
            new Class<?>[] {Plugin.class}, (self, method, arguments) -> "Test");

    private List<String> refreshed(Subscriptions all) {
        told.clear();
        all.refresh();
        return List.copyOf(told);
    }

    /** Plugins change the lists behind our back, also by way of the list itself. */
    @Test
    void everyChangeOfTheListsIsSeen() {
        Subscriptions all = new Subscriptions();
        all.feeds(1, Arrow.class);
        all.feeds(2, Sword.class);
        all.always(3);
        all.sendTo((event, wanted) -> told.add(event + " " + wanted));
        assertEquals(List.of("3 true"), told);
        assertEquals(List.of(), refreshed(all));

        HostListener arrows = new HostListener(new Listener() {}, (self, event) -> {}, EventPriority.NORMAL, plugin, false, 0,
                Arrow.class, true);
        Hit.HANDLERS.register(arrows);
        assertEquals(List.of("1 true"), refreshed(all));
        assertEquals(List.of(), refreshed(all));

        RegisteredListener foreign = new RegisteredListener(new Listener() {}, (self, event) -> {}, EventPriority.LOW, plugin, false);
        Hit.HANDLERS.register(foreign);
        assertEquals(List.of("2 true"), refreshed(all));
        Hit.HANDLERS.unregister(arrows);
        assertEquals(List.of(), refreshed(all));
        Hit.HANDLERS.unregister(foreign);
        assertEquals(List.of("1 false", "2 false"), refreshed(all));
        for (int i = 0; i < 20; i++) {
            Hit.HANDLERS.register(arrows);
            assertEquals(List.of("1 true"), refreshed(all));
            Hit.HANDLERS.unregister(arrows);
            assertEquals(List.of("1 false"), refreshed(all));
        }
    }
}
