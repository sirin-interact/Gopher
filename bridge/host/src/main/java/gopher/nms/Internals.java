package gopher.nms;

import com.google.common.base.Throwables;
import gopher.boot.launch.ApiLoader;
import gopher.gen.MapInfo;
import gopher.link.Region;
import gopher.live.Lent;
import gopher.live.Live;
import gopher.live.entity.HostEntity;
import gopher.live.player.HostHuman;
import gopher.live.player.HostPlayer;
import gopher.live.map.HostMapView;
import gopher.relink.SpigotNames;
import gopher.synth.ClassIndex;
import gopher.value.meta.Metas;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.io.UncheckedIOException;
import java.net.InetSocketAddress;
import java.net.URL;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CompletionException;
import java.util.concurrent.Future;
import java.util.function.Supplier;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.logging.Level;
import java.util.logging.Logger;
import org.bukkit.Location;
import org.bukkit.Server;
import org.bukkit.World;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Entity;

/**
 * What plugins find that reach around the API: the classes of the operator's own official server, with hollow objects
 * behind them, and the packets of players. Nothing of it is loaded until a plugin turns out to need it.
 */
public final class Internals {
    /** Names a file that lists the official server and its libraries, one jar per line. */
    private static final String JARS = "gopher.server.jars";
    private static final String SERVER = "server.jar";
    private static final String NETTY = "netty-common-";
    /** Names the plugins that failed because nothing was there for them, one per line. */
    private static final String LEARNED = ".gopher/needs-internals.txt";
    private static volatile Internals current;

    private final Region region;
    private final Logger logger;
    private final Thread serverThread = Thread.currentThread();
    private final CompletableFuture<InetSocketAddress> address = new CompletableFuture<>();
    private final CompletableFuture<OfficialData> registries = new CompletableFuture<>();
    private final CompletableFuture<Hollow> hollow = new CompletableFuture<>();

    private Internals(Region region, Logger logger) {
        this.region = region;
        this.logger = logger;
    }

    /**
     * Looks through the plugins and prepares internals when any of them needs them. This has to happen before other classes
     * of the host are loaded, because some of them get more members then.
     */
    public static void startIfNeeded(ApiLoader loader, Path serverFolder, List<Path> plugins, Region region) {
        Logger logger = Logger.getLogger("Gopher");
        InternalsList known = new InternalsList();
        SpigotNames.prepare(serverFolder, logger);
        Set<String> learned = learned(serverFolder);
        List<JarScan> needed = plugins.parallelStream().map(plugin -> scan(plugin, known, logger))
                .filter(scan -> scan != null && (scan.isCurious() || known.wantsInternals(scan.plugin)
                        || learned.contains(scan.plugin))).toList();
        if (needed.isEmpty() || shortage() != null) {
            addLibraries(loader, serverFolder, logger);
            return;
        }
        logger.info("Preparing server internals for " + String.join(", ", needed.stream().map(scan -> scan.plugin).toList()));
        try {
            translate(needed, jars(serverFolder, loader));
            Set<String> calls = new HashSet<>();
            needed.forEach(scan -> calls.addAll(scan.calls));
            Grafts grafts = new Grafts();
            needed.forEach(scan -> scan.handles.forEach(grafts::handles));
            needed.forEach(scan -> scan.views.forEach(grafts::views));
            start(loader, serverFolder, grafts, calls, region, logger);
        } catch (IOException | UncheckedIOException e) {
            logger.log(Level.SEVERE, "Plugins that need server internals will not work", e);
        }
    }

    /** Reads the server alone, because the class path is not complete yet. */
    private static void translate(List<JarScan> plugins, List<Path> jars) throws IOException {
        List<JarScan> foreign = plugins.stream().filter(JarScan::isForeign).toList();
        if (foreign.isEmpty()) {
            return;
        }
        try (JarFile server = new JarFile(jars.stream().filter(jar -> jar.endsWith(SERVER)).findFirst().orElseThrow().toFile(), false)) {
            ClassIndex official = new ClassIndex(name -> {
                JarEntry entry = server.getJarEntry(name.replace('.', '/') + ".class");
                try (InputStream in = entry == null ? null : server.getInputStream(entry)) {
                    return in == null ? null : in.readAllBytes();
                } catch (IOException e) {
                    throw new UncheckedIOException("reading " + name, e);
                }
            });
            foreign.parallelStream().forEach(plugin -> plugin.translate(official));
        }
    }

    /** Why there are none for any plugin, or null. */
    static String shortage() {
        if (!Differences.VERSIONS.contains(System.getProperty("gopher.version", ""))) {
            return "Gopher only has them for Minecraft " + String.join(", ", Differences.VERSIONS);
        }
        String jars = System.getProperty(JARS);
        return jars == null || new File(jars).length() == 0 ? "the official server is missing" : null;
    }

    static boolean exist() {
        return current != null;
    }

    private static JarScan scan(Path plugin, InternalsList known, Logger logger) {
        try {
            return JarScan.of(plugin, known);
        } catch (IOException e) {
            logger.log(Level.FINE, "Cannot look into " + plugin, e);
            return null;
        }
    }

    /** Makes the official classes visible and loads their data, which takes a few seconds, on a thread of its own. */
    private static void start(ApiLoader loader, Path folder, Grafts grafts, Set<String> calls, Region region, Logger logger)
            throws IOException {
        AccessWidener widener = new AccessWidener(calls);
        loader.extend(jars(folder, loader), new ApiLoader.Adapter() {
            @Override
            public boolean concerns(String className) {
                return className.startsWith("net.minecraft.") || grafts.concerns(className);
            }

            @Override
            public byte[] adapt(String className, byte[] classFile) {
                byte[] open = className.startsWith("net.minecraft.") ? widener.widen(classFile) : classFile;
                return grafts.concerns(className) ? grafts.graft(className, open) : open;
            }
        });
        for (String name : grafts.newClasses()) {
            loader.generate(name, () -> grafts.generate(name));
        }
        Internals internals = new Internals(region, logger);
        current = internals;
        Thread thread = new Thread(internals::prepare, "Official data");
        thread.setDaemon(true);
        thread.setContextClassLoader(loader);
        thread.start();
    }

    /** On every server plugins find what the official one brings along, such as the classes for accounts. */
    private static void addLibraries(ApiLoader loader, Path folder, Logger logger) {
        String list = System.getProperty(JARS);
        if (list == null || !Files.exists(folder.resolve(list))) {
            return;
        }
        try {
            List<Path> jars = jars(folder, loader);
            jars.removeIf(jar -> jar.endsWith(SERVER));
            loader.add(jars);
        } catch (IOException e) {
            logger.log(Level.WARNING, "Plugins will not find the libraries of the official server", e);
        }
    }

    /** Leaves out the libraries that the API brings along already. */
    private static List<Path> jars(Path folder, ApiLoader loader) throws IOException {
        Set<String> known = new HashSet<>();
        String netty = null;
        for (URL url : loader.getURLs()) {
            String file = fileOf(url.getPath());
            known.add(artifactOf(file));
            if (file.startsWith(NETTY)) {
                netty = file.substring(NETTY.length(), file.length() - ".jar".length());
            }
        }
        List<Path> jars = new ArrayList<>();
        for (String line : Files.readAllLines(folder.resolve(System.getProperty(JARS)))) {
            String file = fileOf(line);
            // The parts of Netty only work with each other when they are of the same version.
            boolean fits = !file.startsWith("netty-") || netty == null || file.contains(netty);
            if (fits && known.add(artifactOf(file))) {
                jars.add(folder.resolve(line));
            }
        }
        return jars;
    }

    private static String fileOf(String path) {
        return path.substring(Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\')) + 1);
    }

    /** The name without the version. What follows stays, because it may name the system that the file is for. */
    static String artifactOf(String file) {
        return file.replaceFirst("\\.jar$", "").replaceFirst("-\\d[^-]*", "");
    }

    private void prepare() {
        long begin = System.nanoTime();
        try {
            OfficialData data = new OfficialData();
            Constants.blockMaterials();
            registries.complete(data);
            Protocols protocols = new Protocols(data.access);
            Hollow objects = new Hollow(data, serverThread);
            Connections connections = new Connections(protocols, objects, logger);
            Hollow.warmUp();
            InetSocketAddress place = address.join();
            objects.connect(connections, connections.listen(region.openPackets(), place));
            Live.schedulers().waiting(connections::turn);
            logger.info(String.format("Prepared server internals for plugins in %.1f s", (System.nanoTime() - begin) / 1e9));
            Lent.lender(new Loans());
            Metas.readProfiles(Bridges::storedProfile);
            hollow.complete(objects);
        } catch (Throwable e) {
            logger.log(Level.SEVERE, "Plugins that need server internals will not work: these cannot be prepared", e);
            registries.complete(null);
            hollow.completeExceptionally(e);
        }
    }

    private static Set<String> learned(Path folder) {
        try {
            Path file = folder.resolve(LEARNED);
            return Files.exists(file) ? Set.copyOf(Files.readAllLines(file)) : Set.of();
        } catch (IOException e) {
            return Set.of();
        }
    }

    /** Remembers a plugin that failed for want of internals, which nobody can see in its jar. Answers whether it will find them next time. */
    public static boolean learn(Path folder, String plugin, Throwable failure) {
        if (current != null || shortage() != null || !isWant(failure)) {
            return false;
        }
        try {
            Set<String> names = new TreeSet<>(learned(folder));
            names.add(plugin);
            Path file = folder.resolve(LEARNED);
            Files.createDirectories(file.getParent());
            Files.write(file, names);
            return true;
        } catch (IOException e) {
            return false;
        }
    }

    static boolean isWant(Throwable failure) {
        for (Throwable each : Throwables.getCausalChain(failure)) {
            boolean isMissing = each instanceof ClassNotFoundException || each instanceof NoClassDefFoundError;
            String name = isMissing ? String.valueOf(each.getMessage()).replace('/', '.') : "";
            if (name.contains("net.minecraft.") || name.contains("org.bukkit.craftbukkit.")) {
                return true;
            }
        }
        return false;
    }

    /** Waits until the registries of the game are full, for whoever looks into them before there is a server. */
    public static void awaitRegistries() {
        registryData();
    }

    static OfficialData registryData() {
        return current == null ? null : current.registries.join();
    }

    /** The server object exists. */
    public static void serverStarted(Server server) {
        if (current != null) {
            current.address.complete(new InetSocketAddress(server.getIp(), server.getPort()));
        }
    }

    /** Waits until everything is there, because plugins read some of it out of fields. */
    public static void await(Object server) {
        if (current != null) {
            Hollow objects = current.hollow.handle((done, failure) -> done).join();
            if (objects != null) {
                objects.adorn(server);
                Live.worlds().all().forEach(objects.levels()::of);
            }
        }
    }

    /** Somebody is about to leave, and the core still takes what he has. */
    public static void leaving(HostPlayer player) {
        if (current != null && player.window() != null) {
            Menus.leave(player);
        }
    }

    /**
     * Somebody is about to appear in the game. What a plugin got for him during the login becomes complete now, as on a real server,
     * because the plugin may have kept it and never asks again.
     */
    public static void arriving(HostPlayer player) {
        // A plugin may read the raw player field in its join handler.
        if (current != null && areReady()) {
            hollow().playerOf(player);
        }
    }

    /** Some listeners read CraftEntity.entity directly from an event, without calling getHandle. */
    public static void forEvent(Entity entity) {
        if (current != null && entity instanceof HostEntity host && host.official() == null && areReady()) {
            Handles.entity(host);
        }
    }

    /** Somebody has left, and all plugins have heard of it. */
    public static void left(HostPlayer player) {
        if (areReady()) {
            hollow().connections().left(player.getUniqueId());
            hollow().levels().playerLeft();
        }
    }

    /** Somebody looks at another window, or at none when the number is zero. */
    public static void windowChanged(HostHuman player, int number) {
        if (current != null && player.official() != null && areReady()) {
            Menus.follow(player.official(), player, number);
        }
    }

    /** Runs something once more when packets of a plugin, such as a new title for the window, may arrive behind it. */
    public static void afterPackets(HostPlayer player, Runnable work) {
        if (areReady()) {
            hollow().connections().afterPackets(player.getUniqueId(), work);
        }
    }

    /** Some plugins read CraftWorld.world directly, before calling getHandle. */
    public static void worldAdded(World world) {
        Internals internals = current;
        if (internals != null && internals.hollow.state() == Future.State.SUCCESS) {
            internals.hollow.resultNow().levels().of(world);
        }
    }

    /** CraftChunk.level points to the same official world as CraftWorld.world. */
    public static void chunkCreated(Object chunk, World world) {
        Internals internals = current;
        if (internals != null && internals.hollow.state() == Future.State.SUCCESS) {
            Official.set(chunk, "level", Official.get(world, "world"));
        }
    }

    public static void worldRemoved(World world) {
        if (areReady()) {
            LevelChunks.forget(world);
        }
    }

    /** Plugins read the official map of a view out of a field, so it has to be there from the beginning. */
    public static void mapChanged(HostMapView view, MapInfo info) {
        if (areReady()) {
            MapAccess.adorn(view, info);
        }
    }

    /** A command is about to run. What its player did before in a window that only plugins know waits for the next tick. */
    public static void beforeCommand() {
        Internals internals = current;
        if (internals != null && internals.hollow.state() == Future.State.SUCCESS) {
            Menus.catchUp();
        }
    }

    /** Stop the official server and drain packets before plugins handle their disable event. */
    public static void stopping() {
        Internals internals = current;
        if (internals != null && internals.hollow.state() == Future.State.SUCCESS) {
            Hollow hollow = internals.hollow.resultNow();
            Official.set(hollow.server(), "running", false);
            hollow.connections().finishPackets();
        }
    }

    /** Runs what plugins gave the official server to do on its thread. */
    public static void heartbeat() {
        Internals internals = current;
        if (internals != null && internals.hollow.state() == Future.State.SUCCESS) {
            internals.hollow.resultNow().tick();
        }
    }

    /** The source that a command gets, which is an official one, or null when there are none. */
    public static CommandSourceStack source(CommandSender sender, Entity executor, Location location) {
        return areReady() ? (CommandSourceStack) Sources.of(sender, executor, location) : null;
    }

    /** Argument types of the game only work while its own code would parse a command. */
    public static <T> T whileParsing(CommandSender sender, Supplier<T> action) {
        return areReady() ? ParseScope.run(sender, action) : action.get();
    }

    /** Whether it is a text of the official server. */
    public static boolean isText(Object what) {
        return areReady() && Official.type("network.chat.Component").isInstance(what);
    }

    /** Waits until they are there. Without them, or when they could not be prepared, everything else works as usual. */
    private static boolean areReady() {
        Internals internals = current;
        return internals != null && (internals.hollow.state() == Future.State.SUCCESS
                || internals.hollow.handle((done, failure) -> failure == null).join());
    }

    static Hollow hollow() {
        Internals internals = current;
        if (internals == null) {
            throw new IllegalStateException("no plugin has asked for server internals");
        }
        try {
            return internals.hollow.join();
        } catch (CompletionException e) {
            throw new IllegalStateException("server internals could not be prepared", e.getCause());
        }
    }
}
