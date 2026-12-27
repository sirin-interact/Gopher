package gopher.scenario;

import com.sun.management.ThreadMXBean;
import java.lang.management.ManagementFactory;
import org.bukkit.Bukkit;
import org.bukkit.event.Event;
import org.bukkit.event.EventHandler;
import org.bukkit.event.HandlerList;
import org.bukkit.event.Listener;
import org.bukkit.plugin.Plugin;

/** Measures what the plugin manager adds to a handler. */
public final class EventCost {
    private static final int CALLS = 2_000_000;
    private static final int ROUNDS = 5;

    private EventCost() {}

    /** An event that nobody else knows. */
    public static final class Probe extends Event {
        private static final HandlerList HANDLERS = new HandlerList();
        private int seen;

        @Override
        public HandlerList getHandlers() {
            return HANDLERS;
        }

        public static HandlerList getHandlerList() {
            return HANDLERS;
        }
    }

    /** The cheapest possible handler. */
    public static final class Counter implements Listener {
        @EventHandler
        public void on(Probe event) {
            event.seen++;
        }
    }

    static void run(Plugin plugin) {
        Bukkit.getPluginManager().registerEvents(new Counter(), plugin);
        Probe event = new Probe();
        ThreadMXBean threads = (ThreadMXBean) ManagementFactory.getThreadMXBean();
        long nanos = 0;
        long bytes = 0;
        for (int round = 0; round < ROUNDS; round++) {
            long allocated = threads.getCurrentThreadAllocatedBytes();
            long start = System.nanoTime();
            for (int i = 0; i < CALLS; i++) {
                Bukkit.getPluginManager().callEvent(event);
            }
            nanos = System.nanoTime() - start;
            bytes = threads.getCurrentThreadAllocatedBytes() - allocated;
        }
        Scenario.result("event.handled", event.seen == CALLS * ROUNDS);
        Scenario.result("event.nanos", nanos / CALLS);
        Scenario.result("event.bytes", bytes / CALLS);
    }
}
