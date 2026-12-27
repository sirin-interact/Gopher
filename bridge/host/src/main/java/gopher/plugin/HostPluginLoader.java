package gopher.plugin;

import java.io.File;
import java.util.Map;
import java.util.Set;
import java.util.regex.Pattern;
import org.bukkit.Bukkit;
import org.bukkit.event.Event;
import org.bukkit.event.Listener;
import org.bukkit.plugin.InvalidDescriptionException;
import org.bukkit.plugin.InvalidPluginException;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.PluginDescriptionFile;
import org.bukkit.plugin.PluginLoader;
import org.bukkit.plugin.RegisteredListener;
import org.bukkit.plugin.java.JavaPluginLoader;

/** What JavaPlugin#getPluginLoader returns. */
public abstract class HostPluginLoader implements PluginLoader {
    public static final String SERVICE = "org.bukkit.plugin.PluginLoader";
    private static final Pattern[] FILE_FILTERS = {Pattern.compile("\\.jar$")};

    @Override
    public Plugin loadPlugin(File file) throws InvalidPluginException {
        return PluginHost.current().loadLate(file.toPath());
    }

    @Override
    public PluginDescriptionFile getPluginDescription(File file) throws InvalidDescriptionException {
        return new JavaPluginLoader(Bukkit.getServer()).getPluginDescription(file);
    }

    @Override
    public Pattern[] getPluginFileFilters() {
        return FILE_FILTERS.clone();
    }

    @Override
    public Map<Class<? extends Event>, Set<RegisteredListener>> createRegisteredListeners(
            Listener listener, Plugin plugin) {
        return ListenerScanner.scan(listener, plugin, PluginHost.current().indexOf(plugin));
    }

    @Override
    public void enablePlugin(Plugin plugin) {
        PluginHost.current().enable(plugin);
    }

    @Override
    public void disablePlugin(Plugin plugin) {
        PluginHost.current().disable(plugin);
    }
}
