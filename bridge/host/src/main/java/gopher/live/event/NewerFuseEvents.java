package gopher.live.event;

import com.destroystokyo.paper.event.entity.CreeperIgniteEvent;
import gopher.gen.Events;
import gopher.live.entity.HostEntity;
import io.papermc.paper.event.entity.EntityIgniteEvent;

/** Everything else than creepers that has a fuse, which older versions have no event for. */
final class NewerFuseEvents {
    private static final String FUSE = "fuse";

    private NewerFuseEvents() {}

    /** The core asks about them like about creepers, which have an event of their own. */
    static void register(EventBridge bridge) {
        bridge.on(Events.CreeperLit.NUMBER, MobEvents::lit, CreeperIgniteEvent.class, EntityIgniteEvent.class);
    }

    static void lit(Events.CreeperLit e) {
        HostEntity entity = Wire.entity(e.id(), HostEntity.class);
        int fuse = entity.integer(FUSE, 0);
        EntityIgniteEvent event = new EntityIgniteEvent(entity, fuse);
        if (EventBridge.call(e, event) && event.getFuseTime() != fuse) {
            entity.field(FUSE, event.getFuseTime());
        }
    }
}
