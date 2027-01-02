package plain;

import io.papermc.paper.text.PaperComponents;
import java.io.IOException;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import org.bukkit.Bukkit;
import org.bukkit.UnsafeValues;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.event.server.PluginEnableEvent;
import org.bukkit.event.server.ServerLoadEvent;
import org.bukkit.generator.structure.StructureType;
import org.bukkit.map.MapCursor;
import org.bukkit.plugin.java.JavaPlugin;

/** An ordinary plugin with a plugin.yml. */
public final class PlainPlugin extends JavaPlugin implements Listener {
    private int ticks;

    /** Called by a plugin that joins our class path. */
    public static String shared() {
        return "a class of PlainPlugin";
    }

    @Override
    public void onLoad() {
        getLogger().info("CHECK worlds before load=" + Bukkit.getWorlds().size());
    }

    @Override
    public void onEnable() {
        getConfig().addDefault("section.value", 3);
        getConfig().options().copyDefaults(true);
        saveConfig();
        reloadConfig();
        getLogger().info("CHECK config=" + getConfig().getInt("section.value"));
        getServer().getPluginManager().registerEvents(this, this);
        getServer().getPluginManager().registerEvents(new Failing(), this);
        Bukkit.getScheduler().runTaskTimer(this, () -> ticks++, 1, 1);
        Bukkit.getServicesManager().register(Runnable.class, () -> { }, this, org.bukkit.plugin.ServicePriority.Normal);
        getLogger().info("CHECK warnings=" + Bukkit.getWarningState());
        getLogger().info("CHECK package=" + Bukkit.getServer().getClass().getPackage().getName());
        getLogger().info("CHECK provider=" + JavaPlugin.getProvidingPlugin(PlainPlugin.class).getName());
        getLogger().info("CHECK commandMap=" + commandMapField());
        getLogger().info("CHECK map=" + treasureMap());
        getLogger().info("CHECK resolved=" + resolved());
        getLogger().info("CHECK broken serializers=" + brokenSerializers());
    }

    /** The host does not have this method yet. */
    private static String treasureMap() {
        try {
            return "a map " + Bukkit.getServer().createExplorerMap(null, null, (StructureType) null, (MapCursor.Type) null, 1, false);
        } catch (UnsupportedOperationException e) {
            return "refused";
        }
    }

    private static List<String> brokenSerializers() {
        List<String> broken = new ArrayList<>();
        for (Method method : UnsafeValues.class.getMethods()) {
            if (method.getName().endsWith("Serializer") && method.getParameterCount() == 0) {
                try {
                    method.invoke(Bukkit.getUnsafe());
                } catch (ReflectiveOperationException e) {
                    broken.add(method.getName());
                }
            }
        }
        return broken;
    }

    private static String resolved() {
        try {
            return PlainTextComponentSerializer.plainText().serialize(PaperComponents.resolveWithContext(
                    Component.text("kept"), Bukkit.getConsoleSender(), null));
        } catch (IOException e) {
            return e.toString();
        }
    }

    private static String commandMapField() {
        try {
            Class<?> server = Bukkit.getServer().getClass();
            Field field = server.getDeclaredField("commandMap");
            field.setAccessible(true);
            Object map = field.get(Bukkit.getServer());
            boolean same = map == server.getDeclaredMethod("getCommandMap").invoke(Bukkit.getServer());
            Field known = map.getClass().getSuperclass().getDeclaredField("knownCommands");
            known.setAccessible(true);
            return map.getClass().getSimpleName() + " " + (same && ((Map<?, ?>) known.get(map)).containsKey("plugins"));
        } catch (ReflectiveOperationException e) {
            return e.toString();
        }
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        sender.sendMessage("CHECK command=" + label + " " + List.of(arguments) + " ticked " + (ticks > 0));
        return true;
    }

    @EventHandler(priority = EventPriority.MONITOR)
    public void onServerLoad(ServerLoadEvent event) {
        getLogger().info("CHECK event=" + event.getEventName() + " " + event.getType());
    }

    @EventHandler
    public void onEnable(PluginEnableEvent event) {
        getLogger().info("CHECK enabled=" + event.getPlugin().getName());
    }

    @Override
    public void onDisable() {
        getLogger().info("CHECK stopping=" + Bukkit.isStopping());
    }

    /** Its exception must not keep other handlers from running. */
    public static final class Failing implements Listener {
        @EventHandler(priority = EventPriority.LOWEST)
        public void onJoin(PlayerJoinEvent event) {
            throw new IllegalStateException("a handler of PlainPlugin fails on purpose");
        }
    }
}
