package gopher.live.core;

import gopher.boot.HostContext;
import gopher.gen.AttrMod;
import gopher.gen.AttrState;
import gopher.gen.BlockSet;
import gopher.gen.Border;
import gopher.gen.Box;
import gopher.gen.CoreCommand;
import gopher.gen.Crafted;
import gopher.gen.EntityInfo;
import gopher.gen.Err;
import gopher.gen.Event;
import gopher.gen.Events;
import gopher.gen.Flag;
import gopher.gen.Hit;
import gopher.gen.In;
import gopher.gen.InvInfo;
import gopher.gen.Item;
import gopher.gen.Link;
import gopher.gen.ListEntry;
import gopher.gen.Loc;
import gopher.gen.NewWorld;
import gopher.gen.Num;
import gopher.gen.OpException;
import gopher.gen.Out;
import gopher.gen.PlayerInfo;
import gopher.gen.Port;
import gopher.gen.Pos;
import gopher.gen.Profile;
import gopher.gen.Usage;
import gopher.gen.Vec;
import gopher.gen.ViewInfo;
import gopher.gen.Why;
import gopher.gen.WorldInfo;
import gopher.link.LiveObjects;
import gopher.link.Region;
import gopher.link.TestRegion;
import gopher.live.world.state.BlockStates;
import gopher.value.Check;
import gopher.value.Values;
import gopher.value.block.BlockForms;
import gopher.value.data.Forms;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import gopher.value.nbt.Snbt;
import gopher.value.profile.Profiles;
import gopher.value.text.Texts;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.time.Duration;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Queue;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.concurrent.locks.ReentrantLock;
import java.util.function.Consumer;
import java.util.function.LongPredicate;
import java.util.function.Predicate;
import java.util.logging.Logger;
import java.util.stream.IntStream;
import java.util.stream.LongStream;
import net.kyori.adventure.text.Component;
import org.bukkit.Material;
import org.bukkit.block.TileState;
import org.bukkit.block.data.type.Chest;
import org.bukkit.event.inventory.InventoryType;

/**
 * A core in the memory of this process, for tests. It keeps what it is told and answers with that. Its ops run on the
 * thread of the caller, one at a time.
 */
public final class MemoryCore implements Link {
    private static final Duration PATIENCE = Duration.ofMillis(50);
    private static final Logger CHAT = Logger.getLogger("chat");
    /** A rule that the API knows and no world has. */
    public static final String EXPERIMENT = "minecraft:max_minecart_speed";
    /** What the rest of the server takes. */
    public static final Usage ELSEWHERE = new Usage(3_600_000_000_000L, 5L << 30, 7L << 30);
    /** The section whose counter also changes when its chunk comes or goes. */
    private static final int PRESENCE = 15;
    private static final int NONE = -1;
    private static final int CONSOLE = -2;
    private static final int OWN_VIEW = 0;
    private static final int DEEPEST = 256;
    private static final int SET_PROFILE = 450;
    private static final int CRAFT = 784;
    private static final int RULE_DEFAULT = 901;
    private static final int WORDS = 910;
    private static final String FORCED = "forced:";
    private static final int SERVER_LINKS = 813;
    private static final int HIT = 836;

    /** What everybody whose client is still being configured says about it. */
    public final Map<String, Object> guests = new ConcurrentHashMap<>();
    /** The names of worlds whose spawn has been chosen before they come. */
    public final Set<String> begun = new HashSet<>();
    /** The names of worlds whose land the game makes. */
    public final Set<String> natural = new HashSet<>();

    /** What came back from the handlers of an event. */
    public record Answer(int mask, In changed) {
        static final Answer UNHEARD = new Answer(0, null);

        public boolean cancelled() {
            return mask < 0;
        }

        public boolean has(int field) {
            return (mask & 1 << field) != 0;
        }
    }

    private final Region region;
    private final java.util.concurrent.atomic.AtomicInteger askedForChunks = new java.util.concurrent.atomic.AtomicInteger();
    /** Grows with everything that may have changed something. */
    private volatile long moment = 1;
    private final Thread serverThread = Thread.currentThread();
    /** Held while an op runs, but not while handlers do: they may wait for other threads that use the core. */
    private final ReentrantLock lock = new ReentrantLock();
    private final Map<Integer, CoreWorld> worlds = new LinkedHashMap<>();
    private final Map<Integer, CoreEntity> entities = new LinkedHashMap<>();
    private final Map<Integer, CoreInventory> inventories = new LinkedHashMap<>();
    private record BlockInventory(Pos at, boolean paired) {}

    private final Map<Integer, Map<BlockInventory, Integer>> blockInventories = new LinkedHashMap<>();
    private final Map<UUID, Compound> offline = new LinkedHashMap<>();
    private final Map<UUID, String> names = new LinkedHashMap<>();
    private final Map<String, Compound> recipes = new LinkedHashMap<>();
    private Crafted crafted;
    private final Map<String, List<ListEntry>> lists = new LinkedHashMap<>();
    private final Map<String, Object> settings = new LinkedHashMap<>();
    private final Queue<Runnable> later = new ConcurrentLinkedQueue<>();
    private final Map<Integer, Integer> uses = new LinkedHashMap<>();
    private final Map<String, Integer> statistics = new LinkedHashMap<>();
    private final CoreBoards boards = new CoreBoards();
    private final CoreExtras extras = new CoreExtras(this);
    private final CoreFeats feats = new CoreFeats(this);
    private final List<String> sent = new ArrayList<>();
    private LiveObjects live;
    private int lastEntity = 100;
    private int lastInventory;
    private int lastView;
    private int lastWorld = NONE;
    private int depth;
    private List<Integer> journal = List.of();
    private boolean everything;
    private Runnable beforeArrival = () -> { };
    private Runnable meanwhile = () -> { };
    private Runnable amid = () -> { };
    /** Ops that this core does not carry out. */
    private final Set<Integer> refused = new HashSet<>();

    public MemoryCore(Region region) {
        this.region = region;
        settings.putAll(Map.of("onlineMode", (byte) 0, "maxPlayers", 20, "port", 25565, "viewDistance", 10,
                "simulationDistance", 10, "motd", "A Minecraft Server", "ip", "", "level", "world", "gameMode", 0,
                "tickTimes", new long[] {5_000_000, 7_000_000}));
        settings.putAll(Map.of("spawnProtection", 16, "respawnWorld", 0, "ticking", (byte) 0));
        settings.putAll(Map.of("idleTimeout", 0, "pauseWhenEmpty", 0));
        for (String off : List.of("paused", "proxyOnlineMode", "velocity", "bungee", "hardcore", "whitelist", "enforceWhitelist",
                "allowFlight", "allowNether", "allowEnd", "secureChat")) {
            settings.put(off, (byte) 0);
        }
    }

    public void attach(LiveObjects live) {
        this.live = live;
    }

    /** Whether events are sent also when nobody has asked for them. */
    public void sendEverything(boolean all) {
        everything = all;
    }

    /** Runs once, when the next block has changed and the plugin does not know yet. */
    public void amidTheNextChange(Runnable action) {
        amid = action;
    }

    /** Runs again and again while another thread takes its time, and should let ticks go by. */
    public void meanwhile(Runnable action) {
        meanwhile = action;
    }

    /** Data of plugins from an earlier visit. */
    public void keep(int id, String key, Object value) {
        entity(id).data = entity(id).data.with(key, value);
    }

    public Compound kept(int id) {
        return entity(id).data;
    }

    /** Runs whenever somebody is in the world already, but the plugins have not been told yet. */
    public void beforeArrivals(Runnable action) {
        beforeArrival = action;
    }

    public void refuse(int op, boolean on) {
        if (on) {
            refused.add(op);
        } else {
            refused.remove(op);
        }
    }

    /** The next window gets this number plus one. */
    public void numberWindowsFrom(int number) {
        lastView = number;
    }

    /** How often each op was called. */
    public Map<Integer, Integer> uses() {
        return uses;
    }

    public int boardCount() {
        return boards.count();
    }

    public int boardOf(int player) {
        return boards.seen.getOrDefault(player, 0);
    }

    /** Trades, loot, plants and what only clients see. */
    public CoreExtras extras() {
        return extras;
    }

    /** What every grid makes from now on, or null for nothing. */
    public void crafts(Crafted made) {
        crafted = made;
    }

    /** What plugins have added. */
    public Map<String, Compound> recipes() {
        return recipes;
    }

    /** What players were sent so far, one line per message. */
    public List<String> sent() {
        synchronized (sent) {
            return List.copyOf(sent);
        }
    }

    void tell(String line) {
        synchronized (sent) {
            sent.add(line);
        }
        CHAT.info(line);
    }

    // ---- the transport ----

    @Override
    public Port port(int thread) {
        if (thread == Link.MAIN && Thread.currentThread() != serverThread) {
            throw new IllegalStateException("This may only be done on the server thread, not on "
                    + Thread.currentThread().getName());
        }
        if (Thread.currentThread() == serverThread && live != null) {
            live.settle();
        }
        return new Port() {
            @Override
            public In call(int op) {
                moment++;
                return ask(op);
            }

            @Override
            public In ask(int op) {
                Out result = new Out();
                lock.lock();
                try {
                    uses.merge(op, 1, Integer::sum);
                    if (journal instanceof ArrayList<Integer> open) {
                        open.add(op);
                    }
                    if (refused.contains(op)) {
                        throw error(Err.UNSUPPORTED, "not in this core");
                    }
                    In in = TestRegion.carry(out);
                    run(op, in, result);
                    in.end();
                } finally {
                    lock.unlock();
                }
                return TestRegion.carry(result);
            }

            @Override
            public void send(int op) {
                try {
                    call(op);
                } catch (OpException failed) {
                    CHAT.warning("op " + op + " failed: " + failed.getMessage());
                }
            }
        };
    }

    @Override
    public long moment() {
        if (live != null) {
            live.settle();
        }
        return moment;
    }

    @Override
    public long lastMoment() {
        return moment;
    }

    /** Whether the host has asked for an event. */
    public boolean wants(int number) {
        return TestRegion.wanted(region).get(number);
    }

    /** Fires an event when somebody listens. The fields are written in the order of the schema. */
    public Answer fire(int number, Consumer<Out> fields) {
        if (!everything && !wants(number)) {
            return Answer.UNHEARD;
        }
        Out out = new Out();
        fields.accept(out);
        return fire(number, out);
    }

    public Answer fire(int number, Out out) {
        Event event = Events.read(number, TestRegion.carry(out));
        if (Thread.currentThread() != serverThread) {
            live.event(event);
        } else {
            nested(() -> live.event(event));
        }
        Out answer = new Out();
        event.answer(answer);
        In in = TestRegion.carry(answer);
        return new Answer(in.i32(), in);
    }

    private void nested(Runnable handlers) {
        if (depth == DEEPEST) {
            throw error(Err.DEPTH, "events are nested too deeply");
        }
        int held = lock.getHoldCount();
        for (int i = 0; i < held; i++) {
            lock.unlock();
        }
        depth++;
        moment++;
        try {
            handlers.run();
        } finally {
            moment++;
            depth--;
            for (int i = 0; i < held; i++) {
                lock.lock();
            }
        }
    }

    /** The numbers of all ops from now on, in the order in which they arrive. */
    public List<Integer> record() {
        journal = new ArrayList<>();
        return journal;
    }

    public void tick() {
        moment++;
        for (int left = later.size(); left > 0; left--) {
            later.remove().run();
        }
        for (CoreWorld world : worlds.values()) {
            world.time++;
        }
        for (CoreEntity entity : entities.values()) {
            entity.fields.replaceAll((name, value) -> name.startsWith("cooldown:") ? Math.max(0, (Integer) value - 1) : value);
        }
    }

    // ---- what tests do ----

    /** Somebody who has been here before the server started. */
    public void wasHere(UUID id, String name) {
        names.put(id, name);
        offline.put(id, Compound.of("Health", 20F));
    }

    /** What is saved of somebody who is away. */
    public void file(UUID id, Compound saved) {
        offline.put(id, saved);
    }

    /** The files of those who are away. */
    Map<UUID, Compound> files() {
        return offline;
    }

    static OpException error(Err code, String text) {
        return new OpException(code, text);
    }

    static int item(Material material) {
        return Values.current().items().of(material).id();
    }

    public static int state(Material material) {
        return Values.current().blocks().of(material).defaultState();
    }

    public static int entityType(String name) {
        return HostContext.current().pack().keys("entity_type").indexOf("minecraft:" + name);
    }

    public WorldInfo addWorld(String key, String name, int env) {
        CoreWorld world = new CoreWorld(++lastWorld, key, name, env, new CoreWorld.States(state(Material.AIR),
                state(Material.BEDROCK), state(Material.DIRT), state(Material.GRASS_BLOCK)));
        world.fields.put("begun", (byte) (begun.contains(name) ? 1 : 0));
        world.fields.put("natural", (byte) (natural.contains(name) ? 1 : 0));
        worlds.put(world.info.w(), world);
        live.worldAdded(world.info);
        fire(Events.WorldLoad.NUMBER, out -> out.i32(world.info.w()));
        return world.info;
    }

    private boolean admit(PlayerInfo guest) {
        return !fire(Events.PlayerLogin.NUMBER, out -> {
            writePlayer(out, guest);
            out.str("localhost");
            out.u8(0);
            out.bytes(Texts.toBytes(Component.empty()));
        }).has(0);
    }

    private static PlayerInfo guest(String name) {
        UUID uuid = Profiles.offlineId(name);
        return new PlayerInfo(new EntityInfo(NONE, uuid, entityType("player"), new Loc(NONE, 0, 0, 0, 0, 0),
                new Vec(0, 0, 0), 0, null), name, new Profile(uuid, name, List.of()), "", 0, "127.0.0.1:50000", 0, 0);
    }

    /** Somebody is let in, but hangs up before he is in the world. */
    public void visit(String name) {
        admit(guest(name));
    }

    /** Some events of other threads are waited for on the server thread. */
    private void await(Thread other) throws InterruptedException {
        other.start();
        while (!other.join(PATIENCE)) {
            meanwhile.run();
        }
    }

    /** Lets a player in the way the core does. Answers the entity id, or -1 when a plugin refused. */
    public int join(String name) throws InterruptedException {
        UUID uuid = Profiles.offlineId(name);
        Answer[] early = {Answer.UNHEARD};
        Thread authenticator = new Thread(() -> early[0] = fire(Events.AsyncPlayerPreLogin.NUMBER, out -> {
            out.uuid(uuid);
            out.str(name);
            out.i32(0);
            out.str("127.0.0.1:50000");
            out.str("localhost");
            out.bool(false);
            out.u8(0);
            out.bytes(Texts.toBytes(Component.empty()));
            out.i32(-2);
        }), "Authenticator");
        await(authenticator);
        if (early[0].has(1)) {
            return NONE;
        }
        PlayerInfo guest = guest(name);
        if (!admit(guest)) {
            return NONE;
        }
        CoreEntity player = new CoreEntity(++lastEntity, uuid, entityType("player"), worlds.get(0).spawn);
        player.login = name;
        player.carried = CoreEntity.empty(CoreEntity.CARRIED);
        player.inventoryWrites = new int[CoreEntity.CARRIED];
        player.title = Texts.toBytes(Component.empty());
        player.top = add("CRAFTING", 5, NONE, null, null, player.id).id;
        entities.put(player.id, player);
        names.put(uuid, name);
        beforeArrival.run();
        live.playerAdded(player.player());
        fire(Events.PlayerJoin.NUMBER, out -> {
            out.i32(player.id);
            out.opt(Texts.toBytes(Component.text(name + " joined the game")), Out::bytes);
        });
        return player.id;
    }

    public void quit(int id) {
        CoreEntity player = entity(id);
        fire(Events.PlayerQuit.NUMBER, out -> {
            out.i32(id);
            out.bool(false);
            out.u8(0);
        });
        fire(Events.InventoryClose.NUMBER, out -> {
            out.i32(id);
            out.i32(OWN_VIEW);
            out.str("UNLOADED");
        });
        offline.put(player.uuid, Compound.builder().put("Pos", List.of(player.at.x(), player.at.y(), player.at.z()))
                .put("Dimension", worlds.get(player.at.w()).info.key())
                .put("bukkit", Compound.builder().put("lastKnownName", player.login).put("firstPlayed", 1L)
                        .put("lastPlayed", 2L).build()).build());
        remove(id, Why.QUIT);
        inventories.values().removeIf(inventory -> inventory.info.holder() == id);
    }

    /** It goes into land that is just being made. */
    void forget(int id) {
        if (entities.remove(id) == null) {
            throw error(Err.GONE, "entity " + id);
        }
    }

    private void remove(int id, Why why) {
        moment++;
        CoreEntity gone = entities.remove(id);
        if (gone != null) {
            goodbye(id, why, gone);
        }
    }

    private void goodbye(int id, Why why, CoreEntity gone) {
        double health = why == Why.KILLED ? 0 : gone.numbers[Num.HEALTH.ordinal()];
        live.entityGone(id, why, gone.info(), health, gone.numbers[Num.MAXHEALTH.ordinal()]);
    }

    public void kill(int id) {
        remove(id, Why.KILLED);
    }

    /** It leaves with its chunk. */
    public void unload(int id) {
        remove(id, Why.UNLOADED);
    }

    /** An entity dies, which the plugins hear only when the returned action runs. */
    public Runnable killSilently(int id) {
        moment++;
        CoreEntity gone = entities.remove(id);
        return () -> goodbye(id, Why.KILLED, gone);
    }

    /** Everything but a player gets another number in another world. The plugins hear of it when the returned action runs. */
    public Runnable renumberSilently(int id) {
        moment++;
        CoreEntity entity = entity(id);
        int old = entity.id;
        entities.remove(old);
        entity.id = ++lastEntity;
        entities.put(entity.id, entity);
        return () -> goodbye(old, Why.WORLD, entity);
    }

    /** Every entity of this type leaves with its chunk and comes back as another one with the same UUID. */
    public void reload(String type) {
        int number = entityType(type);
        for (CoreEntity old : List.copyOf(entities.values())) {
            if (old.type == number) {
                remove(old.id, Why.UNLOADED);
                CoreEntity fresh = new CoreEntity(++lastEntity, old.uuid, old.type, old.at);
                entities.put(fresh.id, fresh);
            }
        }
    }

    private void load(CoreWorld world, int x, int z) {
        if (Thread.currentThread() == serverThread && world.loaded.add(CoreWorld.pack(x, z))) {
            TestRegion.touch(region, world.info.w(), x, PRESENCE, z);
            fire(Events.ChunkLoad.NUMBER, out -> {
                out.i32(world.info.w());
                out.i32(x);
                out.i32(z);
                out.bool(false);
            });
        }
    }

    /** Asks the plugin of a world for a chunk, on a thread that is not the one of the server. */
    public Events.ChunkGenerate generate(int world, int x, int z, List<byte[]> sections) {
        return generate(world, x, z, sections, List.of());
    }

    public Events.ChunkGenerate generate(int world, int x, int z, List<byte[]> sections, List<byte[]> mobs) {
        return generate(world, x, z, sections, mobs, List.of());
    }

    public Events.ChunkGenerate generate(int world, int x, int z, List<byte[]> sections, List<byte[]> mobs, List<byte[]> biomes) {
        Out out = new Out();
        out.i32(world);
        out.i32(x);
        out.i32(z);
        out.list(sections, Out::bytes);
        out.list(biomes, Out::bytes);
        out.list(List.<byte[]>of(), Out::bytes);
        out.list(mobs, Out::bytes);
        out.list(List.<Pos>of(), Out::pos);
        out.list(List.<Pos>of(), Out::pos);
        Events.ChunkGenerate event = (Events.ChunkGenerate) Events.read(Events.ChunkGenerate.NUMBER, TestRegion.carry(out));
        live.event(event);
        return event;
    }

    /** A chunk that nobody has seen before comes into the world. */
    public void begin(int world, int x, int z) {
        fire(Events.ChunkLoad.NUMBER, out -> {
            out.i32(world);
            out.i32(x);
            out.i32(z);
            out.bool(true);
        });
    }

    private void unload(CoreWorld world, int x, int z) {
        fire(Events.ChunkUnload.NUMBER, out -> {
            out.i32(world.info.w());
            out.i32(x);
            out.i32(z);
            out.bool(true);
        });
        world.loaded.remove(CoreWorld.pack(x, z));
        TestRegion.touch(region, world.info.w(), x, PRESENCE, z);
    }

    /** How often the host has asked whether a chunk is loaded. */
    public int askedForChunks() {
        return askedForChunks.get();
    }

    public int spawn(String type, Loc at) {
        CoreEntity entity = new CoreEntity(++lastEntity, UUID.randomUUID(), entityType(type), at);
        entities.put(entity.id, entity);
        return entity.id;
    }

    /** A player digs up a block. Answers whether the plugins let him. */
    public boolean dig(int player, int x, int y, int z) {
        CoreEntity digger = entity(player);
        CoreWorld world = worlds.get(digger.at.w());
        int state = world.get(x, y, z);
        Answer answer = fire(Events.BlockBreak.NUMBER, out -> {
            out.i32(player);
            out.i32(world.info.w());
            out.pos(new Pos(x, y, z));
            out.i32(state);
            out.i32(0);
            out.bool(true);
        });
        boolean goesOn = !answer.cancelled() && world.get(x, y, z) == state;
        if (goesOn) {
            set(world, x, y, z, world.air());
        }
        return goesOn;
    }

    public boolean place(int player, int x, int y, int z, Material material) {
        CoreEntity builder = entity(player);
        CoreWorld world = worlds.get(builder.at.w());
        int old = world.get(x, y, z);
        set(world, x, y, z, state(material));
        Answer answer = fire(Events.BlockPlace.NUMBER, out -> {
            out.i32(player);
            out.i32(world.info.w());
            out.pos(new Pos(x, y, z));
            out.i32(old);
            out.i32(state(material));
            out.list(List.<BlockSet>of(), (o, none) -> { });
            out.pos(new Pos(x, y - 1, z));
            out.item(new Item(item(material), 1, new byte[0]));
            out.u8(0);
            out.bool(true);
        });
        boolean allowed = !answer.cancelled() && !(answer.has(0) && !answer.changed().bool());
        boolean stays = world.get(x, y, z) == state(material);
        if (stays && !allowed) {
            set(world, x, y, z, old);
        }
        return allowed && stays;
    }

    /** A player clicks a slot of the open window with the left button. */
    public boolean click(int player, int raw) {
        CoreEntity clicker = entity(player);
        CoreInventory top = inventories.get(clicker.top);
        Item current = raw < top.items.length ? top.items[raw] : Item.EMPTY;
        return !fire(Events.InventoryClick.NUMBER, out -> {
            out.i32(player);
            out.i32(clicker.view);
            out.i16((short) raw);
            out.u8(0);
            out.u8(1);
            out.i8((byte) -1);
            out.item(current);
            out.item(clicker.cursor);
            out.u8(1);
        }).cancelled();
    }

    public void closeWindow(int player, String reason) {
        CoreEntity viewer = entity(player);
        if (viewer.view == OWN_VIEW) {
            return;
        }
        fire(Events.InventoryClose.NUMBER, out -> {
            out.i32(player);
            out.i32(viewer.view);
            out.str(reason);
        });
        inventories.get(viewer.top).viewers.remove(player);
        viewer.view = OWN_VIEW;
        viewer.top = own(player);
        viewer.title = Texts.toBytes(Component.empty());
    }

    private int own(int player) {
        for (CoreInventory inventory : inventories.values()) {
            if (inventory.info.kind().equals("CRAFTING") && inventory.info.holder() == player) {
                return inventory.id;
            }
        }
        throw new IllegalStateException("player " + player + " has no grid");
    }

    public Answer chat(int player, String message) throws InterruptedException {
        Answer[] answer = new Answer[1];
        Thread writer = new Thread(() -> answer[0] = fire(Events.AsyncChat.NUMBER, out -> {
            out.i32(player);
            out.bool(false);
            out.bytes(Texts.toBytes(Component.text(message)));
            out.ints(players());
            out.ints(new int[0]);
            out.bool(false);
            out.bytes(new byte[0]);
            out.i64(System.currentTimeMillis());
            out.i64(0);
        }), "Async chat");
        await(writer);
        return answer[0];
    }

    /** Whether the player may go there. */
    public boolean move(int player, double x, double y, double z) {
        CoreEntity mover = entity(player);
        Loc to = new Loc(mover.at.w(), x, y, z, mover.at.yaw(), mover.at.pitch());
        Answer answer = fire(Events.PlayerMove.NUMBER, out -> {
            out.i32(player);
            writeLoc(out, mover.at);
            writeLoc(out, to);
            out.bool(true);
        });
        if (!answer.cancelled()) {
            mover.at = answer.has(0) ? readLoc(answer.changed()) : to;
        }
        return !answer.cancelled();
    }

    /** The line that a player has entered, without its slash, after plugins have seen it, or null when they do not let it pass. */
    public String command(int player, String line) {
        Answer answer = fire(Events.PlayerCommandPreprocess.NUMBER, out -> {
            out.i32(player);
            out.str(line);
        });
        return answer.cancelled() ? null : answer.has(0) ? answer.changed().str() : line;
    }

    public int players(String name) {
        for (CoreEntity entity : entities.values()) {
            if (name.equals(entity.login)) {
                return entity.id;
            }
        }
        return NONE;
    }

    int[] players() {
        return entities.values().stream().filter(entity -> entity.login != null).mapToInt(entity -> entity.id).toArray();
    }

    public Loc place(int entity) {
        return entity(entity).at;
    }

    public int inventoryRevision(int player) {
        return entity(player).inventoryRevision;
    }

    public Item carried(int player, int slot) {
        return entity(player).carried[slot];
    }

    public int blockAt(int world, int x, int y, int z) {
        return worlds.get(world).get(x, y, z);
    }

    /** What the block entity there saves, or null. */
    public Compound tile(int world, int x, int y, int z) {
        return worlds.get(world).tiles.get(new Pos(x, y, z));
    }

    /** Puts a block there behind the back of the plugins. */
    public void setSilently(int world, int x, int y, int z, int state) {
        set(worlds.get(world), x, y, z, state);
    }

    public int entityCount() {
        return entities.size();
    }

    /** Every inventory of a block gets another number. */
    public void renumberInventories() {
        blockInventories.values().forEach(places -> places.replaceAll((at, number) -> {
            CoreInventory old = inventories.remove(number);
            CoreInventory fresh = add(old.info.kind(), old.items.length, old.info.menu(), null, old.info.at(), NONE);
            System.arraycopy(old.items, 0, fresh.items, 0, old.items.length);
            return fresh.id;
        }));
    }

    public int inventoryCount() {
        return inventories.size();
    }

    // ---- records that only the core writes ----

    public static void writeLoc(Out out, Loc at) {
        out.i32(at.w());
        out.f64(at.x());
        out.f64(at.y());
        out.f64(at.z());
        out.f32(at.yaw());
        out.f32(at.pitch());
    }

    static Loc readLoc(In in) {
        return new Loc(in.i32(), in.f64(), in.f64(), in.f64(), in.f32(), in.f32());
    }

    private static void writeAttribute(Out out, AttrState state) {
        out.f64(state.base());
        out.f64(state.value());
        out.list(state.mods(), (w, mod) -> {
            w.str(mod.key());
            w.f64(mod.amount());
            w.u8(mod.op());
            w.bool(mod.passing());
        });
    }

    public static void writeEntity(Out out, EntityInfo info) {
        out.i32(info.id());
        out.uuid(info.uuid());
        out.i32(info.type());
        writeLoc(out, info.at());
        out.vec(info.vel());
        out.i32(info.flags());
        out.opt(info.name(), Out::bytes);
    }

    private static void writeListed(Out out, ListEntry entry) {
        out.uuid(entry.id());
        out.str(entry.target());
        out.str(entry.why());
        out.i64(entry.since());
        out.i64(entry.until());
        out.str(entry.source());
    }

    private static void writeProfile(Out out, Profile profile) {
        out.uuid(profile.id());
        out.str(profile.name());
        out.i32(0);
    }

    private static void writePlayer(Out out, PlayerInfo info) {
        writeEntity(out, info.base());
        out.str(info.name());
        writeProfile(out, info.profile());
        out.str(info.locale());
        out.u8(info.mode());
        out.str(info.address());
        out.i64(info.first());
        out.i64(info.last());
    }

    private static void writeWorld(Out out, WorldInfo info) {
        out.i32(info.w());
        out.str(info.key());
        out.str(info.name());
        out.uuid(info.uuid());
        out.u8(info.env());
        out.i32(info.minY());
        out.i32(info.maxY());
        out.i64(info.seed());
        out.i32(info.sea());
    }

    private static void writeBorder(Out out, Border border) {
        out.f64(border.x());
        out.f64(border.z());
        out.f64(border.size());
        out.f64(border.target());
        out.i64(border.millis());
        out.f64(border.damage());
        out.f64(border.buffer());
        out.i32(border.warn());
        out.i32(border.warnTime());
    }

    private static Border readBorder(In in) {
        return new Border(in.f64(), in.f64(), in.f64(), in.f64(), in.i64(), in.f64(), in.f64(), in.i32(), in.i32());
    }

    private static Item[] readItems(In in) {
        return in.list(In::item).toArray(Item[]::new);
    }

    private static void writeItems(Out out, Item[] items) {
        out.list(Arrays.asList(items), Out::item);
    }

    // ---- ops ----

    CoreWorld world(int id) {
        CoreWorld world = worlds.get(id);
        if (world == null) {
            throw error(Err.GONE, "no world " + id);
        }
        return world;
    }

    public void keys(int id, int keys) {
        moment++;
        entity(id).set(Num.INPUTKEYS, keys);
    }

    CoreEntity entity(int id) {
        CoreEntity entity = entities.get(id);
        if (entity == null) {
            throw error(Err.GONE, "no entity " + id);
        }
        return entity;
    }

    CoreInventory inventory(int id) {
        CoreInventory inventory = inventories.get(id);
        if (inventory == null) {
            throw error(Err.GONE, "no inventory " + id);
        }
        return inventory;
    }

    CoreInventory add(String kind, int size, int menu, byte[] title, Loc at, int holder) {
        CoreInventory inventory = new CoreInventory(++lastInventory, kind, size, menu, title, at, holder);
        inventories.put(inventory.id, inventory);
        return inventory;
    }

    private int containerAt(CoreWorld world, Pos at, boolean whole) {
        int state = world.get(at.x(), at.y(), at.z());
        boolean isDouble = whole && Check.hasPack() && BlockForms.of(state) instanceof Chest chest && chest.getType() != Chest.Type.SINGLE;
        String name = Values.current().blocks().ofState(state).name();
        boolean container = List.of("chest", "barrel", "furnace", "hopper", "dispenser").stream().anyMatch(kind -> name.equals("minecraft:" + kind));
        return !container ? NONE : blockInventories.computeIfAbsent(world.info.w(), w -> new LinkedHashMap<>())
                .computeIfAbsent(new BlockInventory(at, isDouble), place -> containerFor(name, isDouble, world.info.w(), at));
    }

    private int set(CoreWorld world, int x, int y, int z, int state) {
        if (Values.current().blocks().ofState(state) != Values.current().blocks().ofState(world.get(x, y, z))) {
            var known = blockInventories.get(world.info.w());
            if (known != null) {
                Pos at = new Pos(x, y, z);
                known.remove(new BlockInventory(at, false));
                known.remove(new BlockInventory(at, true));
            }
        }
        world.set(x, y, z, state);
        return TestRegion.touch(region, world.info.w(), x >> 4, y >> 4, z >> 4);
    }

    static Object nbt(byte[] bytes) {
        return NbtReader.network(bytes);
    }

    static byte[] nbt(Object value) {
        return NbtWriter.network(value == null ? Compound.EMPTY : value);
    }

    private String senderName(int id) {
        if (id < CONSOLE) {
            return "guest " + id;
        }
        return id == CONSOLE ? "CONSOLE" : entity(id).login;
    }

    static String nameOf(byte[] text) {
        return text == null ? "" : Texts.toLegacy(Texts.fromBytes(text));
    }

    private void run(int op, In in, Out out) {
        switch (op / 100) {
            case 1 -> runCommon(op, in, out);
            case 2 -> {
                if (op < 230) {
                    runWorld(op, in, out);
                } else if (op < 250) {
                    runEntity(op, in, out);
                } else {
                    runPlayer(op, in, out);
                }
            }
            case 3 -> runRare(op, in, out);
            case 4 -> {
                if (op == SET_PROFILE) {
                    String login = entity(in.i32()).login;
                    in.uuid();
                    tell(login + " looks like " + in.str());
                    in.list(property -> property.str() + property.str() + property.opt(In::str));
                } else if (op < 490) {
                    boards.run(op, in, out);
                } else {
                    runEdits(op, in, out);
                }
            }
            case 5, 6 -> {
                if (op >= 660) {
                    feats.run(op, in, out);
                } else {
                    extras.run(op, in, out);
                }
            }
            case 7 -> {
                if (op == CRAFT) {
                    in.list(In::item);
                    out.str(crafted == null ? "" : crafted.recipe());
                    out.item(crafted == null ? Stacks.toWire(null) : crafted.result());
                } else {
                    extras.run(op, in, out);
                }
            }
            case 9 -> {
                if (op == RULE_DEFAULT) {
                    out.str(in.str().equals("minecraft:random_tick_speed") ? "3" : "true");
                    return;
                }
                if (op == WORDS) {
                    out.list(List.of("container.crafting", "Crafting"), Out::str);
                    return;
                }
                if (op > WORDS) {
                    extras.run(op, in, out);
                    return;
                }
                out.i64(ELSEWHERE.busy());
                out.i64(ELSEWHERE.memory());
                out.i64(ELSEWHERE.most());
            }
            case 8 -> {
                if (op == SERVER_LINKS) {
                    out.list(List.<String>of(), Out::str);
                } else if (op == HIT) {
                    tell(in.i32() + " hits " + in.i32());
                } else {
                    extras.run(op, in, out);
                }
            }
            default -> throw error(Err.UNSUPPORTED, "op " + op);
        }
    }

    private void runEdits(int op, In in, Out out) {
        CoreWorld world = world(in.i32());
        switch (op) {
            case 490 -> out.ints(in.list(MemoryCore::readCells).stream().mapToInt(cells -> {
                cells.each((x, y, z, state) -> world.set(x, y, z, state));
                return TestRegion.touch(region, world.info.w(), cells.x, cells.y, cells.z);
            }).toArray());
            case 491 -> {
                List<Edited> list = in.list(MemoryCore::readCells);
                boolean placed = in.bool();
                boolean neighbours = in.bool();
                list.forEach(cells -> cells.each((x, y, z, state) -> reactions.add(new Reaction(new Pos(x, y, z), state, placed, neighbours))));
            }
            default -> throw error(Err.UNSUPPORTED, "op " + op);
        }
    }

    /** Somebody asked for what a change without physics had left out. */
    public record Reaction(Pos at, int old, boolean placed, boolean neighbours) {}

    private final List<Reaction> reactions = new ArrayList<>();

    public List<Reaction> reactions() {
        return reactions;
    }

    private interface OneCell {
        void at(int x, int y, int z, int state);
    }

    private record Edited(int x, int y, int z, byte[] mask, byte[] states) {
        void each(OneCell action) {
            ByteBuffer all = ByteBuffer.wrap(states).order(ByteOrder.LITTLE_ENDIAN);
            for (int i = 0; i < 4096; i++) {
                if (mask.length == 0 || (mask[i >> 3] >> (i & 7) & 1) != 0) {
                    int state = states.length == 2 ? all.getChar(0) : all.getChar();
                    action.at((x << 4) + (i & 15), (y << 4) + (i >> 8), (z << 4) + (i >> 4 & 15), state);
                }
            }
            if (all.hasRemaining() && states.length != 2) {
                throw error(Err.ARGUMENT, "more states than blocks");
            }
        }
    }

    private static Edited readCells(In in) {
        return new Edited(in.i32(), in.i32(), in.i32(), in.bytes(), in.bytes());
    }

    private void runCommon(int op, In in, Out out) {
        switch (op) {
            case 100 -> out.list(Arrays.stream(players()).mapToObj(id -> entity(id).player()).toList(),
                    MemoryCore::writePlayer);
            case 101 -> out.opt(offline.get(in.uuid()), (o, file) -> o.bytes(nbt(file)));
            case 102 -> {
                String name = in.str();
                out.opt(names.entrySet().stream().filter(entry -> entry.getValue().equalsIgnoreCase(name)).findFirst()
                        .map(entry -> new Profile(entry.getKey(), entry.getValue(), List.of())).orElse(null),
                        MemoryCore::writeProfile);
            }
            case 103 -> {
                int sender = in.i32();
                tell("core command of " + senderName(sender) + ": " + in.str());
                out.bool(true);
            }
            case 104 -> out.list(worlds.values().stream().map(world -> world.info).toList(), MemoryCore::writeWorld);
            case 105 -> {
                String field = in.str();
                if (!settings.containsKey(field)) {
                    throw error(Err.UNSUPPORTED, "the server has no field " + field);
                }
                out.bytes(nbt(settings.get(field)));
            }
            case 106 -> out.list(List.of(new CoreCommand(
                    "gamemode", "Changes the mode of a player", "minecraft.command.gamemode")), (o, command) -> {
                        o.str(command.name());
                        o.str(command.about());
                        o.str(command.permission());
                    });
            case 107 -> settings.put(in.str(), nbt(in.bytes()));
            case 108 -> TestRegion.settings(out, settings);
            case 115 -> {
                CoreWorld world = world(in.i32());
                int x = in.i32(), z = in.i32();
                in.u8();
                load(world, x, z);
                int[] heights = new int[256];
                for (int i = 0; i < heights.length; i++) {
                    heights[i] = world.highest(x * 16 + i % 16, z * 16 + i / 16) + 1 - world.info.minY();
                }
                out.ints(heights);
            }
            case 110 -> {
                CoreWorld world = world(in.i32());
                Pos at = in.pos();
                load(world, at.x() >> 4, at.z() >> 4);
                out.i32(world.get(at.x(), at.y(), at.z()));
            }
            case 111 -> {
                CoreWorld world = world(in.i32());
                Pos at = in.pos();
                load(world, at.x() >> 4, at.z() >> 4);
                out.i32(world.get(at.x(), at.y(), at.z()));
                out.i32(world.biomes.getOrDefault(at, 0));
                out.u8(at.y() > CoreWorld.GROUND ? 15 << 4 : 0);
                out.opt(world.tiles.get(at), (o, tile) -> o.bytes(nbt(tile)));
                out.i32(Math.max(containerAt(world, at, false), 0));
            }
            case 112 -> {
                CoreWorld world = world(in.i32());
                Pos at = in.pos();
                load(world, at.x(), at.z());
                char[] section = world.section(at.x(), at.y(), at.z());
                ByteBuffer bytes = ByteBuffer.allocate(2 * section.length).order(ByteOrder.LITTLE_ENDIAN);
                bytes.asCharBuffer().put(section);
                out.bytes(bytes.array());
            }
            case 113, 114 -> {
                world(in.i32());
                in.pos();
                out.bytes(op == 113 ? new byte[] {(byte) 0xF0} : new byte[2]);
            }
            case 120 -> writeEntity(out, entity(in.i32()).info());
            case 121 -> writeLoc(out, entity(in.i32()).at);
            case 122 -> {
                String player = senderName(in.i32());
                String text = Texts.toLegacy(Texts.fromBytes(in.bytes()));
                tell(player + (in.bool() ? " <= " : " <- ") + text);
            }
            case 123 -> {
                CoreEntity player = entity(in.i32());
                short slot = in.i16();
                out.item(player.carried[slot == NONE ? (int) player.get(Num.HELDSLOT) : slot]);
            }
            case 124 -> writeItems(out, entity(in.i32()).carried);
            case 132 -> {
                CoreInventory inventory = inventory(in.i32());
                int slot = in.i32();
                out.i64(inventory.revisions[slot]);
                out.item(inventory.items[slot]);
            }
            case 133 -> {
                CoreInventory inventory = inventory(in.i32());
                out.list(IntStream.range(0, inventory.items.length).boxed().toList(), (o, slot) -> {
                    o.i64(inventory.revisions[slot]);
                    o.item(inventory.items[slot]);
                });
            }
            case 134 -> {
                CoreInventory inventory = inventory(in.i32());
                int slot = in.i32();
                long revision = in.i64();
                Item item = in.item();
                if (revision > 0 && revision == inventory.revisions[slot]) {
                    inventory.items[slot] = item;
                    out.i64(++inventory.revisions[slot]);
                } else {
                    out.i64(0);
                }
            }
            case 125 -> out.item(inventory(in.i32()).items[in.i32()]);
            case 126 -> writeItems(out, inventory(in.i32()).items);
            case 135 -> {
                int[] ids = in.ints();
                out.i32(ids.length);
                for (int id : ids) {
                    byte[] data = nbt(entity(id).data);
                    out.bytes(data.length <= 1024 ? data : new byte[0]);
                }
            }
            case 130 -> {
                int[] ids = in.ints();
                int attribute = in.i32();
                out.i32(ids.length);
                for (int id : ids) {
                    CoreEntity player = entity(id);
                    out.i32(id);
                    writeAttribute(out, player.attributes.computeIfAbsent(attribute, n -> new AttrState(1, 1, List.of())));
                }
            }
            case 129 -> {
                int[] ids = in.ints();
                out.i32(ids.length);
                for (int id : ids) {
                    writeLoc(out, entity(id).at);
                }
            }
            case 128 -> {
                int[] ids = in.ints();
                out.i32(ids.length);
                for (int id : ids) {
                    CoreEntity player = entity(id);
                    out.i32(id);
                    out.i32(player.flags());
                    out.f32((float) player.get(Num.HEALTH));
                    out.i32((int) player.get(Num.FOOD));
                    out.u8((int) player.get(Num.MODE));
                    out.u8((int) player.get(Num.HELDSLOT));
                    out.u8((int) player.get(Num.INPUTKEYS));
                    out.f32((float) player.get(Num.ATTACKCOOLDOWN));
                }
            }
            case 127 -> {
                InvInfo info = inventory(in.i32()).info;
                out.str(info.kind());
                out.i32(info.size());
                out.i32(info.menu());
                out.opt(info.title(), Out::bytes);
                out.opt(info.at(), MemoryCore::writeLoc);
                out.i32(info.holder());
            }
            default -> throw error(Err.UNSUPPORTED, "op " + op);
        }
    }

    private void runWorld(int op, In in, Out out) {
        switch (op) {
            case 200 -> {
                CoreWorld world = world(in.i32());
                Pos at = in.pos();
                int state = in.i32();
                in.bool();
                set(world, at.x(), at.y(), at.z(), state);
                Runnable asked = amid;
                amid = () -> { };
                nested(asked);
                out.i32(region.sectionRevision(world.info.w(), at.x() >> 4, at.y() >> 4, at.z() >> 4));
            }
            case 201 -> {
                CoreWorld world = world(in.i32());
                List<BlockSet> blocks = in.list(i -> new BlockSet(i.i32(), i.i32(), i.i32(), i.i32()));
                in.bool();
                blocks.forEach(block -> set(world, block.x(), block.y(), block.z(), block.s()));
                out.i32(blocks.size());
            }
            case 202 -> {
                CoreWorld world = world(in.i32());
                Pos at = in.pos();
                if (!(BlockStates.planned(null, BlockForms.of(world.get(at.x(), at.y(), at.z()))) instanceof TileState)) {
                    throw error(Err.STATE, "no block entity at " + at);
                }
                world.tiles.put(at, (Compound) nbt(in.bytes()));
            }
            case 203 -> {
                CoreWorld world = world(in.i32());
                Pos at = in.pos();
                in.item();
                in.bool();
                boolean solid = world.get(at.x(), at.y(), at.z()) != world.air();
                set(world, at.x(), at.y(), at.z(), world.air());
                out.bool(solid);
            }
            case 210 -> {
                CoreWorld world = world(in.i32());
                int x = in.i32();
                int z = in.i32();
                if (in.bool()) {
                    load(world, x, z);
                } else {
                    later.add(() -> unload(world, x, z));
                }
                out.bool(true);
            }
            case 211 -> {
                CoreWorld world = world(in.i32());
                int x = in.i32();
                int z = in.i32();
                in.bool();
                long token = in.i64();
                later.add(() -> {
                    load(world, x, z);
                    live.done(token, true);
                });
            }
            case 212 -> {
                askedForChunks.incrementAndGet();
                out.bool(world(in.i32()).loaded.contains(CoreWorld.pack(in.i32(), in.i32())));
            }
            case 213 -> {
                int world = in.i32();
                out.ints(Arrays.stream(players()).filter(id -> entity(id).at.w() == world).toArray());
            }
            case 214 -> {
                int world = in.i32();
                Box box = in.opt(i -> new Box(i.vec(), i.vec()));
                crowd(out, world, entity -> box == null || inside(box, entity.at));
            }
            case 228 -> {
                int world = in.i32();
                int x = in.i32();
                int z = in.i32();
                crowd(out, world, entity -> (int) Math.floor(entity.at.x()) >> 4 == x && (int) Math.floor(entity.at.z()) >> 4 == z);
            }
            case 215 -> {
                CoreEntity entity = make(in);
                String reason = in.str();
                out.i32(spawn(entity, reason) ? entity.id : NONE);
            }
            case 216 -> {
                Loc at = readLoc(in);
                CoreEntity entity = new CoreEntity(++lastEntity, UUID.randomUUID(), entityType("item"), at);
                entity.fields.put("item", in.item());
                in.bool();
                entities.put(entity.id, entity);
                out.i32(admitted(entity, fire(Events.ItemSpawn.NUMBER, o -> {
                    o.i32(entity.id);
                    writeLoc(o, at);
                    o.item((Item) entity.fields.get("item"));
                })));
            }
            case 217 -> {
                Loc at = readLoc(in);
                tell("sound " + in.str() + " at " + at.x() + " " + at.y() + " " + at.z());
                in.u8();
                in.f32();
                in.f32();
                in.i64();
                in.ints();
            }
            case 218 -> {
                readLoc(in);
                tell("particle " + HostContext.current().pack().keys("particle_type").get(in.i32()));
                byte[] options = in.bytes();
                if (options.length > 0) {
                    nbt(options);
                }
                in.i32();
                in.vec();
                in.f64();
                in.bool();
                in.ints();
            }
            case 219 -> writeLoc(out, world(in.i32()).spawn);
            case 220 -> writeBorder(out, world(in.i32()).border);
            case 221 -> {
                CoreEntity entity = make(in);
                entity.added = false;
                entities.put(entity.id, entity);
                out.i32(entity.id);
            }
            case 222 -> {
                CoreEntity entity = entity(in.i32());
                entity.added = true;
                out.bool(spawn(entity, in.str()));
            }
            case 223 -> {
                CoreWorld world = world(in.i32());
                String field = in.str();
                long[] forced = world.fields.get("forcedChunks") instanceof long[] list ? list : new long[0];
                out.bytes(nbt(field.equals("loadedChunks") ? world.loaded.stream().mapToLong(chunk -> chunk).toArray()
                        : field.startsWith(FORCED) ? (byte) (Arrays.stream(forced).anyMatch(is(field)) ? 1 : 0)
                        : world.fields.get(field)));
            }
            case 224 -> {
                CoreWorld world = world(in.i32());
                String field = in.str();
                Object value = nbt(in.bytes());
                if (field.startsWith(FORCED)) {
                    long[] before = world.fields.get("forcedChunks") instanceof long[] list ? list : new long[0];
                    LongStream others = Arrays.stream(before).filter(is(field).negate());
                    world.fields.put("forcedChunks",
                            ((Number) value).intValue() == 0 ? others.toArray() : LongStream.concat(others, LongStream.of(chunk(field))).toArray());
                    return;
                }
                world.fields.put(field, value);
                if (field.equals("spawn")) {
                    List<Object> at = ((Compound) value).list("pos");
                    world.spawn = new Loc(world.info.w(), (Integer) at.get(0), (Integer) at.get(1), (Integer) at.get(2),
                            (float) ((Compound) value).decimal("yaw", 0), 0);
                }
            }
            case 225 -> out.list(names.entrySet().stream()
                    .map(entry -> new Profile(entry.getKey(), entry.getValue(), List.of())).toList(),
                    MemoryCore::writeProfile);
            case 226 -> {
                CoreWorld world = world(in.i32());
                out.i32(containerAt(world, in.pos(), in.bool()));
            }
            case 227 -> {
                int id = in.i32();
                CoreWorld world = world(id);
                out.i32((int) entities.values().stream().filter(e -> e.added && e.at.w() == id).count());
                out.i32(world.loaded.size());
            }
            default -> throw error(Err.UNSUPPORTED, "op " + op);
        }
    }

    private void moveHome(CoreEntity player, Compound to) {
        player.forcedHome = to.flag("forced", false);
        player.home = null;
        for (CoreWorld world : worlds.values()) {
            if (world.info.key().equals(to.string("dimension"))) {
                List<Object> at = to.list("pos");
                player.home = new Loc(world.info.w(), (Integer) at.get(0), (Integer) at.get(1), (Integer) at.get(2),
                        (float) to.decimal("yaw", 0), (float) to.decimal("pitch", 0));
            }
        }
    }

    private void crowd(Out out, int world, Predicate<CoreEntity> wanted) {
        List<CoreEntity> found = entities.values().stream().filter(entity -> entity.added && entity.at.w() == world)
                .filter(wanted).toList();
        out.ints(found.stream().mapToInt(entity -> entity.id).toArray());
        out.list(found.stream().filter(entity -> !entity.seen).map(CoreEntity::info).toList(), MemoryCore::writeEntity);
        found.forEach(entity -> entity.seen = true);
    }

    /** The chunk of a field such as forced:3,-4. */
    private static long chunk(String field) {
        String[] parts = field.substring(FORCED.length()).split(",");
        return CoreWorld.pack(Integer.parseInt(parts[0]), Integer.parseInt(parts[1]));
    }

    private static LongPredicate is(String field) {
        long wanted = chunk(field);
        return chunk -> chunk == wanted;
    }

    private int containerFor(String block, boolean isDouble, int world, Pos at) {
        String kind = block.substring(block.indexOf(':') + 1).toUpperCase(Locale.ROOT);
        int size = switch (kind) {
            case "FURNACE" -> 3;
            case "HOPPER" -> 5;
            case "DISPENSER" -> 9;
            default -> isDouble ? 54 : 27;
        };
        String menu = switch (kind) {
            case "FURNACE", "HOPPER" -> kind.toLowerCase(Locale.ROOT);
            case "DISPENSER" -> "generic_3x3";
            default -> "generic_9x3";
        };
        return add(kind, size, HostContext.current().pack().keys("menu").indexOf("minecraft:" + menu), null,
                new Loc(world, at.x(), at.y(), at.z(), 0, 0), NONE).id;
    }

    private static boolean inside(Box box, Loc at) {
        return at.x() + 0.3 >= box.min().x() && at.x() - 0.3 <= box.max().x() && at.y() + 1.8 >= box.min().y()
                && at.y() <= box.max().y() && at.z() + 0.3 >= box.min().z() && at.z() - 0.3 <= box.max().z();
    }

    private CoreEntity make(In in) {
        Loc at = readLoc(in);
        world(at.w());
        CoreEntity entity = new CoreEntity(++lastEntity, UUID.randomUUID(), in.i32(), at);
        entity.fields.putAll(((Compound) nbt(in.bytes())).entries());
        if (entity.fields.get("Motion") instanceof List<?> speed) {
            entity.velocity = new Vec((double) speed.get(0), (double) speed.get(1), (double) speed.get(2));
        }
        return entity;
    }

    private static Item lying(CoreEntity thing) {
        Object stored = thing.fields.getOrDefault("DATA_ITEM", thing.fields.get("Item"));
        return stored instanceof Compound item ? Stacks.toWire(Stacks.fromForeign(item))
                : (Item) thing.fields.getOrDefault("item", Item.EMPTY);
    }

    /** The number of an entity, or none when a plugin has refused it. */
    private int admitted(CoreEntity entity, Answer answer) {
        if (answer.cancelled()) {
            remove(entity.id, Why.DISCARDED);
            return NONE;
        }
        return entity.id;
    }

    private boolean spawn(CoreEntity entity, String reason) {
        entities.put(entity.id, entity);
        entity.fields.put("Paper.SpawnReason", reason);
        return admitted(entity, fire(Events.CreatureSpawn.NUMBER, out -> {
            writeEntity(out, entity.info());
            out.str(reason);
        })) != NONE;
    }

    private boolean teleport(CoreEntity entity, Loc to, String cause, int flags) {
        Loc[] target = {to};
        if (entity.login != null) {
            Answer answer = fire(Events.PlayerTeleport.NUMBER, out -> {
                out.i32(entity.id);
                writeLoc(out, entity.at);
                writeLoc(out, to);
                out.str(cause);
                out.i32(flags);
            });
            if (answer.cancelled()) {
                return false;
            }
            if (answer.has(0)) {
                target[0] = readLoc(answer.changed());
            }
        }
        int from = entity.at.w();
        entity.at = target[0];
        if (entity.login != null && from != entity.at.w()) {
            fire(Events.PlayerChangedWorld.NUMBER, out -> {
                out.i32(entity.id);
                out.i32(from);
            });
        } else if (from != entity.at.w()) {
            renumberSilently(entity.id).run();
        }
        return true;
    }

    private void runEntity(int op, In in, Out out) {
        CoreEntity entity = op == 248 ? null : entity(in.i32());
        switch (op) {
            case 230 -> remove(entity.id, Why.DISCARDED);
            case 231 -> out.bool(teleport(entity, readLoc(in), in.str(), in.i32()));
            case 232 -> {
                Loc to = readLoc(in);
                String cause = in.str();
                int flags = in.i32();
                long token = in.i64();
                later.add(() -> live.done(token, entities.containsKey(entity.id) && teleport(entity, to, cause, flags)));
            }
            case 233 -> entity.velocity = in.vec();
            case 234 -> {
                int mask = in.i32();
                entity.set(Num.FLAGS, entity.flags() & ~mask | in.i32() & mask);
            }
            case 235 -> entity.numbers[in.u16()] = in.f64();
            case 236 -> out.f64(entity.numbers[in.u16()]);
            case 237 -> {
                entity.name = in.opt(In::bytes);
                entity.flag(Flag.NAMESHOWN, in.bool());
            }
            case 238 -> out.ints(entity.riders.stream().mapToInt(id -> id).toArray());
            case 239 -> {
                out.bool(!entity.riders.isEmpty());
                entity.riders.forEach(rider -> entity(rider).set(Num.VEHICLE, NONE));
                entity.riders.clear();
            }
            case 240 -> out.item(lying(entity));
            case 241 -> {
                entity.effects.put(in.i32(), new int[] {in.i32(), in.i32(), in.u8()});
                out.bool(true);
            }
            case 242 -> out.bytes(entity.effects());
            case 243 -> out.opt(entity.attributes.computeIfAbsent(in.i32(), id -> new AttrState(1, 1, List.of())),
                    MemoryCore::writeAttribute);
            case 244 -> {
                int attribute = in.i32();
                AttrState before = entity.attributes.get(attribute);
                entity.attribute(attribute, in.f64(), before == null ? List.of() : before.mods());
            }
            case 245 -> out.bytes(nbt(entity.data));
            case 246 -> entity.data = (Compound) nbt(in.bytes());
            case 247 -> out.i32(entity.fields.get("Owner") instanceof int[] owner ? byUuid(ownerOf(owner)) : NONE);
            case 248 -> out.i32(byUuid(in.uuid()));
            case 249 -> out.i32(inventoryOf(entity, in.u8()));
            default -> throw error(Err.UNSUPPORTED, "op " + op);
        }
    }

    private static UUID ownerOf(int[] parts) {
        return new UUID((long) parts[0] << 32 | parts[1] & 0xFFFFFFFFL, (long) parts[2] << 32 | parts[3] & 0xFFFFFFFFL);
    }

    private int byUuid(UUID uuid) {
        return entities.values().stream().filter(entity -> entity.uuid.equals(uuid)).findFirst()
                .map(entity -> entity.id).orElse(NONE);
    }

    private int inventoryOf(CoreEntity entity, int which) {
        String kind = which == 1 ? "ENDER_CHEST" : entity.login != null ? "PLAYER" : "CHEST";
        for (CoreInventory inventory : inventories.values()) {
            if (inventory.info.holder() == entity.id && inventory.info.kind().equals(kind)) {
                return inventory.id;
            }
        }
        return add(kind, kind.equals("PLAYER") ? CoreEntity.CARRIED : 27, NONE, null, null, entity.id).id;
    }

    private void runPlayer(int op, In in, Out out) {
        switch (op) {
            case 250 -> {
                CoreEntity player = entity(in.i32());
                tell(player.login + " was kicked: " + nameOf(in.bytes()));
                later.add(() -> {
                    if (entities.containsKey(player.id)) {
                        quit(player.id);
                    }
                });
            }
            case 251 -> {
                CoreEntity player = entity(in.i32());
                int slot = in.i16();
                int at = slot == NONE ? (int) player.get(Num.HELDSLOT) : slot;
                player.carried[at] = in.item();
                player.inventoryWrites[at] = ++player.inventoryRevision;
            }
            case 252 -> {
                CoreEntity player = entity(in.i32());
                Item[] items = readItems(in);
                System.arraycopy(items, 0, player.carried, 0, items.length);
                for (int i = 0; i < items.length; i++) {
                    player.inventoryWrites[i] = ++player.inventoryRevision;
                }
            }
            case 253, 262 -> entity(in.i32());
            case 254 -> mode(entity(in.i32()), in.u8());
            case 255 -> {
                CoreEntity player = entity(in.i32());
                String title = nameOf(in.opt(In::bytes));
                String subtitle = nameOf(in.opt(In::bytes));
                tell(player.login + " title " + title + " / " + subtitle + " " + in.i32() + " " + in.i32() + " "
                        + in.i32() + (in.bool() ? " reset" : ""));
            }
            case 256 -> tell(entity(in.i32()).login + " tab " + nameOf(in.bytes()) + " / " + nameOf(in.bytes()));
            case 257 -> {
                entity(in.i32());
                in.str();
                in.i8();
            }
            case 258 -> tell(entity(in.i32()).login + " fake blocks "
                    + in.list(i -> new BlockSet(i.i32(), i.i32(), i.i32(), i.i32())).size());
            case 259 -> tell(entity(in.i32()).login + " sees " + in.i32() + " " + in.bool());
            case 260 -> tell(entity(in.i32()).login + " reads " + in.item().id());
            case 261 -> {
                int player = in.i32();
                String message = in.str();
                later.add(() -> say(player, message));
            }
            case 263 -> tell(entity(in.i32()).login + " payload " + in.str() + " " + in.bytes().length);
            case 264 -> {
                CoreEntity player = entity(in.i32());
                player.set(Num.LEVEL, in.i32());
                player.set(Num.LEVELBAR, in.f32());
                player.set(Num.TOTALEXPERIENCE, in.i32());
            }
            case 270 -> {
                int size = in.i32();
                int menu = in.i32();
                out.i32(add("CHEST", size, menu, in.bytes(), null, NONE).id);
            }
            case 271 -> inventories.remove(in.i32());
            case 272 -> {
                CoreInventory inventory = inventory(in.i32());
                int slot = in.i32();
                inventory.items[slot] = in.item();
                inventory.revisions[slot]++;
            }
            case 273 -> {
                CoreInventory inventory = inventory(in.i32());
                Item[] items = readItems(in);
                for (int slot = 0; slot < inventory.items.length; slot++) {
                    inventory.items[slot] = slot < items.length ? items[slot] : Item.EMPTY;
                    inventory.revisions[slot]++;
                }
            }
            case 274 -> out.ints(inventory(in.i32()).viewers.stream().mapToInt(id -> id).toArray());
            case 275 -> out.i32(open(entity(in.i32()), inventory(in.i32()), in.bytes()));
            case 276 -> closeWindow(in.i32(), in.str());
            case 277 -> out.item(entity(in.i32()).cursor);
            case 278 -> entity(in.i32()).cursor = in.item();
            case 279 -> {
                CoreEntity player = entity(in.i32());
                ViewInfo info = new ViewInfo(player.view, player.top, inventory(player.top).info.menu(), player.title);
                out.i32(info.view());
                out.i32(info.top());
                out.i32(info.menu());
                out.bytes(info.title());
            }
            case 280 -> {
                in.uuid();
                tell("bar " + nameOf(in.bytes()) + " color " + in.u8() + " style " + in.u8() + " flags " + in.u8());
            }
            case 281 -> {
                in.uuid();
                int what = in.u8();
                tell("bar changes " + what + " to " + nameOf(in.bytes()) + " " + in.f32() + " " + in.u8() + " " + in.u8()
                        + " " + in.u8());
            }
            case 282 -> {
                in.uuid();
                tell("bar shown to " + Arrays.toString(in.ints()) + ", hidden from " + Arrays.toString(in.ints()));
            }
            case 283 -> {
                in.uuid();
                tell("bar gone");
            }
            case 284 -> {
                CoreEntity entity = entity(in.i32());
                int first = in.u8();
                Item[] items = readItems(in);
                if (entity.carried == null) {
                    System.arraycopy(items, 0, entity.gear, first, items.length);
                } else {
                    int[] slots = {(int) entity.get(Num.HELDSLOT), 40, 36, 37, 38, 39, 41, 42};
                    for (int i = 0; i < items.length; i++) {
                        int slot = slots[first + i];
                        entity.carried[slot] = items[i];
                        entity.inventoryWrites[slot] = ++entity.inventoryRevision;
                    }
                }
            }
            default -> throw error(Err.UNSUPPORTED, "op " + op);
        }
    }

    private void say(int player, String message) {
        try {
            chat(player, message);
        } catch (InterruptedException e) {
            throw new IllegalStateException(e);
        }
    }

    private void mode(CoreEntity player, int mode) {
        if (!fire(Events.PlayerGameModeChange.NUMBER, out -> {
            out.i32(player.id);
            out.u8(mode);
            out.u8(0);
            out.bool(false);
        }).cancelled()) {
            player.set(Num.PREVIOUSMODE, player.get(Num.MODE));
            player.set(Num.MODE, mode);
            player.flag(Flag.MAYFLY, mode == 1 || mode == 3);
        }
    }

    /** A player opens something himself. */
    public void open(int player, int inventory) {
        open(entity(player), inventory(inventory), Texts.toBytes(Component.empty()));
    }

    int open(CoreEntity player, CoreInventory inventory, byte[] title) {
        closeWindow(player.id, "OPEN_NEW");
        player.view = ++lastView;
        player.top = inventory.id;
        player.title = title;
        inventory.viewers.add(player.id);
        if (fire(Events.InventoryOpen.NUMBER, out -> {
            out.i32(player.id);
            out.i32(player.view);
            out.bool(false);
        }).cancelled()) {
            closeWindow(player.id, "CANT_USE");
            return NONE;
        }
        return player.view;
    }

    private void runRare(int op, In in, Out out) {
        switch (op) {
            case 300 -> {
                CoreWorld world = world(in.i32());
                in.i32();
                world.time = in.i64();
            }
            case 301 -> out.i64(world(in.i32()).time);
            case 303 -> {
                CoreWorld world = world(in.i32());
                String rule = in.str();
                if (rule.equals(EXPERIMENT)) {
                    throw error(Err.ARGUMENT, "no game rule " + rule);
                }
                out.str(world.rules.getOrDefault(rule, "true"));
            }
            case 304 -> {
                world(in.i32()).rules.put(in.str(), in.str());
                out.bool(true);
            }
            case 305 -> {
                readLoc(in);
                tell("explosion " + in.f32());
                in.bool();
                in.bool();
                in.i32();
                out.bool(true);
            }
            case 306 -> {
                CoreWorld world = world(in.i32());
                out.i32(world.highest(in.i32(), in.i32()));
                in.u8();
            }
            case 307 -> out.opt(trace(readLoc(in), in.vec(), in.f64(), in.u8(), in.bool(), in.bool()), (o, hit) -> {
                o.pos(hit.p());
                o.u8(hit.face());
                o.vec(hit.at());
                o.i32(hit.id());
            });
            case 308 -> {
                world(in.i32());
                in.bool();
            }
            case 309 -> {
                NewWorld world = new NewWorld(in.str(), in.str(), in.u8(), in.i64(), in.str(), in.bool(), in.bool(), in.bool(), in.opt(MemoryCore::readLoc));
                Loc spawn = world.spawn();
                tell("world " + world.name() + " is " + world.gen() + (world.structures() ? "" : " without structures")
                        + (world.bonusChest() ? " with a chest" : "") + (world.hardcore() ? " and hardcore" : "")
                        + (spawn == null ? "" : " at " + spawn.x() + ' ' + spawn.y() + ' ' + spawn.z() + ' ' + spawn.yaw() + ' ' + spawn.pitch()));
                if (spawn != null) {
                    begun.add(world.name());
                }
                out.opt(addWorld(world.key(), world.name(), world.env()), MemoryCore::writeWorld);
            }
            case 310 -> {
                int world = in.i32();
                in.bool();
                boolean allowed = !fire(Events.WorldUnload.NUMBER, o -> o.i32(world)).cancelled();
                if (allowed) {
                    worlds.remove(world);
                    for (int x = 0; x < 16; x++) {
                        for (int z = 0; z < 16; z++) {
                            TestRegion.touch(region, world, x, PRESENCE, z);
                        }
                    }
                    live.worldRemoved(world);
                }
                out.bool(allowed);
            }
            case 311 -> world(in.i32()).border = readBorder(in);
            case 312 -> {
                world(in.i32());
                in.i32();
                in.i32();
                in.str();
                in.bool();
                out.bool(true);
            }
            case 313 -> world(in.i32()).biomes.put(in.pos(), in.i32());
            case 314 -> {
                CoreWorld world = world(in.i32());
                Pos at = in.pos();
                in.item();
                in.bool();
                in.i32();
                Material block = Values.current().blocks().ofState(world.get(at.x(), at.y(), at.z())).material();
                out.list(block.isAir() || !block.isItem() ? List.of() : List.of(new Item(item(block), 1, new byte[0])),
                        Out::item);
            }
            case 315 -> {
                world(in.i32());
                in.pos();
                tell("effect " + in.i32() + " " + in.i32());
                in.ints();
            }
            case 316 -> out.bytes(nbt(world(in.i32()).chunkData.get(CoreWorld.pack(in.i32(), in.i32()))));
            case 317 -> world(in.i32()).chunkData.put(CoreWorld.pack(in.i32(), in.i32()), (Compound) nbt(in.bytes()));
            case 318 -> {
                CoreWorld world = world(in.i32());
                int x = in.i32();
                int z = in.i32();
                out.list(world.tiles.keySet().stream().filter(at -> at.x() >> 4 == x && at.z() >> 4 == z).toList(),
                        Out::pos);
            }
            case 319 -> {
                world(in.i32());
                in.i32();
                in.i32();
                out.ints(players());
            }
            case 320 -> {
                CoreEntity entity = entity(in.i32());
                damage(entity, in.f64(), in.i32(), in.i32());
            }
            case 321 -> entity(in.i32()).effects.remove(in.i32());
            case 322 -> {
                CoreEntity vehicle = entity(in.i32());
                CoreEntity rider = entity(in.i32());
                boolean on = in.bool();
                boolean refused = fire(Events.VehicleEnter.NUMBER, o -> {
                    o.i32(vehicle.id);
                    o.i32(rider.id);
                    o.bool(!on);
                }).cancelled();
                if (refused) {
                    out.bool(false);
                    return;
                }
                rider.set(Num.VEHICLE, on ? vehicle.id : NONE);
                out.bool(on ? vehicle.riders.add(rider.id) : vehicle.riders.remove((Integer) rider.id));
            }
            case 323 -> writeItems(out, entity(in.i32()).gear);
            case 324 -> {
                CoreEntity entity = entity(in.i32());
                entity.gear[in.u8()] = in.item();
                in.f32();
            }
            case 325 -> {
                int id = in.i32();
                String field = in.str();
                Object stored = id <= NONE && guests.containsKey(field) ? guests.get(field) : entity(id).fields.get(field);
                out.bytes(nbt(stored instanceof Item ? null : stored));
            }
            case 326 -> {
                CoreEntity entity = entity(in.i32());
                String field = in.str();
                Object value = nbt(in.bytes());
                entity.fields.put(field, value);
                if (field.equals("respawn")) {
                    moveHome(entity, (Compound) value);
                }
            }
            case 327 -> {
                CoreEntity shooter = entity(in.i32());
                CoreEntity projectile = new CoreEntity(++lastEntity, UUID.randomUUID(), in.i32(), shooter.at);
                projectile.velocity = in.vec();
                projectile.fields.put("Owner", Forms.stored(shooter.uuid));
                entities.put(projectile.id, projectile);
                out.i32(admitted(projectile, fire(Events.ProjectileLaunch.NUMBER, o -> {
                    o.i32(projectile.id);
                    o.i32(shooter.id);
                })));
            }
            case 328 -> {
                CoreEntity entity = entity(in.i32());
                entity.set(Num.TARGET, in.i32());
            }
            case 329 -> {
                CoreEntity entity = entity(in.i32());
                int attribute = in.i32();
                entity.attribute(attribute, entity.attributes.get(attribute).base(),
                        in.list(i -> new AttrMod(i.str(), i.f64(), i.u8(), i.bool())));
            }
            case 330 -> {
                CoreEntity player = entity(in.i32());
                player.flag(Flag.MAYFLY, in.bool());
                player.flag(Flag.FLYING, in.bool());
                player.set(Num.FLYSPEED, in.f32());
                player.set(Num.WALKSPEED, in.f32());
            }
            case 331 -> {
                tell(entity(in.i32()).login + " is listed as " + nameOf(in.opt(In::bytes)));
                in.i32();
            }
            case 332 -> {
                entity(in.i32());
                in.i64();
                in.bool();
                in.bool();
            }
            case 333 -> {
                entity(in.i32());
                in.i8();
            }
            case 334 -> {
                entity(in.i32());
                readLoc(in);
            }
            case 335 -> { // no bed of this world has a place beside it
                CoreEntity player = entity(in.i32());
                boolean stands = in.bool();
                Loc home = player.home;
                if (home != null && stands) {
                    home = player.forcedHome ? new Loc(home.w(), home.x() + 0.5, home.y() + 0.1, home.z() + 0.5, home.yaw(), home.pitch()) : null;
                }
                out.opt(home, MemoryCore::writeLoc);
            }
            case 336 -> {
                String login = entity(in.i32()).login;
                String statistic = in.str() + ' ' + in.str();
                tell("count of " + login + ' ' + statistic);
                out.i32(statistics.getOrDefault(statistic, 7));
            }
            case 337 -> {
                tell(entity(in.i32()).login + " dialog " + Snbt.print(nbt(in.bytes())));
            }
            case 338 -> {
                tell(entity(in.i32()).login + " border");
                in.opt(MemoryCore::readBorder);
            }
            case 339 -> ban(in.str(), in.str(), in.str(), in.i64(), in.str());
            case 340 -> {
                List<ListEntry> list = lists.getOrDefault(in.str(), new ArrayList<>());
                String target = in.str();
                list.removeIf(entry -> entry.target().equals(target) || entry.id().toString().equals(target));
            }
            case 341 -> {
                UUID player = in.uuid();
                if (in.bool()) {
                    ban("ops", player.toString(), "", 0, "");
                } else {
                    lists.getOrDefault("ops", new ArrayList<>()).removeIf(entry -> entry.id().equals(player));
                }
            }
            case 342 -> tell("stop");
            case 343 -> out.list(lists.getOrDefault(in.str(), List.of()), MemoryCore::writeListed);
            case 350 -> {
                List<ListEntry> list = lists.getOrDefault(in.str(), List.of());
                String target = in.str();
                out.opt(list.stream().filter(entry -> entry.target().equalsIgnoreCase(target) || entry.id().toString().equals(target))
                        .findFirst().orElse(null), MemoryCore::writeListed);
            }
            case 349 -> {
                CoreEntity player = entity(in.i32());
                long since = in.i64();
                long slots = 0;
                for (int i = 0; i < player.inventoryWrites.length; i++) {
                    if (since > player.inventoryRevision || player.inventoryWrites[i] > since) {
                        slots |= 1L << i;
                    }
                }
                out.i64(player.inventoryRevision);
                out.i64(slots);
            }
            case 348 -> {
                in.i32();
                statistics.put(in.str() + ' ' + in.str(), in.i32());
            }
            case 344 -> entity(in.i32()).at = worlds.get(0).spawn;
            case 346 -> recipes.put(in.str(), (Compound) nbt(in.bytes()));
            case 347 -> recipes.remove(in.str());
            case 345 -> {
                CoreEntity player = entity(in.i32());
                int menu = in.i32();
                Loc at = readLoc(in);
                String kind = switch (HostContext.current().pack().keys("menu").get(menu)) {
                    case "minecraft:crafting" -> "WORKBENCH";
                    case "minecraft:enchantment" -> "ENCHANTING";
                    case "minecraft:cartography_table" -> "CARTOGRAPHY";
                    case String name -> name.substring(name.indexOf(':') + 1).toUpperCase(Locale.ROOT);
                };
                int size = InventoryType.valueOf(kind).getDefaultSize();
                out.i32(open(player, add(kind, size, menu, null, at, NONE), Texts.toBytes(Component.text(kind))));
            }
            default -> throw error(Err.UNSUPPORTED, "op " + op);
        }
    }

    private void ban(String list, String target, String why, long until, String source) {
        UUID id = target.length() == 36 ? UUID.fromString(target) : new UUID(0, 0);
        lists.computeIfAbsent(list, name -> new ArrayList<>()).add(new ListEntry(
                id, names.getOrDefault(id, target), why, System.currentTimeMillis(), until, source));
    }

    private void damage(CoreEntity entity, double amount, int type, int by) {
        Answer answer = fire(Events.EntityDamage.NUMBER, out -> {
            out.i32(entity.id);
            out.str(by == NONE ? "CUSTOM" : "ENTITY_ATTACK");
            out.i32(type);
            out.i32(by);
            out.i32(by);
            out.pos(new Pos(0, Integer.MIN_VALUE, 0));
            out.bool(false);
            out.bool(false);
            out.f64(amount);
            out.doubles(new double[] {amount});
        });
        if (answer.cancelled()) {
            return;
        }
        double taken = answer.has(0) ? answer.changed().f64() : amount;
        entity.set(Num.HEALTH, Math.max(0, entity.get(Num.HEALTH) - taken));
        if (entity.get(Num.HEALTH) == 0 && entity.login == null) {
            fire(Events.EntityDeath.NUMBER, out -> {
                out.i32(entity.id);
                out.i32(type);
                out.i32(by);
                out.i32(NONE);
                out.opt(null, (o, at) -> { });
                out.i32(0);
                out.i32(5);
                out.f64(entity.get(Num.MAXHEALTH));
                out.bool(false);
                out.str("");
                out.u8(0);
                out.f32(1);
                out.f32(1);
            });
            remove(entity.id, Why.KILLED);
        }
    }

    /** The first block on the way that is not air, in small steps. */
    private Hit trace(Loc from, Vec way, double distance, int fluids, boolean ignorePassable, boolean withEntities) {
        CoreWorld world = world(from.w());
        for (double gone = 0; gone <= distance; gone += 0.01) {
            double x = from.x() + way.x() * gone;
            double y = from.y() + way.y() * gone;
            double z = from.z() + way.z() * gone;
            Pos at = new Pos((int) Math.floor(x), (int) Math.floor(y), (int) Math.floor(z));
            if (at.y() < world.info.minY() || at.y() >= world.info.maxY()) {
                return null;
            }
            if (world.get(at.x(), at.y(), at.z()) != world.air()) {
                int face = Math.abs(way.y()) > Math.max(Math.abs(way.x()), Math.abs(way.z())) ? way.y() > 0 ? 0 : 1
                        : Math.abs(way.x()) > Math.abs(way.z()) ? way.x() > 0 ? 4 : 5 : way.z() > 0 ? 2 : 3;
                return new Hit(at, face, new Vec(x, y, z), NONE);
            }
        }
        return null;
    }
}
