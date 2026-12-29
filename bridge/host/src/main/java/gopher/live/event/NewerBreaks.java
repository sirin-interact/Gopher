package gopher.live.event;

import gopher.gen.Events;
import gopher.gen.Unhanging;
import gopher.live.Enums;
import gopher.value.damage.DamageSources;
import io.papermc.paper.event.entity.EntityBreakByEntityEvent;
import io.papermc.paper.event.entity.EntityBreakEvent;
import org.bukkit.damage.DamageType;
import org.bukkit.entity.Entity;
import org.bukkit.event.Event;

/** What breaks cushions, in versions whose API has an event for it. */
final class NewerBreaks {
    private static final EntityBreakEvent.RemoveCause[] CAUSES = Enums.table(
            EntityBreakEvent.RemoveCause.class, Unhanging.values(), EntityBreakEvent.RemoveCause.DEFAULT);

    private NewerBreaks() {}

    static Class<? extends Event> type() {
        return EntityBreakEvent.class;
    }

    static void broken(Events.HangingBreak e, Entity by) {
        Entity cushion = Wire.entity(e.id(), Entity.class);
        EntityBreakEvent.RemoveCause cause = CAUSES[e.cause()];
        EventBridge.call(e, by == null ? new EntityBreakEvent(cushion, cause)
                : new EntityBreakByEntityEvent(cushion, by, DamageSources.of(DamageType.GENERIC, by, by, null), cause));
    }
}
