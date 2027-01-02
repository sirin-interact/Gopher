package gopher.live.event;

import gopher.gen.Events;
import io.papermc.paper.event.entity.EntityLungeEvent;
import io.papermc.paper.event.player.PlayerToggleEntityAgeLockEvent;
import org.bukkit.entity.LivingEntity;

/** Events about mobs and spears that older versions do not have. */
final class NewerMobEvents {
    private NewerMobEvents() {}

    static void lunges(EventBridge bridge) {
        bridge.on(Events.Lunge.NUMBER, NewerMobEvents::lunged, EntityLungeEvent.class);
    }

    static void ageLocks(EventBridge bridge) {
        bridge.on(Events.AgeLock.NUMBER, NewerMobEvents::locked, PlayerToggleEntityAgeLockEvent.class);
    }

    private static void lunged(Events.Lunge e) {
        EntityLungeEvent event = new EntityLungeEvent(Wire.entity(e.id(), LivingEntity.class), e.power());
        if (EventBridge.call(e, event) && event.getLungePower() != e.power()) {
            e.power(event.getLungePower());
        }
    }

    private static void locked(Events.AgeLock e) {
        EventBridge.call(e, new PlayerToggleEntityAgeLockEvent(
                Wire.player(e.p()), Wire.entity(e.id(), LivingEntity.class), Wire.item(e.it()), Wire.hand(e.hand()), e.locks()));
    }
}
