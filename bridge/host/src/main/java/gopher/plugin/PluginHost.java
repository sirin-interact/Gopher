package gopher.plugin;

import gopher.adapter.Adapters;
import gopher.boot.HostContext;
import gopher.boot.HostServer;
import gopher.boot.HostSettings;
import gopher.nms.Internals;
import gopher.nms.InternalsList;
import gopher.relink.LinkReport;
import gopher.relink.LibraryClasses;
import gopher.relink.Relinker;
import gopher.relink.SpigotNames;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import io.papermc.paper.plugin.bootstrap.PluginBootstrap;
import io.papermc.paper.plugin.bootstrap.PluginProviderContext;
import io.papermc.paper.plugin.configuration.PluginMeta;
import io.papermc.paper.plugin.lifecycle.event.registrar.ReloadableRegistrarEvent;
import io.papermc.paper.plugin.loader.PluginClasspathBuilder;
import io.papermc.paper.plugin.loader.PluginLoader;
import io.papermc.paper.plugin.loader.library.ClassPathLibrary;
import io.papermc.paper.plugin.provider.entrypoint.DependencyContext;
import java.io.IOException;
import java.net.URL;
import java.net.URLClassLoader;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;
import java.util.TreeSet;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CompletionException;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.jar.JarFile;
import java.util.logging.Level;
import java.util.logging.Logger;
import java.util.zip.ZipFile;
import org.bukkit.Bukkit;
import org.bukkit.command.PluginCommandYamlParser;
import org.bukkit.event.HandlerList;
import org.bukkit.event.server.PluginDisableEvent;
import org.bukkit.event.server.PluginEnableEvent;
import org.bukkit.permissions.Permission;
import org.bukkit.plugin.InvalidDescriptionException;
import org.bukkit.plugin.InvalidPluginException;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.PluginDescriptionFile;
import org.bukkit.plugin.PluginLoadOrder;
import org.bukkit.plugin.RegisteredListener;
import org.bukkit.plugin.SimplePluginManager;
import org.bukkit.plugin.UnknownDependencyException;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.plugin.java.LibraryLoader;
import org.bukkit.plugin.java.PluginClassLoader;

/** Loads, enables and disables plugins. Everything but dependency questions happens on the server thread. */
public final class PluginHost implements DependencyContext {
    private static final int LIBRARIES_AT_ONCE = 4;
    private static volatile PluginHost current;

    private final HostContext context;
    private final Logger logger;
    private final Path folder;
    private final Activity activity = new Activity(this);
    private final Subscriptions subscriptions = new Subscriptions();
    private final Silence silence = new Silence();
    private final EarlyChanges changes;
    /** One for each thread, because it can only work for one plugin at a time. */
    private final ThreadLocal<LibraryLoader> libraryLoaders = ThreadLocal.withInitial(() -> new LibraryLoader(PluginHost.this.logger));
    private volatile List<PluginEntry> plugins = List.of();
    private ShownPlugins shown;
    private PermissionFile permissionFile;
    private boolean commandsCollected;

    public PluginHost(HostContext context) {
        this.context = context;
        logger = context.logger();
        folder = context.pluginFolder();
        changes = new EarlyChanges(context);
        LibraryLoader.LIBRARY_LOADER_FACTORY = LibraryClasses::of;
        current = this;
    }

    /** Registers the classes of this package that need a generated subclass. */
    public static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(PaperPluginMeta.CLASS_NAME).extending(PaperPluginMeta.class.getName()));
        synthesizer.register(ClassSpec.named(BootstrapState.CLASS_NAME).extending(BootstrapState.class.getName()));
    }

    public static PluginHost current() {
        PluginHost host = current;
        if (host == null) {
            throw new IllegalStateException("the plugin host has not been started");
        }
        return host;
    }

    public Activity activity() {
        return activity;
    }

    public EarlyChanges changes() {
        return changes;
    }

    public Subscriptions subscriptions() {
        return subscriptions;
    }

    public PermissionFile permissionFile() {
        return permissionFile;
    }

    /** Once per tick. */
    public void heartbeat() {
        subscriptions.refresh();
        silence.tell(logger);
        SpigotNames.tell(logger);
    }

    Silence silence() {
        return silence;
    }

    void showIn(SimplePluginManager manager) {
        shown = ShownPlugins.of(manager);
    }

    void subscriptionsChanged() {
        if (Bukkit.isPrimaryThread()) {
            subscriptions.refresh();
        }
    }

    public static int[] versionNumbers(String version) {
        int[] numbers = new int[3];
        String[] parts = version.split("[.-]");
        for (int i = 0; i < numbers.length && i < parts.length; i++) {
            try {
                numbers[i] = Integer.parseInt(parts[i]);
            } catch (NumberFormatException e) {
                break;
            }
        }
        return numbers;
    }

    /** Reads the plugin folder. Plugins that cannot work here are left out and named. */
    public void discover() {
        InternalsList internals = new InternalsList();
        Map<String, PluginEntry> found = new LinkedHashMap<>();
        List<Path> more = PluginJars.more(context.serverFolder());
        for (PluginEntry entry : new PluginFolder(folder, more, HostSettings.UPDATE_FOLDER, logger).read()) {
            String reason = internals.refusal(entry.name());
            if (reason != null) {
                logger.severe(entry.name() + " " + entry.meta.getVersion() + " is not loaded: it " + reason);
                continue;
            }
            PluginEntry earlier = found.putIfAbsent(entry.name(), entry);
            if (earlier != null) {
                logger.severe("Two files contain the plugin " + entry.name() + ": using " + earlier.file.getFileName()
                        + ", ignoring " + entry.file.getFileName());
            }
        }
        plugins = LoadOrder.of(found.values(), cycle ->
                logger.warning("Plugins depend on each other in a circle, their order is a guess: " + cycle));
        for (int i = 0; i < plugins.size(); i++) {
            plugins.get(i).index = i;
        }
        permissionFile = new PermissionFile(context.serverFolder().resolve(HostSettings.PERMISSION_FILE), Bukkit.getPluginManager(), logger);
    }

    /** Compares every plugin with the API. This is most of the loading time, so it runs on several threads. */
    public void link() {
        int threads = Math.clamp(Runtime.getRuntime().availableProcessors() / 2, 1, 4);
        try (ExecutorService pool = Executors.newFixedThreadPool(threads)) {
            for (PluginEntry entry : plugins) {
                pool.execute(() -> entry.relinker = relinker(entry));
            }
        }
        for (PluginEntry entry : plugins) {
            reportLinks(entry);
        }
    }

    private Relinker relinker(PluginEntry entry) {
        String apiVersion = entry.meta.getAPIVersion();
        boolean legacy = entry.paper() == null
                && (apiVersion == null || Arrays.compare(versionNumbers(apiVersion), new int[] {1, 13, 0}) < 0);
        return new Relinker(context.synthesizer().index(), entry.file, legacy, !new InternalsList().hides(entry.name()), logger);
    }

    private void reportLinks(PluginEntry entry) {
        logger.log(entry.relinker.report().internals().isEmpty() ? Level.INFO : Level.WARNING, about(entry));
    }

    private static String about(PluginEntry entry) {
        return entry.name() + " " + entry.meta.getVersion() + ": " + entry.relinker.report().summary();
    }

    /** One line for each plugin that uses something that is not here. */
    public List<String> doubts() {
        return plugins.stream().filter(entry -> entry.relinker != null && !entry.relinker.report().complete())
                .map(PluginHost::about).toList();
    }

    /** The versions of all loaded plugins by their names. */
    public Map<String, String> versions() {
        Map<String, String> versions = new TreeMap<>();
        for (Plugin plugin : Bukkit.getPluginManager().getPlugins()) {
            versions.put(plugin.getName(), plugin.getPluginMeta().getVersion());
        }
        return versions;
    }

    /** Runs the loaders and bootstrappers of paper-plugin.yml plugins, before anything else of any plugin. */
    public void bootstrap() {
        for (PluginEntry entry : LoadOrder.forBootstrap(plugins, cycle ->
                logger.warning("Bootstrappers depend on each other in a circle: " + cycle))) {
            if (entry.paper() == null) {
                continue;
            }
            activity.enter(entry.index, Ledger.LIFE);
            try {
                bootstrap(entry, entry.paper());
            } catch (Throwable e) {
                fail(entry, "Could not bootstrap", e);
            } finally {
                activity.leave();
            }
        }
    }

    private void bootstrap(PluginEntry entry, PaperPluginMeta meta) throws Exception {
        requireRecentApi(meta.getAPIVersion()); // on Paper such plugins may ask for a newer version than the one of the server
        List<Path> libraries = libraries(entry, meta.loader());
        entry.paperLoader = new PaperPluginLoader(meta, entry.file, dataFolder(entry).toFile(), libraries,
                entry.relinker, context.loader());
        if (meta.bootstrapper() != null) {
            Internals.awaitRegistries();
            entry.bootstrap = (PluginBootstrap) newInstance(meta.bootstrapper(), entry.paperLoader);
            entry.bootstrap.bootstrap(state(entry));
            state(entry).close();
        }
    }

    /** Plugins from before 1.13 do not name a version. */
    public static void requireApi(String wanted) throws InvalidPluginException {
        String here = HostContext.current().version().minecraft();
        if (wanted != null && isOlder(here, wanted)) {
            throw new InvalidPluginException("needs API version " + wanted + ", this server has " + here);
        }
        requireRecentApi(wanted);
    }

    private static void requireRecentApi(String wanted) throws InvalidPluginException {
        if (!HostSettings.MINIMUM_API.isEmpty() && (wanted == null || isOlder(wanted, HostSettings.MINIMUM_API))) {
            throw new InvalidPluginException((wanted == null ? "names no API version" : "is for API version " + wanted)
                    + ", but misc.minimum-api only allows " + HostSettings.MINIMUM_API + " and newer");
        }
    }

    private static boolean isOlder(String version, String other) {
        return Arrays.compare(versionNumbers(version), versionNumbers(other)) < 0;
    }

    private Path dataFolder(PluginEntry entry) {
        return folder.resolve(entry.name());
    }

    private BootstrapState state(PluginEntry entry) {
        if (entry.bootstrapState == null) {
            entry.bootstrapState = BootstrapState.of(entry.meta, dataFolder(entry), entry.file);
        }
        return entry.bootstrapState;
    }

    private static Object newInstance(String className, ClassLoader loader) throws ReflectiveOperationException {
        return Class.forName(className, true, loader).getDeclaredConstructor().newInstance();
    }

    /** Asks the plugin's own loader class which libraries it needs. It runs in a loader that is thrown away. */
    private List<Path> libraries(PluginEntry entry, String loaderClass) throws Exception {
        List<Path> files = new ArrayList<>();
        if (loaderClass == null) {
            return files;
        }
        List<ClassPathLibrary> requested = new ArrayList<>();
        try (URLClassLoader temporary = new URLClassLoader(
                new URL[] {entry.file.toUri().toURL()}, context.loader())) {
            PluginLoader loader = (PluginLoader) newInstance(loaderClass, temporary);
            loader.classloader(new PluginClasspathBuilder() {
                @Override
                public PluginClasspathBuilder addLibrary(ClassPathLibrary library) {
                    requested.add(library);
                    return this;
                }

                @Override
                public PluginClasspathBuilder addToPluginClasspath(Path file) {
                    files.add(file);
                    return this;
                }

                @Override
                public PluginProviderContext getContext() {
                    return state(entry);
                }
            });
            for (ClassPathLibrary library : requested) {
                files.addAll(LibrarySource.usual().fetch(library, entry.meta.getName(), logger, () -> {
                    List<Path> found = new ArrayList<>();
                    library.register(found::add);
                    return found;
                }));
            }
        }
        return files;
    }

    /** Creates every plugin, then calls onLoad of each. Returns all names, so that a position names a plugin. */
    public List<String> load() {
        try (ExecutorService pool = Executors.newFixedThreadPool(LIBRARIES_AT_ONCE)) {
            fetchLibraries(pool);
            for (PluginEntry entry : plugins) {
                if (entry.state != PluginEntry.State.FAILED) {
                    construct(entry);
                }
            }
        }
        for (PluginEntry entry : plugins) {
            if (entry.state == PluginEntry.State.LOADED) {
                onLoad(entry);
            }
        }
        return plugins.stream().map(PluginEntry::name).toList();
    }

    private void construct(PluginEntry entry) {
        activity.enter(entry.index, Ledger.LIFE);
        try {
            for (String name : entry.meta.getPluginDependencies()) {
                PluginEntry dependency = find(name);
                if (dependency == null || dependency.state == PluginEntry.State.FAILED) {
                    throw new UnknownDependencyException("it needs the plugin " + name
                            + (dependency == null ? ", which is not installed" : ", which failed to load"));
                }
            }
            entry.plugin = entry.paper() == null ? createPlugin(entry) : createPaperPlugin(entry);
            shown.add(entry.plugin);
            entry.state = PluginEntry.State.LOADED;
        } catch (UnknownDependencyException e) {
            giveUp(entry);
            logger.severe("Could not load " + entry.meta.getDisplayName() + ": " + e.getMessage());
        } catch (Throwable e) {
            fail(entry, "Could not load", e);
        } finally {
            activity.leave();
        }
    }

    private JavaPlugin createPaperPlugin(PluginEntry entry) throws ReflectiveOperationException {
        return entry.bootstrap != null
                ? entry.bootstrap.createPlugin(state(entry))
                : (JavaPlugin) newInstance(entry.meta.getMainClass(), entry.paperLoader);
    }

    private JavaPlugin createPlugin(PluginEntry entry) throws Exception {
        PluginDescriptionFile description = (PluginDescriptionFile) entry.meta;
        Bukkit.getUnsafe().checkSupported(description);
        List<Path> extra = libraries(entry, description.getPaperPluginLoader());
        ClassLoader libraries = null;
        if (entry.libraries != null) {
            try {
                libraries = entry.libraries.get();
            } catch (ExecutionException e) {
                throw e.getCause() instanceof Exception reason ? reason : e;
            }
        } else if (!description.getLibraries().isEmpty() || !extra.isEmpty()) {
            libraries = named(description, extra);
        }
        JarFile jar = new JarFile(entry.file.toFile(), true, ZipFile.OPEN_READ, Runtime.version());
        try {
            JavaPlugin plugin = new PluginClassLoader(sight(entry), description, dataFolder(entry).toFile(),
                    entry.file.toFile(), libraries, jar, this).getPlugin();
            Adapters.install(plugin.getClass().getClassLoader(), logger);
            return plugin;
        } catch (Throwable e) {
            jar.close();
            throw e;
        }
    }

    /** Fetches what a plugin.yml names. */
    private ClassLoader named(PluginDescriptionFile description, List<Path> extra) throws Exception {
        LibraryLoader loader = libraryLoaders.get();
        return LibrarySource.usual().fetch(loader, description.getName(), logger, () -> loader.createLoader(description, extra));
    }

    /** Begins with the libraries of all plugins that need no code of their own for that. After an update that can be hundreds of files. */
    private void fetchLibraries(ExecutorService pool) {
        List<PluginEntry> those = plugins.stream().filter(entry -> entry.state != PluginEntry.State.FAILED
                && entry.meta instanceof PluginDescriptionFile description && description.getPaperPluginLoader() == null
                && !description.getLibraries().isEmpty()).toList();
        if (those.size() < 2) {
            return;
        }
        AtomicInteger done = new AtomicInteger();
        for (PluginEntry entry : those) {
            PluginDescriptionFile description = (PluginDescriptionFile) entry.meta;
            entry.libraries = CompletableFuture.supplyAsync(() -> {
                try {
                    return named(description, List.of());
                } catch (Exception e) {
                    throw new CompletionException(e);
                } finally {
                    int ready = done.incrementAndGet();
                    if (LibrarySource.usual().hasFetched()) {
                        logger.info("The libraries of " + ready + " of " + those.size() + " plugins are here");
                    }
                }
            }, pool);
        }
    }

    private ClassLoader sight(PluginEntry entry) {
        InternalsList known = new InternalsList();
        return known.hides(entry.name()) ? new Blinkers(context.loader(), known.looksAround(entry.name())) : context.loader();
    }

    private void onLoad(PluginEntry entry) {
        entry.plugin.getLogger().info("Loading server plugin " + entry.meta.getDisplayName());
        activity.enter(entry.index, Ledger.LIFE);
        try {
            entry.plugin.onLoad();
        } catch (Throwable e) {
            fail(entry, "Error occurred while loading", e);
        } finally {
            activity.leave();
        }
    }

    private void giveUp(PluginEntry entry) {
        entry.state = PluginEntry.State.FAILED;
        LifecycleTypes.unregister(entry.meta);
        if (entry.plugin == null) {
            step(entry, "closing the class loader of", () -> ClassLoaders.close(entry.meta));
        }
    }

    private void fail(PluginEntry entry, String what, Throwable e) {
        giveUp(entry);
        if (Internals.learn(context.serverFolder(), entry.name(), e)) {
            logger.severe(entry.name() + " needs server internals, which are only prepared when the server starts and did not seem to be"
                    + " needed. Restart the server, and " + entry.name() + " will find them");
        }
        Throwable reason = e instanceof InvalidPluginException && e.getCause() != null ? e.getCause() : e;
        logger.log(Level.SEVERE, what + " " + entry.meta.getDisplayName(), reason);
    }

    /** Adapts one class. Called by the class loader of the API. */
    public byte[] relink(PluginDescriptionFile description, String path, byte[] classFile) {
        int index = indexOf(description);
        PluginEntry entry = index == Activity.NOBODY ? null : plugins.get(index);
        return entry == null || entry.relinker == null ? classFile : entry.relinker.process(path, classFile);
    }

    public void enable(PluginLoadOrder stage) {
        for (PluginEntry entry : plugins) {
            if (entry.state == PluginEntry.State.LOADED && entry.meta.getLoadOrder() == stage) {
                enable(entry);
            }
        }
    }

    void enable(Plugin plugin) {
        PluginEntry entry = entryOf(plugin);
        if (entry == null) {
            throw new IllegalArgumentException(plugin.getName() + " was not loaded by this server");
        }
        enable(entry);
    }

    private void enable(PluginEntry entry) {
        JavaPlugin plugin = entry.plugin;
        if (plugin.isEnabled()) {
            return;
        }
        Thread thread = Thread.currentThread();
        ClassLoader contextLoader = thread.getContextClassLoader();
        activity.enter(entry.index, Ledger.LIFE);
        try {
            addPermissions(entry);
            if (entry.paper() == null) {
                Bukkit.getCommandMap().registerAll(entry.name().toLowerCase(Locale.ROOT),
                        PluginCommandYamlParser.parse(plugin));
            }
            plugin.getLogger().info("Enabling " + entry.meta.getDisplayName());
            plugin.setEnabled(true);
        } catch (Throwable e) {
            disable(entry);
            fail(entry, "Error occurred while enabling", e);
            return;
        } finally {
            activity.leave();
            thread.setContextClassLoader(contextLoader);
        }
        if (plugin.isEnabled()) {
            entry.state = PluginEntry.State.ENABLED;
            Bukkit.getPluginManager().callEvent(new PluginEnableEvent(plugin));
        }
        if (commandsCollected) {
            collectCommands(ReloadableRegistrarEvent.Cause.RELOAD);
        }
    }

    private void addPermissions(PluginEntry entry) {
        List<Permission> added = new ArrayList<>();
        Set<String> names = new HashSet<>();
        for (Permission permission : entry.meta.getPermissions()) {
            String name = permission.getName().toLowerCase(Locale.ROOT);
            if (Bukkit.getPluginManager().getPermission(name) != null || !names.add(name)) {
                logger.warning(entry.name() + " tried to register the permission " + name + ", but it exists already");
            } else {
                added.add(permission);
            }
        }
        if (!added.isEmpty()) {
            Bukkit.getPluginManager().addPermissions(added);
        }
    }

    /** Asks plugins for their Brigadier commands. From now on a plugin that is enabled later is asked at once. */
    public void collectCommands(ReloadableRegistrarEvent.Cause cause) {
        commandsCollected = true;
        ((HostServer) Bukkit.getServer()).commands().collectPluginCommands(cause);
    }

    void disable(Plugin plugin) {
        PluginEntry entry = entryOf(plugin);
        if (entry != null) {
            disable(entry);
        }
    }

    public void disableAll() {
        for (PluginEntry entry : plugins.reversed()) {
            if (entry.plugin != null) {
                disable(entry);
            }
        }
    }

    private void disable(PluginEntry entry) {
        JavaPlugin plugin = entry.plugin;
        if (!plugin.isEnabled()) {
            return;
        }
        plugin.getLogger().info("Disabling " + entry.meta.getDisplayName());
        activity.enter(entry.index, Ledger.LIFE);
        try {
            step(entry, "telling others about", () ->
                    Bukkit.getPluginManager().callEvent(new PluginDisableEvent(plugin)));
            step(entry, "disabling", () -> plugin.setEnabled(false));
        } finally {
            activity.leave();
        }
        entry.state = PluginEntry.State.DISABLED;
        step(entry, "cancelling the tasks of", () -> Bukkit.getScheduler().cancelTasks(plugin));
        step(entry, "cancelling the global tasks of", () -> Bukkit.getGlobalRegionScheduler().cancelTasks(plugin));
        step(entry, "cancelling the async tasks of", () -> Bukkit.getAsyncScheduler().cancelTasks(plugin));
        step(entry, "removing the services of", () -> Bukkit.getServicesManager().unregisterAll(plugin));
        step(entry, "removing the listeners of", () -> HandlerList.unregisterAll(plugin));
        step(entry, "removing the channels of", () -> {
            Bukkit.getMessenger().unregisterIncomingPluginChannel(plugin);
            Bukkit.getMessenger().unregisterOutgoingPluginChannel(plugin);
        });
        step(entry, "removing the lifecycle handlers of", () -> {
            if (LifecycleTypes.unregister(entry.meta) && commandsCollected && !Bukkit.isStopping()) {
                collectCommands(ReloadableRegistrarEvent.Cause.RELOAD);
            }
        });
        if (!Bukkit.isStopping()) { // threads of its libraries may go on until the process ends
            step(entry, "closing the class loader of", () -> ClassLoaders.close(entry.meta));
        }
    }

    @FunctionalInterface
    private interface Step {
        void run() throws IOException;
    }

    private void step(PluginEntry entry, String what, Step action) {
        try {
            action.run();
        } catch (Throwable e) {
            logger.log(Level.SEVERE, "Error occurred while " + what + " " + entry.meta.getDisplayName(), e);
        }
    }

    private static PluginEntry read(Path file) throws InvalidPluginException {
        try {
            return PluginFolder.read(file);
        } catch (IOException | InvalidDescriptionException e) {
            throw new InvalidPluginException(e);
        }
    }

    /** Loads a jar while the server runs, for plugin managers. The caller enables it. */
    Plugin loadLate(Path file) throws InvalidPluginException {
        PluginEntry entry = read(file);
        String reason = new InternalsList().lateRefusal(entry.name());
        if (reason != null) {
            throw new InvalidPluginException(entry.name() + ' ' + entry.meta.getVersion() + " is not loaded: it " + reason);
        }
        PluginEntry earlier = plugins.stream().filter(known -> known.name().equals(entry.name())).findAny().orElse(null);
        if (earlier != null && earlier.state == PluginEntry.State.ENABLED) {
            throw new InvalidPluginException(entry.name() + " is enabled already");
        }
        if (earlier != null && earlier.plugin != null) {
            shown.remove(earlier.plugin);
        }
        entry.index = earlier == null ? plugins.size() : earlier.index;
        List<PluginEntry> changed = new ArrayList<>(plugins);
        if (earlier == null) {
            changed.add(entry);
        } else {
            changed.set(earlier.index, entry);
        }
        plugins = List.copyOf(changed);
        entry.relinker = relinker(entry);
        reportLinks(entry);
        if (entry.paper() != null) {
            try {
                bootstrap(entry, entry.paper());
            } catch (Exception e) {
                entry.state = PluginEntry.State.FAILED;
                throw new InvalidPluginException(e);
            }
        }
        construct(entry);
        if (entry.state == PluginEntry.State.LOADED) {
            onLoad(entry);
        }
        if (entry.state != PluginEntry.State.LOADED) {
            throw new InvalidPluginException(entry.name() + " could not be loaded, see the log");
        }
        return entry.plugin;
    }

    /** Plugins that a plugin manager has removed are not found. */
    private PluginEntry find(String name) {
        PluginEntry provider = null;
        for (PluginEntry entry : plugins) {
            if (!entry.answersTo(name) || entry.plugin != null && !shown.contains(entry.plugin)) {
                continue;
            }
            if (entry.name().equals(name)) {
                return entry;
            }
            provider = provider == null ? entry : provider;
        }
        return provider;
    }

    private PluginEntry entryOf(Plugin plugin) {
        for (PluginEntry entry : plugins) {
            if (entry.plugin == plugin) {
                return entry;
            }
        }
        return null;
    }

    int indexOf(PluginMeta plugin) {
        for (PluginEntry entry : plugins) {
            if (entry.meta == plugin) {
                return entry.index;
            }
        }
        return Activity.NOBODY;
    }

    int indexOf(Plugin plugin) {
        PluginEntry entry = plugin == null ? null : entryOf(plugin);
        return entry == null ? Activity.NOBODY : entry.index;
    }

    Plugin plugin(String name) {
        PluginEntry entry = find(name.replace(' ', '_'));
        return entry == null ? null : entry.plugin;
    }

    Plugin[] plugins() {
        return plugins.stream().filter(entry -> entry.plugin != null && shown.lists(entry.plugin))
                .map(entry -> entry.plugin).toArray(Plugin[]::new);
    }

    @Override
    public boolean hasDependency(String name) {
        return find(name) != null;
    }

    @Override
    public boolean isTransitiveDependency(PluginMeta plugin, PluginMeta dependency) {
        return dependsOn(plugin, dependency);
    }

    /** Whether the plugin names the other one, directly or through others, as a hard or soft dependency. */
    boolean dependsOn(PluginMeta plugin, PluginMeta dependency) {
        return dependsOn(plugin, dependency, new HashSet<>());
    }

    /** Whether the plugin is one of these, or one that these name, directly or through others. */
    boolean leadsTo(List<String> names, PluginMeta plugin) {
        return anyLeadsTo(names, plugin, new HashSet<>());
    }

    private boolean dependsOn(PluginMeta plugin, PluginMeta dependency, Set<String> seen) {
        return anyLeadsTo(plugin.getPluginDependencies(), dependency, seen)
                || anyLeadsTo(plugin.getPluginSoftDependencies(), dependency, seen);
    }

    private boolean anyLeadsTo(List<String> names, PluginMeta dependency, Set<String> seen) {
        for (String name : names) {
            if (name.equals(dependency.getName()) || dependency.getProvidedPlugins().contains(name)) {
                return true;
            }
            PluginEntry entry = find(name);
            if (entry != null && seen.add(name) && dependsOn(entry.meta, dependency, seen)) {
                return true;
            }
        }
        return false;
    }

    /** The plugin whose code is on the stack of a thread, or null. */
    private String ownerOf(StackTraceElement[] stack) {
        for (StackTraceElement frame : stack) {
            for (PluginEntry entry : plugins) {
                if (entry.plugin != null && frame.getClassLoaderName() != null
                        && frame.getClassLoaderName().equals(entry.plugin.getClass().getClassLoader().getName())) {
                    return entry.name();
                }
            }
        }
        return null;
    }

    /** The jar of a plugin, or null. */
    public Path fileOf(Plugin plugin) {
        PluginEntry entry = entryOf(plugin);
        return entry == null ? null : entry.file;
    }

    Logger logger() {
        return logger;
    }

    /** The name of the plugin with an index of Activity, or null for nobody. */
    public String nameOf(int index) {
        return index == Activity.NOBODY ? null : plugins.get(index).name();
    }

    /** Names the threads that plugins forgot to stop. Idle ones have no plugin code on their stack. */
    public void reportLeftoverThreads() {
        Map<String, Set<String>> threads = new TreeMap<>();
        Thread.getAllStackTraces().forEach((thread, stack) -> {
            if (thread != Thread.currentThread() && !thread.isDaemon() && !thread.getName().equals("DestroyJavaVM")) {
                String owner = ownerOf(stack);
                threads.computeIfAbsent(owner == null ? "A plugin" : owner, ignored -> new TreeSet<>())
                        .add(thread.getName());
            }
        });
        threads.forEach((owner, names) ->
                logger.warning(owner + " did not stop its threads: " + String.join(", ", names)));
    }

    /** The class of the event that a listener is registered for, which only listeners of the plugin manager know. */
    public static String eventOf(RegisteredListener listener) {
        return listener instanceof HostListener own ? own.event.getName() : "registered in another way";
    }

    /** Handlers registered through the plugin manager, slowest first. */
    public List<HandlerTiming> timings() {
        List<HandlerTiming> timings = new ArrayList<>();
        for (HandlerList list : HandlerList.getHandlerLists()) {
            for (RegisteredListener listener : list.getRegisteredListeners()) {
                if (listener instanceof HostListener own) {
                    timings.add(own.timing());
                }
            }
        }
        timings.sort((one, other) -> Long.compare(other.nanos(), one.nanos()));
        return timings;
    }
}
