package gopher.live.event;

import com.destroystokyo.paper.event.entity.EntityZapEvent;
import gopher.gen.Events;
import gopher.live.Registries;
import gopher.nms.Internals;
import org.bukkit.GameEvent;
import org.bukkit.entity.Creeper;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LightningStrike;
import org.bukkit.entity.Pig;
import org.bukkit.entity.PigZombie;
import org.bukkit.event.block.BlockReceiveGameEvent;
import org.bukkit.event.block.SculkBloomEvent;
import org.bukkit.event.entity.CreeperPowerEvent;
import org.bukkit.event.entity.PigZapEvent;
import org.bukkit.event.world.GenericGameEvent;

/** What sculk hears, and what lightning does. */
final class NoiseEvents {
    private NoiseEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.EntityZap.NUMBER, NoiseEvents::zapped, CreeperPowerEvent.class, EntityZapEvent.class, PigZapEvent.class);
        bridge.on(Events.GameNoise.NUMBER, NoiseEvents::made, GenericGameEvent.class);
        bridge.on(Events.BlockHears.NUMBER, NoiseEvents::heard, BlockReceiveGameEvent.class);
        bridge.on(Events.SculkBloom.NUMBER, NoiseEvents::bloomed, SculkBloomEvent.class);
    }

    private static void zapped(Events.EntityZap e) {
        LightningStrike bolt = Wire.entity(e.bolt(), LightningStrike.class);
        Entity entity = Wire.entity(e.id(), Entity.class);
        EventBridge.call(e, switch (entity) {
            case Creeper creeper -> new CreeperPowerEvent(creeper, bolt, CreeperPowerEvent.PowerCause.LIGHTNING);
            case Pig pig -> new PigZapEvent(pig, bolt, Wire.entity(e.into(), PigZombie.class));
            default -> new EntityZapEvent(entity, bolt, Wire.entity(e.into(), Entity.class));
        });
    }

    private static void made(Events.GameNoise e) {
        GameEvent what = Registries.GAME_EVENTS.get(e.what());
        if (what == null) {
            return;
        }
        Entity source = Wire.entity(e.by());
        Internals.forEvent(source);
        GenericGameEvent event = new GenericGameEvent(what, Wire.location(e.at()), source, e.radius(), false);
        EventBridge.call(e, event);
        if (event.getRadius() != e.radius()) {
            e.radius(event.getRadius());
        }
    }

    private static void heard(Events.BlockHears e) {
        GameEvent what = Registries.GAME_EVENTS.get(e.what());
        if (what != null) {
            EventBridge.call(e, new BlockReceiveGameEvent(what, Wire.block(e.w(), e.block()), Wire.entity(e.by())));
        }
    }

    private static void bloomed(Events.SculkBloom e) {
        SculkBloomEvent event = new SculkBloomEvent(Wire.block(e.w(), e.block()), e.charge());
        EventBridge.call(e, event);
        if (event.getCharge() != e.charge()) {
            e.charge(event.getCharge());
        }
    }
}
