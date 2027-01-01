package paper;

import com.mojang.brigadier.arguments.StringArgumentType;
import com.mojang.brigadier.tree.CommandNode;
import io.papermc.paper.command.brigadier.Commands;
import io.papermc.paper.event.server.ServerResourcesReloadedEvent;
import io.papermc.paper.plugin.lifecycle.event.types.LifecycleEvents;
import io.papermc.paper.plugin.provider.classloader.ConfiguredPluginClassLoader;
import io.papermc.paper.plugin.provider.classloader.PaperClassLoaderStorage;
import io.papermc.paper.plugin.provider.classloader.PluginClassLoaderGroup;
import java.lang.reflect.Field;
import java.net.URLClassLoader;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import org.bukkit.Bukkit;
import org.bukkit.command.Command;
import org.bukkit.command.PluginIdentifiableCommand;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.plugin.java.JavaPlugin;
import plain.PlainPlugin;

/** A plugin with a paper-plugin.yml. */
public final class PaperPlugin extends JavaPlugin implements Listener {
    private final String origin;
    private boolean learned;

    public PaperPlugin(String origin) {
        this.origin = origin;
    }

    /** Command libraries do this for commands that come while the server runs, and for those that go. */
    private void registerNow(Commands commands) {
        try {
            Field closed = commands.getClass().getDeclaredField("invalid");
            closed.setAccessible(true);
            boolean before = closed.getBoolean(commands);
            closed.setBoolean(commands, false);
            commands.register(getPluginMeta(), Commands.literal("fresh").executes(context -> {
                getLogger().info("CHECK fresh=run");
                return 1;
            }).build(), null, List.of());
            CommandNode.class.getMethod("removeCommand", String.class).invoke(commands.getDispatcher().getRoot(), "basic");
            closed.setBoolean(commands, before);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    /** Plugins look for these behind the API. */
    private void lookBehind(Commands commands) {
        ConfiguredPluginClassLoader own = (ConfiguredPluginClassLoader) getClass().getClassLoader();
        PaperClassLoaderStorage storage = PaperClassLoaderStorage.instance();
        try {
            Field libraries = Class.forName("io.papermc.paper.plugin.entrypoint.classloader.PaperPluginClassLoader")
                    .getDeclaredField("libraryLoader");
            libraries.setAccessible(true);
            PluginClassLoaderGroup all = (PluginClassLoaderGroup) storage.getClass().getDeclaredMethod("getGlobalGroup")
                    .invoke(storage);
            Field sameLibraries = own.getClass().getDeclaredField("libraryLoader");
            sameLibraries.setAccessible(true);
            getLogger().info("CHECK behind=" + (libraries.get(own) instanceof URLClassLoader) + " "
                    + (sameLibraries.get(own) == libraries.get(own)) + " "
                    + all.getClassByName("plain.PlainPlugin", false, own).getSimpleName() + " "
                    + Class.forName("io.papermc.paper.util.MappingEnvironment").getMethod("reobf").invoke(null) + " "
                    + (Class.forName("io.papermc.paper.command.brigadier.ApiMirrorRootNode").getMethod("getDispatcher")
                            .invoke(commands.getDispatcher().getRoot()) == commands.getDispatcher()));
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    /** What another plugin gets when it asks this one for a class. */
    private String lent(String name) {
        try {
            return ((ConfiguredPluginClassLoader) getClass().getClassLoader()).loadClass(name, false, false, true).getSimpleName();
        } catch (ClassNotFoundException e) {
            return "nothing";
        }
    }

    @Override
    public void onEnable() {
        getLogger().info("CHECK origin=" + origin);
        PaperPlugin twin = new PaperPlugin("twin");
        getLogger().info("CHECK twin=" + twin.getName() + " " + twin.isEnabled() + " " + (getPlugin(PaperPlugin.class) == twin)
                + " " + (getServer().getPluginManager().getPlugin(getName()) == this));
        getLogger().info("CHECK joined=" + PlainPlugin.shared());
        try {
            getLogger().info("CHECK reached=" + Class.forName("patient.PatientPlugin", false, getClass().getClassLoader()).getName());
        } catch (ClassNotFoundException e) {
            getLogger().info("CHECK reached=nothing");
        }
        getLogger().info("CHECK loader=" + getClass().getClassLoader());
        getLogger().info("CHECK lent=" + lent(PaperPlugin.class.getName()) + " " + lent(Bukkit.class.getName()));
        registerCommand("basic", "A basic command", List.of("simple"),
                (source, arguments) -> source.getSender().sendRichMessage("<green>CHECK basic=" + List.of(arguments)));
        getLifecycleManager().registerEventHandler(LifecycleEvents.COMMANDS, event ->
                event.registrar().register(Commands.literal("undecided")
                        .then(Commands.argument("what", StringArgumentType.word())
                                .suggests((context, builder) -> new CompletableFuture<>())
                                .executes(context -> 1))
                        .build()));
        getLifecycleManager().registerEventHandler(LifecycleEvents.COMMANDS, event ->
                event.registrar().register(Commands.literal("fragile").requires(source -> {
                    throw new NoClassDefFoundError("gone/Away");
                }).build()));
        getServer().getPluginManager().registerEvents(this, this);
        registerCommand("learn", "Adds or removes a command", (source, arguments) -> {
            learned = !learned;
            Bukkit.reloadData();
        });
        getLifecycleManager().registerEventHandler(LifecycleEvents.COMMANDS, event -> {
            if (learned) {
                event.registrar().register(Commands.literal("seed").executes(context -> {
                    context.getSource().getSender().sendRichMessage("CHECK learned=" + event.cause());
                    return 1;
                }).build());
            }
        });
        getLifecycleManager().registerEventHandler(LifecycleEvents.COMMANDS, event -> {
            Commands commands = event.registrar();
            commands.getDispatcher().getRoot().addChild(Commands.literal("stray").executes(context -> 1).build());
            commands.register(Commands.literal("later").executes(context -> {
                Map<String, Command> known = Bukkit.getCommandMap().getKnownCommands();
                getLogger().info("CHECK owners=" + known.containsKey("stray") + " " + ((PluginIdentifiableCommand) known.get("later")).getPlugin()
                        .getName() + " " + known.values().stream().anyMatch(
                                command -> command instanceof PluginIdentifiableCommand owned && owned.getPlugin() == null));
                lookBehind(commands);
                registerNow(commands);
                return 1;
            }).build());
        });
        try {
            getCommand("anything");
        } catch (UnsupportedOperationException e) {
            getLogger().info("CHECK getCommand=rejected");
        }
    }

    @EventHandler
    public void onReload(ServerResourcesReloadedEvent event) {
        getLogger().info("CHECK reloaded=" + event.getCause());
    }
}
