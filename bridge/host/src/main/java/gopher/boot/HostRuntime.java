package gopher.boot;

import gopher.boot.launch.ApiLoader;
import gopher.boot.log.ComponentLoggers;
import gopher.boot.log.Logging;
import gopher.boot.pack.Pack;
import gopher.boot.registry.RegistryCatalog;
import gopher.boot.registry.WarmUp;
import gopher.command.ClickCallbacks;
import gopher.command.CommandHub;
import gopher.command.CommandErrors;
import gopher.command.HostClasses;
import gopher.command.RemovableNodes;
import gopher.command.HostHelpMap;
import gopher.command.TextMessage;
import gopher.command.VanillaArguments;
import gopher.gen.Discovery;
import gopher.gen.PackInfo;
import gopher.nms.Internals;
import gopher.plugin.ClassLoaders;
import gopher.plugin.HostPluginLoader;
import gopher.plugin.HostPluginManager;
import gopher.plugin.LifecycleTypes;
import gopher.plugin.PluginHost;
import gopher.relink.RemovedMembers;
import gopher.synth.ClassSpec;
import gopher.synth.Missing;
import gopher.synth.Synthesizer;
import io.papermc.paper.ServerBuildInfo;
import io.papermc.paper.plugin.lifecycle.event.registrar.ReloadableRegistrarEvent;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.ServiceLoader;
import java.util.logging.Logger;
import org.bukkit.Bukkit;
import org.bukkit.command.ConsoleCommandSender;
import org.bukkit.command.SimpleCommandMap;
import org.bukkit.event.server.ServerLoadEvent;
import org.bukkit.permissions.PermissibleBase;
import org.bukkit.plugin.PluginLoadOrder;
import org.bukkit.util.permissions.DefaultPermissions;

/** The life of the plugin host, in the order in which the core asks for its steps. All of it runs on the server thread. */
public final class HostRuntime {
    static final String UNSAFE_CLASS = "gopher.impl.HostUnsafe";
    static final String PLUGIN_MANAGER_CLASS = "gopher.impl.HostPluginManager";
    static final String HELP_MAP_CLASS = "gopher.impl.HostHelpMap";
    static final String CONSOLE_CLASS = "org.bukkit.craftbukkit.command.CraftConsoleCommandSender";
    private static final String STRICT = "compat.missing";
    private static final int LOOK_TICKS = 20;

    private final ApiLoader loader;
    private final List<HostModule> modules = new ArrayList<>();
    private HostContext context;
    private HostServer server;
    private PluginHost plugins;

    public HostRuntime(ApiLoader loader) {
        this.loader = loader;
        RemovableNodes.install(loader);
        ServiceLoader.load(HostModule.class, loader).forEach(modules::add);
    }

    /**
     * Builds the server object, initialises every API constant and lets plugins bootstrap. No other thread may run
     * code of the API or of plugins before this returns.
     */
    public void boot(byte[] pack, Path serverFolder, Path pluginFolder, String version) {
        context = new HostContext(loader, Pack.parse(pack), serverFolder, pluginFolder);
        if (!context.version().minecraft().equals(version)) {
            throw new IllegalStateException("The server runs Minecraft " + version + ", but the plugin API is for "
                    + context.version().minecraft());
        }
        Logger logger = context.logger();
        Missing.configure(logger::warning, "throw".equals(System.getProperty(STRICT)));
        registerProviders();
        modules.forEach(module -> module.install(context));
        context.publishProviders();
        registerClasses();
        Markers.install(loader);

        server = context.synthesizer().create(HostServer.CLASS_NAME);
        server.prepare(context);
        Bukkit.setServer(server);
        plugins = new PluginHost(context);
        server.createManagers(plugins);
        WarmUp.run(context);
        modules.forEach(module -> module.started(server));

        plugins.discover();
        plugins.link();
        plugins.bootstrap();
    }

    private void registerProviders() {
        context.provider(ServerBuildInfo.class.getName(), BuildInfo.class.getName());
        context.provider(ApiBridge.SERVICE, ApiBridge.class.getName());
        context.provider(BedProblems.SERVICE, BedProblems.class.getName());
        context.provider(FeatureFlags.SERVICE, FeatureFlags.class.getName());
        context.provider(RegistryCatalog.SERVICE, RegistryCatalog.class.getName());
        context.loader().service(ClassLoaders.SERVICE, ClassLoaders.class.getName());
        context.provider(HostPluginLoader.SERVICE, HostPluginLoader.class.getName());
        context.provider(LifecycleTypes.SERVICE, LifecycleTypes.class.getName());
        context.provider(LifecycleTypes.Registries.SERVICE, LifecycleTypes.Registries.class.getName());
        context.provider(TextMessage.Serializer.SERVICE, TextMessage.Serializer.class.getName());
        context.provider(VanillaArguments.SERVICE, VanillaArguments.class.getName());
        context.provider(ClickCallbacks.SERVICE, ClickCallbacks.class.getName());
        context.provider(ComponentLoggers.SERVICE, ComponentLoggers.class.getName());
    }

    private void registerClasses() {
        Synthesizer synthesizer = context.synthesizer();
        RegistryCatalog.install(context);
        HostClasses.install(synthesizer);
        CommandErrors.install();
        PluginHost.install(synthesizer);
        RemovedMembers.install(synthesizer);
        synthesizer.register(ClassSpec.named(HostServer.CLASS_NAME).extending(context.serverBase())
                .field(HostServer.COMMAND_MAP_FIELD, SimpleCommandMap.class.getName())
                .traits(HostServer.Traits.class.getName()));
        synthesizer.register(ClassSpec.named(UNSAFE_CLASS).extending(context.unsafeBase())
                .fallbacks(context.movedMethods()));
        synthesizer.register(ClassSpec.named(PLUGIN_MANAGER_CLASS).extending(HostPluginManager.class.getName()));
        synthesizer.register(ClassSpec.named(HELP_MAP_CLASS).extending(HostHelpMap.class.getName()));
        synthesizer.register(ClassSpec.named(HostSender.CLASS_NAME).extending(HostSender.class.getName())
                .traits(HostSettings.CONSOLE_MAY_ALL ? new String[] {AllowedTraits.class.getName()} : new String[0])
                .field(HostSender.PERMISSION_FIELD, PermissibleBase.class.getName()).open());
        synthesizer.register(ClassSpec.named(CONSOLE_CLASS).extending(HostSender.CLASS_NAME)
                .implementing(ConsoleCommandSender.class.getName()).traits(ConsoleTraits.class.getName()));
    }

    /** Asks bootstrappers which datapacks their plugins bring along. */
    public Discovery discover(List<PackInfo> known) {
        return plugins.changes().discover(known);
    }

    /** Lets bootstrappers change registries and tags. The answer has the files that are different then. */
    public byte[] compose(byte[] files, boolean again) {
        return plugins.changes().compose(files, again);
    }

    /** Creates all plugins and runs onLoad. The result lists them in the order of their indexes. */
    public List<String> load() {
        modules.forEach(HostModule::begun);
        Internals.serverStarted(server);
        Internals.await(server);
        List<String> names = plugins.load();
        Logging.look();
        return names;
    }

    /** Runs onEnable. Worlds have to be registered between the two stages, never before the first. */
    public void enable(boolean postWorld) {
        enableStage(postWorld);
        Logging.look();
    }

    private void enableStage(boolean postWorld) {
        if (!postWorld) {
            if (HostSettings.PERMISSIONS_FIRST) {
                plugins.permissionFile().reload();
            }
            plugins.enable(PluginLoadOrder.STARTUP);
            return;
        }
        plugins.enable(PluginLoadOrder.POSTWORLD);
        DefaultPermissions.registerCorePermissions();
        if (!HostSettings.PERMISSIONS_FIRST) {
            plugins.permissionFile().reload();
        }
        plugins.collectCommands(ReloadableRegistrarEvent.Cause.INITIAL);
        commands().finish();
        Bukkit.getPluginManager().callEvent(new ServerLoadEvent(ServerLoadEvent.LoadType.STARTUP));
    }

    public void heartbeat(long tick) {
        server.tick(tick);
        for (HostModule module : modules) {
            module.heartbeat(tick);
        }
        Internals.heartbeat();
        commands().heartbeat();
        plugins.heartbeat();
        if (tick % LOOK_TICKS == 0) {
            Logging.look();
        }
    }

    /** Disables all plugins and stops our own threads. Names the plugins whose threads go on. */
    public void disable() {
        server.stopping();
        plugins.disableAll();
        modules.forEach(HostModule::stopped);
        plugins.reportLeftoverThreads();
    }

    public List<HostModule> modules() {
        return modules;
    }

    public HostServer server() {
        return server;
    }

    public PluginHost plugins() {
        return plugins;
    }

    public CommandHub commands() {
        return server.commands();
    }
}
