package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.elsewhere;
import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.holds;
import static gopher.value.Check.same;

import gopher.gen.Events;
import gopher.gen.Out;
import gopher.live.core.EventSamples;
import gopher.live.core.MemoryCore;
import java.io.IOException;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import java.util.function.Consumer;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.entity.Player;
import org.bukkit.event.Cancellable;
import org.bukkit.event.Event;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.HandlerList;
import org.bukkit.event.Listener;
import org.bukkit.event.block.BlockPlaceEvent;
import org.bukkit.event.entity.EntityDeathEvent;
import org.bukkit.event.player.PlayerMoveEvent;
import org.bukkit.plugin.RegisteredListener;

/** The way of events from the core to plugins and back. */
final class EventChecks {
    /** The host deals with these itself. */
    private static final Set<Integer> NOT_FOR_LISTENERS = Set.of(Events.PluginMessage.NUMBER);

    private EventChecks() {}

    /** Hears everything that any plugin could hear. */
    private static void listening(Consumer<Event> handler, Runnable action) {
        RegisteredListener listener = new RegisteredListener(new Listener() {}, (ignored, event) -> handler.accept(event),
                EventPriority.NORMAL, Anybody.PLUGIN, false);
        List<HandlerList> lists = HandlerList.getHandlerLists();
        lists.forEach(list -> list.register(listener));
        LiveChecks.runtime.plugins().subscriptions().refresh();
        try {
            action.run();
        } finally {
            lists.forEach(list -> list.unregister(listener));
        }
    }

    private static MemoryCore.Answer fire(EventSamples.Kind kind) {
        MemoryCore.Answer[] answer = new MemoryCore.Answer[1];
        Out fields = new Out();
        kind.write(fields);
        Runnable firing = () -> answer[0] = core.fire(kind.number(), fields);
        try {
            if (kind.async()) {
                elsewhere(firing);
            } else {
                firing.run();
            }
        } catch (InterruptedException e) {
            throw new IllegalStateException(e);
        }
        return answer[0];
    }

    /** Every event of the schema becomes one of the API, whose methods all answer. */
    public static void everyEventArrives() throws IOException {
        core.sendEverything(true);
        Set<String> failed = new TreeSet<>();
        for (EventSamples.Kind kind : new EventSamples(LiveChecks.schema, core).kinds()) {
            if (kind.number() == Events.ChunkGenerate.NUMBER) { // needs a world with a generator, see TerrainChecks
                continue;
            }
            Set<String> seen = new HashSet<>();
            listening(event -> {
                seen.add(event.getEventName());
                for (Method method : event.getClass().getMethods()) {
                    if (reads(method)) {
                        try {
                            method.invoke(event);
                        } catch (InvocationTargetException e) {
                            failed.add(kind.name() + ": " + event.getEventName() + '.' + method.getName() + " " + e.getCause());
                        } catch (IllegalAccessException e) {
                            failed.add(kind.name() + ": " + e);
                        }
                    }
                }
            }, () -> fire(kind));
            if (seen.isEmpty() && !NOT_FOR_LISTENERS.contains(kind.number())) {
                failed.add(kind.name() + " does not arrive");
            }
        }
        core.sendEverything(false);
        same(Set.of(), failed);
    }

    /** These go to the channels of plugins and are no event of the API. */
    public static void messagesOfClientsArrive() {
        Player alice = LiveChecks.player("Alice");
        List<String> heard = new ArrayList<>();
        Bukkit.getMessenger().registerIncomingPluginChannel(Anybody.PLUGIN, "gopher:test",
                (channel, player, data) -> heard.add(channel + ' ' + player.getName() + ' ' + data.length));
        core.fire(Events.PluginMessage.NUMBER, out -> {
            out.i32(alice.getEntityId());
            out.str("gopher:test");
            out.bytes(new byte[3]);
        });
        Bukkit.getMessenger().unregisterIncomingPluginChannel(Anybody.PLUGIN);
        same(List.of("gopher:test Alice 3"), heard);
    }

    private static boolean reads(Method method) {
        return method.getParameterCount() == 0 && !Modifier.isStatic(method.getModifiers())
                && method.getDeclaringClass() != Object.class && method.getReturnType() != void.class
                && !method.getName().equals("callEvent");
    }

    /** When a plugin forbids what the core lets it forbid, the core hears of it. */
    public static void everyRefusalArrives() throws IOException {
        core.sendEverything(true);
        Set<String> ignored = new TreeSet<>();
        for (EventSamples.Kind kind : new EventSamples(LiveChecks.schema, core).kinds()) {
            if (!kind.cancellable()) {
                continue;
            }
            List<MemoryCore.Answer> answers = new ArrayList<>();
            listening(event -> {
                if (event instanceof Cancellable cancellable) {
                    cancellable.setCancelled(true);
                }
            }, () -> answers.add(fire(kind)));
            if (!answers.getFirst().cancelled()) {
                ignored.add(kind.name());
            }
        }
        core.sendEverything(false);
        same(Set.of(), ignored);
    }

    public static void handlersChangeWhatHappens() {
        int alice = LiveChecks.player("Alice").getEntityId();
        Location aside = new Location(world(), 7.5, 64, 7.5);
        listening(event -> {
            if (event instanceof PlayerMoveEvent move) {
                move.setTo(aside);
            }
        }, () -> core.move(alice, 1, 64, 1));
        same(aside, LiveChecks.player("Alice").getLocation());
        listening(event -> {
            if (event instanceof PlayerMoveEvent move) {
                move.setCancelled(true);
            }
        }, () -> holds(!core.move(alice, 1, 64, 1), "refused"));
        same(aside, LiveChecks.player("Alice").getLocation());
    }

    public static void whoeverHearsOfADeathKnowsItsCause() {
        Listener listener = new Listener() {
            @EventHandler
            void on(EntityDeathEvent event) {}
        };
        ticks(1);
        same(false, core.wants(Events.EntityDamage.NUMBER));
        Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
        ticks(1);
        same(true, core.wants(Events.EntityDamage.NUMBER));
        HandlerList.unregisterAll(listener);
        ticks(1);
    }

    /** During the event the new block seems to be there already. The core places it afterwards, or not at all. */
    public static void aPlacedBlockIsSeenBeforeItIsThere() {
        int alice = LiveChecks.player("Alice").getEntityId();
        Block block = world().getBlockAt(30, 64, 30);
        List<Material> seen = new ArrayList<>();
        Consumer<Event> look = event -> {
            if (event instanceof BlockPlaceEvent place) {
                seen.add(place.getBlock().getType());
                seen.add(block.getType());
                seen.add(place.getBlockReplacedState().getType());
                place.setCancelled(true);
            }
        };
        listening(look, () -> holds(!core.place(alice, 30, 64, 30, Material.STONE), "refused"));
        same(List.of(Material.STONE, Material.STONE, Material.AIR), seen);
        same(Material.AIR, block.getType());
    }
}
