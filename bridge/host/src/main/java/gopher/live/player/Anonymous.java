package gopher.live.player;

import gopher.boot.HostContext;
import org.bukkit.plugin.Plugin;

/** Stands for the caller of old methods that do not ask which plugin calls. */
final class Anonymous {
    static final Plugin PLUGIN = HostContext.current().synthesizer().create(Plugin.class.getName(), null);

    private Anonymous() {}
}
