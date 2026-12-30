package gopher.plugin;

import gopher.relink.Relinker;
import io.papermc.paper.plugin.bootstrap.PluginBootstrap;
import io.papermc.paper.plugin.configuration.PluginMeta;
import java.nio.file.Path;
import java.util.concurrent.CompletableFuture;
import org.bukkit.plugin.java.JavaPlugin;

/** One plugin jar and how far it has come. */
final class PluginEntry {
    enum State { FOUND, LOADED, ENABLED, DISABLED, FAILED }

    final Path file;
    final PluginMeta meta;
    int index = Activity.NOBODY;
    State state = State.FOUND;
    Relinker relinker;
    BootstrapState bootstrapState;
    PluginBootstrap bootstrap;
    PaperPluginLoader paperLoader;
    JavaPlugin plugin;
    /** What the plugin.yml names, null when nobody has asked for it ahead of time. */
    CompletableFuture<ClassLoader> libraries;

    PluginEntry(Path file, PluginMeta meta) {
        this.file = file;
        this.meta = meta;
    }

    String name() {
        return meta.getName();
    }

    /** The descriptor of a paper-plugin.yml plugin, or null for the older kind. */
    PaperPluginMeta paper() {
        return meta instanceof PaperPluginMeta paper ? paper : null;
    }

    boolean answersTo(String name) {
        return meta.getName().equals(name) || meta.getProvidedPlugins().contains(name);
    }
}
