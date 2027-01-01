package gopher.link;

import gopher.boot.Exit;
import gopher.boot.HostModule;
import gopher.boot.HostRuntime;
import gopher.boot.launch.ApiLoader;
import gopher.boot.log.LogOutput;
import gopher.boot.log.Logging;
import gopher.boot.log.ServerLines;
import gopher.command.TreeNode;
import gopher.gen.Calls;
import gopher.gen.Core;
import gopher.gen.Discovery;
import gopher.gen.EntityInfo;
import gopher.gen.Item;
import gopher.gen.Layout;
import gopher.gen.Link;
import gopher.gen.Node;
import gopher.gen.PackInfo;
import gopher.gen.PlayerInfo;
import gopher.gen.Pos;
import gopher.gen.Port;
import gopher.gen.Why;
import gopher.gen.WorldInfo;
import gopher.nms.Internals;
import gopher.plugin.PluginJars;
import java.io.IOException;
import java.io.InputStream;
import java.nio.file.Path;
import java.util.HexFormat;
import java.util.List;
import java.util.UUID;
import java.util.function.Supplier;
import java.util.logging.Level;
import java.util.logging.Logger;
import org.bukkit.entity.Player;

/** The process of the plugin host: connects to the core and runs its calls until the core lets go. */
public final class HostProcess implements Calls {
    static final String FRAMED_LOG = "gopher.log.framed";
    private static final String REGION = "GOPHER_REGION";
    private static final String DOOR = "GOPHER_DOOR";
    private static final String TOKEN = "GOPHER_TOKEN";
    private static final String WORLDS = "GOPHER_WORLDS";
    private static final long SERVER_STACK = 16L << 20;
    /** All ticks wait for this thread, so it goes before the others where there is room for them beside it. */
    private static final int SERVER_PRIORITY = 8;
    private static final int MANY_CPUS = 5;

    private static volatile boolean disabled;

    private final HostRuntime runtime;
    private final LiveObjects live;
    private final Region region;
    private final MainPort main;
    private final AsyncPort async;
    private final Thread serverThread = Thread.currentThread();

    /** Entered through the launcher, inside the loader that also defines the API. */
    public static void main(ApiLoader loader) {
        InputStream lifeline = System.in;
        Logging.install(new LogOutput(Boolean.getBoolean(FRAMED_LOG)));
        Signals.ignore();
        Thread watch = new Thread(() -> awaitEnd(lifeline), "Lifeline");
        watch.setDaemon(true);
        watch.start();
        Thread server = new Thread(null, () -> run(loader), "Server thread", SERVER_STACK);
        server.setContextClassLoader(loader);
        if (Runtime.getRuntime().availableProcessors() >= MANY_CPUS) {
            server.setPriority(SERVER_PRIORITY);
        }
        server.start();
    }

    /** Our input has lines of the log for the plugins. The core closes it to end us. When that comes unasked, the core is gone. */
    private static void awaitEnd(InputStream lifeline) {
        try {
            ServerLines.read(lifeline);
        } catch (IOException e) {
            assert !disabled : e;
        }
        if (disabled) {
            ServerLines.finish();
            Exit.orderly(0);
        }
        Runtime.getRuntime().halt(Exit.CORE_LOST);
    }

    private static void run(ApiLoader loader) {
        HostProcess host;
        try {
            Region region = Region.map(Path.of(environment(REGION)));
            String door = environment(DOOR);
            byte[] token = HexFormat.of().parseHex(environment(TOKEN));
            region.doors(channel -> Doorbell.connect(door, token, channel));
            region.worlds(worlds());
            Path folder = Path.of("").toAbsolutePath();
            Internals.startIfNeeded(loader, folder, PluginJars.all(folder), region);
            host = new HostProcess(new HostRuntime(loader), region,
                    Doorbell.connect(door, token, Layout.MAIN_CHANNEL),
                    Doorbell.connect(door, token, Layout.ASYNC_CHANNEL));
        } catch (IOException | RuntimeException | Error e) {
            Exit.now(Exit.FAILED_START, "The plugin host cannot start", e);
            return;
        }
        try {
            host.main.serve();
        } catch (IOException | RuntimeException | Error e) {
            lost(Exit.CORE_LOST, "The connection to the core ended", e);
        }
    }

    /** Everything also works without, only slower. */
    private static SharedWorlds worlds() {
        String file = System.getenv(WORLDS);
        if (file == null || file.isEmpty()) {
            return null;
        }
        try {
            return SharedWorlds.map(file);
        } catch (IOException | RuntimeException | LinkageError e) {
            Logger.getLogger("Gopher").log(Level.WARNING,
                    "The plugins cannot see the memory of the worlds and have to ask for every block, which is slower", e);
            return null;
        }
    }

    private static String environment(String name) {
        String value = System.getenv(name);
        if (value == null) {
            throw new IllegalStateException(name + " is not set. Only the Gopher server can start this program.");
        }
        return value;
    }

    HostProcess(HostRuntime runtime, Region region, Doorbell mainDoor, Doorbell asyncDoor) {
        this.runtime = runtime;
        this.region = region;
        live = liveObjects(runtime.modules());
        main = new MainPort(region, mainDoor, this, live::event, HostProcess::lost);
        async = new AsyncPort(region, asyncDoor, live::event, ThreadDump::log, HostProcess::lost);
    }

    /** Once the plugins are disabled, the core may hang up at any time. */
    private static void lost(int exitCode, String reason, Throwable cause) {
        if (!disabled) {
            Exit.now(exitCode, reason, cause);
        }
    }

    private static LiveObjects liveObjects(List<HostModule> modules) {
        for (HostModule module : modules) {
            if (module instanceof LiveObjects live) {
                return live;
            }
        }
        throw new IllegalStateException("no module of this plugin host supplies worlds and players");
    }

    private Link link() {
        return new Link() {
            @Override
            public Port port(int thread) {
                return HostProcess.this.port(thread);
            }

            @Override
            public long moment() {
                live.settle();
                return lastMoment();
            }

            @Override
            public long lastMoment() {
                return main.moment() + async.changes();
            }
        };
    }

    private Port port(int thread) {
        if (Thread.currentThread() == serverThread) {
            live.settle();
            main.out.reset();
            return main;
        }
        if (thread == Link.MAIN) {
            throw new IllegalStateException("This may only be done on the server thread, not on "
                    + Thread.currentThread().getName());
        }
        return async.open();
    }

    /** Plugins may have changed blocks and items in there, and nothing of that waits longer than their code runs. */
    private <T> T settled(Supplier<T> work) {
        live.enter();
        try {
            return work.get();
        } finally {
            live.leave();
        }
    }

    private void settled(Runnable work) {
        settled(() -> {
            work.run();
            return null;
        });
    }

    @Override
    public void boot(byte[] data, String dir, String version) {
        Path folder = Path.of(dir).toAbsolutePath().normalize();
        live.connect(new Core(link()), region);
        runtime.boot(data, folder, PluginJars.folder(folder), version);
        runtime.plugins().activity().sendTo((plugin, since, depth) ->
                region.busyWith(plugin, main.current(), since, depth));
        runtime.plugins().subscriptions().sendTo(region::wanted);
    }

    @Override
    public Discovery discover(List<PackInfo> known) {
        return settled(() -> runtime.discover(known));
    }

    @Override
    public byte[] compose(byte[] files, boolean again) {
        return settled(() -> runtime.compose(files, again));
    }

    @Override
    public boolean fits(int choice, Item item) {
        return settled(() -> live.fits(choice, item));
    }

    @Override
    public List<String> load() {
        return settled(runtime::load);
    }

    @Override
    public void enable(boolean postWorld) {
        settled(() -> runtime.enable(postWorld));
    }

    @Override
    public void heartbeat(long tick) {
        region.heartbeat(tick);
        settled(() -> runtime.heartbeat(tick));
    }

    @Override
    public void turn() {
        settled(live::turn);
    }

    @Override
    public void disable() {
        disabled = true;
        settled(runtime::disable);
        async.stop();
    }

    @Override
    public boolean command(int sender, String line) {
        return settled(() -> {
            Internals.beforeCommand();
            return runtime.commands().execute(live.sender(sender), line);
        });
    }

    @Override
    public List<String> complete(int sender, String line) {
        return settled(() -> runtime.commands().complete(live.sender(sender), line));
    }

    @Override
    public List<Node> tree(int player) {
        return settled(() -> runtime.commands().tree((Player) live.sender(player)).stream().map(HostProcess::node).toList());
    }

    @Override
    public String signCommand(int player, Pos block, boolean front, String line) {
        return settled(() -> {
            String wanted = live.signCommand(player, block, front, line);
            return wanted == null ? null : runtime.commands().fromSign(live.sender(player), wanted);
        });
    }

    private static Node node(TreeNode node) {
        return new Node(node.kind(), node.name(), node.flags(), node.children().stream().mapToInt(i -> i).toArray(),
                node.redirect(), node.parser(), node.minimum(), node.maximum(), node.option(), node.literals());
    }

    @Override
    public void worldAdded(WorldInfo info) {
        settled(() -> live.worldAdded(info));
    }

    @Override
    public void worldRemoved(int world) {
        settled(() -> live.worldRemoved(world));
    }

    @Override
    public void playerAdded(PlayerInfo info) {
        settled(() -> live.playerAdded(info));
    }

    @Override
    public void entityGone(int entity, Why why, EntityInfo last, double health, double maxHealth) {
        settled(() -> live.entityGone(entity, why, last, health, maxHealth));
    }

    @Override
    public void done(long token, boolean ok) {
        settled(() -> live.done(token, ok));
    }

    @Override
    public void dump() {
        ThreadDump.log();
    }

    @Override
    public void opChanged(UUID player, boolean op) {
        live.opChanged(player, op);
    }

    @Override
    public String generator(String key, String name, String wanted) {
        return settled(() -> live.generator(key, name, wanted));
    }
}
