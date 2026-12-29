package gopher.live.event;

import gopher.gen.Events;
import gopher.live.player.HostPlayer;
import io.papermc.paper.event.entity.EntityAttemptSmashAttackEvent;
import io.papermc.paper.event.entity.EntityAttemptSpinAttackEvent;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Fish;
import org.bukkit.entity.LivingEntity;
import org.bukkit.event.player.PlayerBucketEntityEvent;
import org.bukkit.event.player.PlayerBucketFishEvent;
import org.bukkit.event.player.PlayerRiptideEvent;
import org.bukkit.util.Vector;

/** What buckets, maces and tridents do. */
final class ItemEvents {
    private ItemEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.BucketEntity.NUMBER, ItemEvents::caught, PlayerBucketEntityEvent.class, PlayerBucketFishEvent.class);
        bridge.on(Events.SmashAttack.NUMBER, ItemEvents::smashed, EntityAttemptSmashAttackEvent.class);
        bridge.on(Events.SpinAttack.NUMBER, ItemEvents::spun, EntityAttemptSpinAttackEvent.class);
        bridge.on(Events.Riptide.NUMBER, ItemEvents::whirled, PlayerRiptideEvent.class);
    }

    @SuppressWarnings("deprecation")
    private static void caught(Events.BucketEntity e) {
        HostPlayer player = Wire.player(e.p());
        Entity entity = Wire.entity(e.id());
        if (entity == null) {
            return;
        }
        EventBridge.call(e, entity instanceof Fish fish
                ? new PlayerBucketFishEvent(player, fish, Wire.item(e.it()), Wire.item(e.made()), Wire.hand(e.hand()))
                : new PlayerBucketEntityEvent(player, entity, Wire.item(e.it()), Wire.item(e.made()), Wire.hand(e.hand())));
    }

    private static void smashed(Events.SmashAttack e) {
        if (!(Wire.entity(e.id()) instanceof LivingEntity by) || !(Wire.entity(e.target()) instanceof LivingEntity target)) {
            return;
        }
        EntityAttemptSmashAttackEvent event = new EntityAttemptSmashAttackEvent(by, target, Wire.item(e.it()), e.usual());
        EventBridge.call(e, event);
        e.result(Wire.number(event.getResult()));
    }

    private static void spun(Events.SpinAttack e) {
        if (Wire.entity(e.id()) instanceof LivingEntity by && Wire.entity(e.target()) instanceof LivingEntity target) {
            EventBridge.call(e, new EntityAttemptSpinAttackEvent(by, target));
        }
    }

    private static void whirled(Events.Riptide e) {
        EventBridge.call(e, new PlayerRiptideEvent(Wire.player(e.p()), Wire.item(e.it()), new Vector(e.v().x(), e.v().y(), e.v().z())));
    }
}
