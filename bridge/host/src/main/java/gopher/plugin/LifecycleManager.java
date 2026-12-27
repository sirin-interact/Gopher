package gopher.plugin;

import io.papermc.paper.plugin.lifecycle.event.LifecycleEventManager;
import io.papermc.paper.plugin.lifecycle.event.LifecycleEventOwner;
import io.papermc.paper.plugin.lifecycle.event.handler.configuration.LifecycleEventHandlerConfiguration;
import java.util.function.BooleanSupplier;

/** Takes the lifecycle handlers of one plugin or bootstrapper. */
public final class LifecycleManager<O extends LifecycleEventOwner> implements LifecycleEventManager<O> {
    private final O owner;
    private final BooleanSupplier open;

    public LifecycleManager(O owner, BooleanSupplier open) {
        this.owner = owner;
        this.open = open;
    }

    @Override
    public void registerEventHandler(LifecycleEventHandlerConfiguration<? super O> configuration) {
        if (!open.getAsBoolean()) {
            throw new IllegalStateException("Lifecycle event handlers must be registered before the plugin is enabled");
        }
        LifecycleTypes.register(owner, configuration);
    }
}
