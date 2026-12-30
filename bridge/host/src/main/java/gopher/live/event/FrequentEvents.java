package gopher.live.event;

import gopher.gen.Events;
import gopher.live.Registries;
import gopher.live.entity.Entities;
import io.papermc.paper.event.entity.EntityDamageItemEvent;
import io.papermc.paper.event.entity.EntityEffectTickEvent;
import io.papermc.paper.event.entity.WaterBottleSplashEvent;
import java.util.Collection;
import java.util.HashMap;
import java.util.LinkedHashSet;
import java.util.Map;
import java.util.Set;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.ThrownPotion;
import org.bukkit.event.entity.PotionSplashEvent;

/** Events that come often once somebody listens to them. */
final class FrequentEvents {
    private FrequentEvents() {}

    static void register(EventBridge bridge) {
        bridge.<Events.EffectWorks>on(Events.EffectWorks.NUMBER, e -> EventBridge.call(e, new EntityEffectTickEvent(
                Wire.entity(e.id(), LivingEntity.class), Registries.EFFECTS.get(e.effect()), e.level())), EntityEffectTickEvent.class);
        bridge.on(Events.ItemScuffs.NUMBER, FrequentEvents::scuffed, EntityDamageItemEvent.class);
        bridge.on(Events.WaterSplash.NUMBER, FrequentEvents::drenched, WaterBottleSplashEvent.class, PotionSplashEvent.class);
        if (EventBridge.exists("io.papermc.paper.event.entity.EntityLandEvent")) {
            NewerFrequentEvents.Falls.register(bridge);
        }
        if (EventBridge.exists("io.papermc.paper.event.entity.EntityCollideWithEntityEvent")) {
            NewerFrequentEvents.Clashes.register(bridge);
        }
        if (EventBridge.exists("io.papermc.paper.event.entity.EntityPotentSulfurLaunchEvent")) {
            NewerFrequentEvents.Geysers.register(bridge);
        }
        if (EventBridge.exists("io.papermc.paper.event.inventory.TradeResultUpdateEvent")) {
            NewerFrequentEvents.Quotes.register(bridge);
        }
    }

    private static void scuffed(Events.ItemScuffs e) {
        EntityDamageItemEvent event = new EntityDamageItemEvent(Wire.entity(e.id(), Entity.class), Wire.item(e.it()), e.points());
        if (EventBridge.call(e, event) && event.getDamage() != e.points()) {
            e.points(event.getDamage());
        }
    }

    /** Listeners for all potions hear of water, too. */
    private static void drenched(Events.WaterSplash e) {
        ThrownPotion bottle = Wire.entity(e.id(), ThrownPotion.class);
        Map<LivingEntity, Double> hurt = new HashMap<>();
        for (LivingEntity being : beings(e.hurts())) {
            hurt.put(being, 1.0);
        }
        Set<LivingEntity> wet = beings(e.wets());
        Set<LivingEntity> quenched = beings(e.quenches());
        WaterBottleSplashEvent event = new WaterBottleSplashEvent(bottle, Wire.entity(e.struck()),
                Wire.block(bottle, e.block()), Wire.face(e.face()), hurt, new LinkedHashSet<>(wet), new LinkedHashSet<>(quenched));
        if (!EventBridge.call(e, event)) {
            return;
        }
        if (!beings(e.hurts()).equals(Set.copyOf(event.getToDamage()))) {
            e.hurts(ids(event.getToDamage()));
        }
        if (!wet.equals(Set.copyOf(event.getToRehydrate()))) {
            e.wets(ids(event.getToRehydrate()));
        }
        if (!quenched.equals(Set.copyOf(event.getToExtinguish()))) {
            e.quenches(ids(event.getToExtinguish()));
        }
    }

    private static Set<LivingEntity> beings(int[] ids) {
        Set<LivingEntity> beings = new LinkedHashSet<>();
        for (int id : ids) {
            beings.add(Wire.entity(id, LivingEntity.class));
        }
        return beings;
    }

    private static int[] ids(Collection<LivingEntity> beings) {
        return beings.stream().mapToInt(Entities::idOf).toArray();
    }
}
