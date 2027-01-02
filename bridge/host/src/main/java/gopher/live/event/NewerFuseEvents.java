package gopher.live.event;

import gopher.gen.Events;
import io.papermc.paper.event.entity.EntityIgniteEvent;
import org.bukkit.entity.Entity;

/** The event about everything else than creepers that has a fuse, which older versions do not have. */
final class NewerFuseEvents {
    private NewerFuseEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.FuseLit.NUMBER, NewerFuseEvents::lit, EntityIgniteEvent.class);
    }

    private static void lit(Events.FuseLit e) {
        EntityIgniteEvent event = new EntityIgniteEvent(Wire.entity(e.id(), Entity.class), e.fuse());
        if (EventBridge.call(e, event) && event.getFuseTime() != e.fuse()) {
            e.fuse(event.getFuseTime());
        }
    }
}
