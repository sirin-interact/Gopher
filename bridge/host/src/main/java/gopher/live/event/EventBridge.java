package gopher.live.event;

import gopher.boot.HostContext;
import gopher.gen.Err;
import gopher.gen.Event;
import gopher.gen.Layout;
import gopher.gen.OpException;
import gopher.gen.Pos;
import gopher.live.Live;
import gopher.plugin.PluginHost;
import gopher.plugin.Subscriptions;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;
import java.util.function.BooleanSupplier;
import java.util.function.Consumer;
import org.bukkit.Bukkit;
import org.bukkit.event.Cancellable;
import org.bukkit.event.HandlerList;

/** Turns events of the core into those of the API, and what the handlers have changed into the answer. */
public final class EventBridge {
    private final Consumer<Event>[] handlers;
    private Subscriptions subscriptions;

    @SuppressWarnings({"unchecked", "rawtypes"})
    public EventBridge() {
        handlers = new Consumer[Layout.WANTED_BITS];
    }

    /** Must run after all API constants are initialised, because it loads event classes. */
    public void start() {
        subscriptions = PluginHost.current().subscriptions();
        LoginEvents.register(this);
        PlayerEvents.register(this);
        BlockEvents.register(this);
        MinorEvents.register(this);
        EntityEvents.register(this);
        LifeEvents.register(this);
        WorldEvents.register(this);
        OrnamentEvents.register(this);
        InventoryEvents.register(this);
        ServerEvents.register(this);
        DetailEvents.register(this);
        StationEvents.register(this);
        NoiseEvents.register(this);
        ProgressEvents.register(this);
        HandEvents.register(this);
        ItemEvents.register(this);
        DataEvents.register(this);
        WindowEvents.register(this);
        DoingEvents.register(this);
        MobEvents.register(this);
        ActEvents.register(this);
        MomentEvents.register(this);
        FrequentEvents.register(this);
        SearchEvents.register(this);
        RaidEvents.register(this);
    }

    /** Names the events of the API that a listener may be registered for to get this one of the core. */
    @SafeVarargs
    final <E extends Event> void on(int number, Consumer<E> handler, Class<? extends org.bukkit.event.Event>... fed) {
        handlers[number] = cast(handler);
        for (Class<? extends org.bukkit.event.Event> type : fed) {
            subscriptions.feeds(number, type);
        }
    }

    /** For events that the host itself needs. */
    void always(int number) {
        subscriptions.always(number);
    }

    void when(int number, BooleanSupplier needed) {
        subscriptions.when(number, needed);
    }

    @SuppressWarnings("unchecked")
    private static <E extends Event> Consumer<Event> cast(Consumer<E> handler) {
        return (Consumer<Event>) (Consumer<?>) handler;
    }

    /** Comes before the tasks of the tick. */
    public void tickBegins(int tick) {
        ServerEvents.tickBegins(tick);
    }

    public void dispatch(Event event) {
        Consumer<Event> handler = event.number >= 0 && event.number < handlers.length ? handlers[event.number] : null;
        if (handler == null) {
            Live.logger().warning("The core sent event " + event.number + ", which nobody handles");
            return;
        }
        try {
            handler.accept(event);
        } catch (Wire.Gone nobody) {
            Live.logger().fine(() -> "Event " + event.number + " comes too late: " + nobody.getMessage());
        } catch (OpException e) {
            if (e.code != Err.GONE || !Live.onServerThread() || Live.leavers().isEmpty()) {
                throw e;
            }
            Live.logger().fine(() -> "Event " + event.number + " is about a window of somebody who has left: " + e.getMessage());
        }
    }

    /** What is left of the command of a sign after the plugins had their say, or null for nothing. */
    public String signCommand(int player, Pos block, boolean front, String line) {
        return StationEvents.signCommand(player, block, front, line);
    }

    /** Runs the handlers. Answers whether the core may go on. */
    static boolean call(Event event, org.bukkit.event.Event converted) {
        Bukkit.getPluginManager().callEvent(converted);
        if (converted instanceof Cancellable cancellable && cancellable.isCancelled()) {
            event.cancelled(true);
            return false;
        }
        return true;
    }

    /** For the few events that belong there although others ask for them. */
    static void callOnServerThread(org.bukkit.event.Event event) {
        CompletableFuture<Void> done = new CompletableFuture<>();
        Live.nextTick(() -> {
            try {
                Bukkit.getPluginManager().callEvent(event);
            } finally {
                done.complete(null);
            }
        });
        while (!Bukkit.isStopping()) { // then no tick comes any more
            try {
                done.get(1, TimeUnit.SECONDS);
                return;
            } catch (TimeoutException e) {
                continue;
            } catch (InterruptedException | ExecutionException e) {
                throw new IllegalStateException(e);
            }
        }
    }

    /** Some events are missing in older versions of the API. */
    static boolean exists(String event) {
        return HostContext.current().synthesizer().exists(event);
    }

    static boolean hasListener(HandlerList list) {
        return list.getRegisteredListeners().length > 0;
    }
}
