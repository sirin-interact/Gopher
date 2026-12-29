package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.elsewhere;
import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.same;

import com.destroystokyo.paper.event.server.ServerTickEndEvent;
import com.destroystokyo.paper.event.server.ServerTickStartEvent;
import gopher.boot.HostContext;
import gopher.gen.Events;
import gopher.gen.Out;
import gopher.live.core.EventSamples;
import gopher.live.core.MemoryCore;
import gopher.live.event.EventBridge;
import gopher.plugin.Silence;
import gopher.value.Check;
import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStreamReader;
import java.lang.classfile.ClassFile;
import java.lang.classfile.MethodModel;
import java.lang.classfile.instruction.ConstantInstruction;
import java.lang.classfile.instruction.NewObjectInstruction;
import java.lang.constant.ClassDesc;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.net.URISyntaxException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.HashSet;
import gopher.testing.PackWriter;
import org.bukkit.NamespacedKey;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.StonecuttingRecipe;
import io.papermc.paper.event.server.ServerResourcesReloadedEvent;
import java.util.Map;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import java.util.function.Consumer;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.stream.Collectors;
import java.util.stream.Stream;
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
import org.bukkit.event.inventory.InventoryOpenEvent;
import org.bukkit.event.player.PlayerMoveEvent;
import org.bukkit.event.server.ServiceRegisterEvent;
import org.bukkit.event.server.ServiceUnregisterEvent;
import org.bukkit.plugin.RegisteredListener;

/** The way of events from the core to plugins and back. */
final class EventChecks {
    private static final Set<Integer> STATELY = Set.of(Events.NotePlays.NUMBER, Events.BeaconShines.NUMBER, Events.WorkBegins.NUMBER);
    /** The host deals with these itself, or they are about somebody whom it does not know here, see GuestChecks. */
    private static final Set<Integer> NOT_FOR_LISTENERS = Set.of(Events.PluginMessage.NUMBER, Events.MapRender.NUMBER, Events.GuestGone.NUMBER,
            Events.GuestClick.NUMBER, Events.GuestMessage.NUMBER, Events.GuestPack.NUMBER, Events.GuestSettings.NUMBER, Events.CookieAnswer.NUMBER, Events.HostReport.NUMBER);

    /** Only for servers that tick each region on a thread of its own, or what no server fires any more. */
    private static final Set<String> ELSEWHERE = Set.of("io.papermc.paper.threadedregions.RegionizedServerInitEvent",
            "org.bukkit.event.inventory.InventoryEvent", "org.bukkit.event.player.AsyncPlayerChatPreviewEvent",
            "org.bukkit.event.player.PlayerChatTabCompleteEvent");

    private static final Map<String, String> NEWER = Map.of(
            "BundleChoice", "io.papermc.paper.event.inventory.PlayerBundleItemSelectEvent");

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

    /** Only the blocks of a real pack have the states that these events show. */
    private static boolean lacksForms(EventSamples.Kind kind) {
        return !Check.hasPack() && (kind.name().startsWith("Lectern") || STATELY.contains(kind.number()));
    }

    /** The first versions do not have the event of the API for these. */
    private static boolean isTooNew(EventSamples.Kind kind) {
        String event = NEWER.get(kind.name());
        return event != null && !HostContext.current().synthesizer().exists(event);
    }

    /** Every event of the schema becomes one of the API, whose methods all answer. */
    public static void everyEventArrives() throws IOException {
        core.sendEverything(true);
        Set<String> failed = new TreeSet<>();
        for (EventSamples.Kind kind : new EventSamples(LiveChecks.schema, core).kinds()) {
            if (kind.number() == Events.ChunkGenerate.NUMBER) { // needs a world with a generator, see TerrainChecks
                continue;
            }
            if (kind.number() == Events.DataRenewed.NUMBER) { // needs a real bundle, see dataIsRenewed
                continue;
            }
            if (kind.number() == Events.PlayerOpenSign.NUMBER || kind.number() == Events.LootRefill.NUMBER || kind.number() == Events.BlockLock.NUMBER // need the block entities of a real pack
                    || lacksForms(kind) || isTooNew(kind)) {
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

    private static void renew(Map<String, String> files) {
        core.fire(Events.DataRenewed.NUMBER, out -> {
            out.bytes(PackWriter.datapack(files));
            out.bool(false);
        });
    }

    public static void dataIsRenewed() {
        needsPack();
        NamespacedKey gem = new NamespacedKey("a", "gem");
        NamespacedKey own = new NamespacedKey("rules", "renewed");
        Bukkit.addRecipe(new StonecuttingRecipe(own, new ItemStack(Material.STICK), Material.DIRT));
        Bukkit.removeRecipe(NamespacedKey.minecraft("furnace"));
        List<String> heard = new ArrayList<>();
        ServerResourcesReloadedEvent.getHandlerList(); // which makes the list
        listening(event -> heard.add(event.getEventName()), () -> renew(Map.of(
                "data/a/tags/block/soft.json", "{\"replace\":true,\"values\":[\"minecraft:dirt\"]}",
                "data/a/recipe/gem.json", "{\"type\":\"minecraft:crafting_shapeless\",\"ingredients\":[\"minecraft:dirt\"],\"result\":{\"id\":\"minecraft:diamond\"}}",
                "data/a/recipe/odd.json", "{\"type\":\"minecraft:crafting_shaped\"}")));
        same(true, heard.contains("ServerResourcesReloadedEvent"));
        same(Set.of(Material.DIRT), Bukkit.getTag("blocks", new NamespacedKey("a", "soft"), Material.class).getValues());
        same(Material.DIAMOND, Bukkit.getRecipe(gem).getResult().getType());
        same(null, Bukkit.getRecipe(new NamespacedKey("a", "odd")));
        same(Material.STICK, Bukkit.getRecipe(own).getResult().getType());
        same(null, Bukkit.getRecipe(NamespacedKey.minecraft("furnace")));
        renew(Map.of());
        same(null, Bukkit.getRecipe(gem));
        same(null, Bukkit.getTag("blocks", new NamespacedKey("a", "soft"), Material.class));
        Bukkit.removeRecipe(own);
        Bukkit.resetRecipes();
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

    /** Somebody may leave between typing a line and the moment in which plugins would hear of it. */
    public static void linesOfThoseWhoHaveLeftAreForgotten() {
        int gone = 99_999;
        List<String> heard = new ArrayList<>();
        MemoryCore.Answer[] chat = new MemoryCore.Answer[1];
        core.sendEverything(true);
        Consumer<Event> hear = event -> {
            if (!(event instanceof ServerTickStartEvent)) { // ticks go on
                heard.add(event.getEventName());
            }
        };
        listening(hear, () -> {
            try {
                chat[0] = core.chat(gone, "bye");
                elsewhere(() -> core.fire(Events.AsyncTabComplete.NUMBER, out -> {
                    out.i32(gone);
                    out.str("/hel");
                    out.bool(false);
                    out.list(List.<String>of(), Out::str);
                }));
            } catch (InterruptedException e) {
                throw new IllegalStateException(e);
            }
        });
        core.sendEverything(false);
        holds(chat[0] != null && chat[0].cancelled(), "a line without a speaker is said");
        same(List.of(), heard);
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
            if (!kind.cancellable() || kind.number() == Events.PlayerOpenSign.NUMBER || lacksForms(kind)) {
                continue;
            }
            List<MemoryCore.Answer> answers = new ArrayList<>();
            boolean opens = kind.number() == Events.InventoryOpen.NUMBER;
            listening(event -> {
                if (event instanceof Cancellable cancellable && (opens || !(event instanceof InventoryOpenEvent))) { // which other samples need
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

    /** The list has every event of the API that no class of the host makes, and those that the core never sends. */
    public static void eventsThatNeverComeAreKnown() throws IOException, ReflectiveOperationException {
        Set<String> made = new HashSet<>(Set.of(ServiceRegisterEvent.class.getName(), ServiceUnregisterEvent.class.getName()));
        for (Path file : classFiles(EventBridge.class)) {
            for (MethodModel method : ClassFile.of().parse(Files.readAllBytes(file)).methods()) {
                boolean constants = method.methodName().equalsString("<clinit>"); // where constructors are looked up
                method.code().ifPresent(code -> code.forEach(element -> {
                    if (element instanceof NewObjectInstruction creation) {
                        made.add(creation.className().asInternalName().replace('/', '.'));
                    } else if (constants && element instanceof ConstantInstruction constant
                            && constant.constantValue() instanceof ClassDesc type && type.isClassOrInterface()) {
                        made.add(type.packageName() + '.' + type.displayName());
                    }
                }));
            }
        }
        made.removeAll(fromCore());
        List<Class<?>> events = eventsOfTheApi();
        Set<String> wrong = new TreeSet<>();
        for (Class<?> event : events) {
            boolean heard = ELSEWHERE.contains(event.getName());
            for (Class<?> other : events) { // listeners hear of all events in the same list that are of their type
                heard |= made.contains(other.getName()) && event.isAssignableFrom(other) && list(event) == list(other);
            }
            if (heard == Silence.events().contains(event.getName())) {
                wrong.add(event.getName());
            }
        }
        same(Set.of(), wrong);
    }

    /** The class that has the handler list of an event. */
    private static Class<?> list(Class<?> event) {
        for (Class<?> type = event; type != null; type = type.getSuperclass()) {
            try {
                return type.getDeclaredMethod("getHandlerList").getDeclaringClass();
            } catch (NoSuchMethodException e) {
                continue;
            }
        }
        return event;
    }

    private static Set<String> fromCore() throws IOException {
        try (BufferedReader lines = new BufferedReader(new InputStreamReader(
                Silence.class.getResourceAsStream("/gopher/plugin/silent-events.txt"), StandardCharsets.UTF_8))) {
            return lines.lines().filter(line -> line.contains(" ")).map(line -> line.split(" ")[0]).collect(Collectors.toSet());
        }
    }

    private static List<Path> classFiles(Class<?> neighbour) throws IOException {
        Path root;
        try {
            root = Path.of(neighbour.getProtectionDomain().getCodeSource().getLocation().toURI());
        } catch (URISyntaxException e) {
            throw new IOException(e);
        }
        try (Stream<Path> files = Files.walk(root)) {
            return files.filter(file -> file.toString().endsWith(".class")).toList();
        }
    }

    private static List<Class<?>> eventsOfTheApi() throws IOException, ReflectiveOperationException {
        List<Class<?>> names = new ArrayList<>();
        try (JarFile jar = new JarFile(Path.of(Event.class.getProtectionDomain().getCodeSource().getLocation().toURI()).toFile())) {
            for (JarEntry entry : (Iterable<JarEntry>) jar.stream()::iterator) {
                String name = entry.getName();
                if (!name.endsWith(".class") || !name.contains("/event/") && !name.contains("threadedregions/")) {
                    continue;
                }
                Class<?> type = Class.forName(name.substring(0, name.length() - ".class".length()).replace('/', '.'),
                        false, Event.class.getClassLoader());
                if (Event.class.isAssignableFrom(type) && !Modifier.isAbstract(type.getModifiers())) {
                    names.add(type);
                }
            }
        } catch (URISyntaxException e) {
            throw new IOException(e);
        }
        return names;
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

    public static void ticksBeginAndEnd() {
        List<String> heard = new ArrayList<>();
        long[] left = new long[1];
        Consumer<Event> hear = event -> {
            if (event instanceof ServerTickStartEvent start) {
                heard.add("start " + (start.getTickNumber() - Bukkit.getCurrentTick()));
            } else if (event instanceof ServerTickEndEvent end) {
                heard.add("end " + end.getTickNumber() + ' ' + end.getTickDuration());
                left[0] = end.getTimeRemaining();
            }
        };
        listening(hear, () -> {
            ticks(1);
            holds(core.wants(Events.TickEnd.NUMBER), "asked for");
            core.fire(Events.TickEnd.NUMBER, out -> {
                out.i64(7);
                out.i64(12_500_000);
                out.i64(-3);
            });
        });
        same(List.of("start 0", "end 7 12.5"), heard);
        holds(left[0] <= -3 && left[0] > -60_000_000_000L, "time runs on during the event: " + left[0]);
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
