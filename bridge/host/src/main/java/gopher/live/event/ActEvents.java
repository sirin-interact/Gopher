package gopher.live.event;

import com.destroystokyo.paper.event.entity.EnderDragonFireballHitEvent;
import com.destroystokyo.paper.event.entity.EnderDragonFlameEvent;
import com.destroystokyo.paper.event.entity.EnderDragonShootFireballEvent;
import com.destroystokyo.paper.event.entity.EndermanEscapeEvent;
import com.destroystokyo.paper.event.entity.TurtleGoHomeEvent;
import com.destroystokyo.paper.event.entity.TurtleLayEggEvent;
import com.destroystokyo.paper.event.entity.TurtleStartDiggingEvent;
import com.destroystokyo.paper.event.entity.WitchConsumePotionEvent;
import com.destroystokyo.paper.event.entity.WitchReadyPotionEvent;
import com.destroystokyo.paper.event.entity.WitchThrowPotionEvent;
import gopher.gen.Events;
import gopher.value.item.Stacks;
import io.papermc.paper.event.entity.PufferFishStateChangeEvent;
import java.util.ArrayList;
import java.util.List;
import org.bukkit.entity.AreaEffectCloud;
import org.bukkit.entity.DragonFireball;
import org.bukkit.entity.EnderDragon;
import org.bukkit.entity.Enderman;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.PufferFish;
import org.bukkit.entity.Turtle;
import org.bukkit.entity.Witch;
import org.bukkit.inventory.ItemStack;

/** What only endermen, turtles, witches, pufferfish and dragons do. */
final class ActEvents {
    private static final EndermanEscapeEvent.Reason[] SCARES = EndermanEscapeEvent.Reason.values();
    /** What witches do with a potion. They throw all others. */
    private static final byte READIES = 0;
    private static final byte DRINKS = 1;

    private ActEvents() {}

    static void register(EventBridge bridge) {
        bridge.<Events.EndermanEscapes>on(Events.EndermanEscapes.NUMBER, e -> EventBridge.call(e, new EndermanEscapeEvent(
                Wire.entity(e.id(), Enderman.class), SCARES[e.from()])), EndermanEscapeEvent.class);
        bridge.<Events.TurtleGoes>on(Events.TurtleGoes.NUMBER, e -> EventBridge.call(e, new TurtleGoHomeEvent(
                Wire.entity(e.id(), Turtle.class))), TurtleGoHomeEvent.class);
        bridge.<Events.TurtleDigs>on(Events.TurtleDigs.NUMBER, e -> EventBridge.call(e, new TurtleStartDiggingEvent(
                Wire.entity(e.id(), Turtle.class), Wire.block(e.w(), e.block()).getLocation())), TurtleStartDiggingEvent.class);
        bridge.on(Events.TurtleLays.NUMBER, ActEvents::laid, TurtleLayEggEvent.class);
        bridge.on(Events.WitchPotion.NUMBER, ActEvents::poured,
                WitchReadyPotionEvent.class, WitchConsumePotionEvent.class, WitchThrowPotionEvent.class);
        bridge.<Events.FishPuffs>on(Events.FishPuffs.NUMBER, e -> EventBridge.call(e, new PufferFishStateChangeEvent(
                Wire.entity(e.id(), PufferFish.class), e.size())), PufferFishStateChangeEvent.class);
        bridge.<Events.DragonSpits>on(Events.DragonSpits.NUMBER, e -> EventBridge.call(e, new EnderDragonShootFireballEvent(
                Wire.entity(e.id(), EnderDragon.class), Wire.entity(e.ball(), DragonFireball.class))), EnderDragonShootFireballEvent.class);
        bridge.on(Events.DragonBallHits.NUMBER, ActEvents::splashed, EnderDragonFireballHitEvent.class);
        bridge.<Events.DragonBreathes>on(Events.DragonBreathes.NUMBER, e -> EventBridge.call(e, new EnderDragonFlameEvent(
                Wire.entity(e.id(), EnderDragon.class), Wire.entity(e.cloud(), AreaEffectCloud.class))), EnderDragonFlameEvent.class);
    }

    private static void laid(Events.TurtleLays e) {
        var event = new TurtleLayEggEvent(Wire.entity(e.id(), Turtle.class), Wire.block(e.w(), e.block()).getLocation(), e.eggs());
        if (EventBridge.call(e, event) && event.getEggCount() != e.eggs()) {
            e.eggs(event.getEggCount());
        }
    }

    private static void poured(Events.WitchPotion e) {
        Witch witch = Wire.entity(e.id(), Witch.class);
        ItemStack usual = Wire.item(e.it());
        switch (e.what()) {
            case READIES -> {
                WitchReadyPotionEvent event = new WitchReadyPotionEvent(witch, usual.clone());
                if (EventBridge.call(e, event)) {
                    changes(e, usual, event.getPotion());
                }
            }
            case DRINKS -> {
                WitchConsumePotionEvent event = new WitchConsumePotionEvent(witch, usual.clone());
                if (EventBridge.call(e, event)) {
                    changes(e, usual, event.getPotion());
                }
            }
            default -> {
                WitchThrowPotionEvent event = new WitchThrowPotionEvent(
                        witch, Wire.entity(e.target(), LivingEntity.class), usual.clone());
                if (EventBridge.call(e, event)) {
                    changes(e, usual, event.getPotion());
                }
            }
        }
    }

    private static void changes(Events.WitchPotion e, ItemStack usual, ItemStack potion) {
        if (!usual.equals(potion)) {
            e.it(Stacks.toWire(potion));
        }
    }

    private static void splashed(Events.DragonBallHits e) {
        List<LivingEntity> near = new ArrayList<>();
        for (int id : e.near()) {
            near.add(Wire.entity(id, LivingEntity.class));
        }
        EventBridge.call(e, new EnderDragonFireballHitEvent(
                Wire.entity(e.id(), DragonFireball.class), near, Wire.entity(e.cloud(), AreaEffectCloud.class)));
    }
}
