package gopher.plugin;

import gopher.boot.HostContext;
import io.papermc.paper.plugin.bootstrap.BootstrapContext;
import io.papermc.paper.plugin.configuration.PluginMeta;
import io.papermc.paper.plugin.lifecycle.event.LifecycleEventManager;
import java.nio.file.Path;
import net.kyori.adventure.text.logger.slf4j.ComponentLogger;

/** What a plugin's loader and bootstrapper get to know. */
public abstract class BootstrapState implements BootstrapContext {
    static final String CLASS_NAME = "gopher.impl.BootstrapState";

    private PluginMeta meta;
    private Path dataFolder;
    private Path file;
    private ComponentLogger logger;
    private LifecycleManager<BootstrapContext> lifecycle;
    private boolean open = true;

    static BootstrapState of(PluginMeta meta, Path dataFolder, Path file) {
        BootstrapState state = HostContext.current().synthesizer().create(CLASS_NAME);
        state.meta = meta;
        state.dataFolder = dataFolder;
        state.file = file;
        state.logger = ComponentLogger.logger(meta.getLoggerPrefix() == null ? meta.getName() : meta.getLoggerPrefix());
        state.lifecycle = new LifecycleManager<>(state, () -> state.open);
        return state;
    }

    void close() {
        open = false;
    }

    @Override
    public PluginMeta getConfiguration() {
        return meta;
    }

    @Override
    public PluginMeta getPluginMeta() {
        return meta;
    }

    @Override
    public Path getDataDirectory() {
        return dataFolder;
    }

    @Override
    public Path getPluginSource() {
        return file;
    }

    @Override
    public ComponentLogger getLogger() {
        return logger;
    }

    @Override
    public LifecycleEventManager<BootstrapContext> getLifecycleManager() {
        return lifecycle;
    }
}
