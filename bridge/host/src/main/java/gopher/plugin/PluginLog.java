package gopher.plugin;

import java.util.logging.Level;
import org.bukkit.Bukkit;
import org.bukkit.plugin.Plugin;

/** Tells under the name of a plugin what went wrong in it. */
public final class PluginLog {
    private PluginLog() {}

    /** Plugins may put handlers of their own on their logger. When those fail as well, nobody else has to suffer. */
    public static void failure(Plugin plugin, Level level, String message, Throwable failure) {
        try {
            plugin.getLogger().log(level, message, failure);
        } catch (Throwable e) {
            Bukkit.getLogger().log(level, message, failure);
            Bukkit.getLogger().log(Level.WARNING, plugin.getName() + " fails to log that", e);
        }
    }
}
