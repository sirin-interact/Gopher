package gopher.live.event;

import gopher.gen.Events;
import io.papermc.paper.event.entity.WardenAngerChangeEvent;
import java.util.ArrayList;
import java.util.List;
import org.bukkit.entity.AbstractHorse;
import org.bukkit.entity.AnimalTamer;
import org.bukkit.entity.Bat;
import org.bukkit.entity.EnderDragon;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.PigZombie;
import org.bukkit.entity.Piglin;
import org.bukkit.entity.Spellcaster;
import org.bukkit.entity.Strider;
import org.bukkit.entity.Warden;
import org.bukkit.event.entity.BatToggleSleepEvent;
import org.bukkit.event.entity.EnderDragonChangePhaseEvent;
import org.bukkit.event.entity.EntityEnterBlockEvent;
import org.bukkit.event.entity.EntitySpellCastEvent;
import org.bukkit.event.entity.EntityTameEvent;
import org.bukkit.event.entity.HorseJumpEvent;
import org.bukkit.event.entity.PigZombieAngerEvent;
import org.bukkit.event.entity.PiglinBarterEvent;
import org.bukkit.event.entity.StriderTemperatureChangeEvent;
import org.bukkit.inventory.ItemStack;

/** What mobs do in ways of their own. */
final class MobEvents {
    private static final Spellcaster.Spell[] SPELLS = Spellcaster.Spell.values();
    private static final EnderDragon.Phase[] PHASES = EnderDragon.Phase.values();

    private MobEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.Tame.NUMBER, MobEvents::tamed, EntityTameEvent.class);
        bridge.on(Events.Barter.NUMBER, MobEvents::bartered, PiglinBarterEvent.class);
        bridge.on(Events.MountJump.NUMBER, MobEvents::jumped, HorseJumpEvent.class);
        bridge.on(Events.GoesInside.NUMBER, MobEvents::hidden, EntityEnterBlockEvent.class);
        bridge.on(Events.SpellCast.NUMBER, MobEvents::cast, EntitySpellCastEvent.class);
        bridge.on(Events.PiglinRage.NUMBER, MobEvents::enraged, PigZombieAngerEvent.class);
        bridge.on(Events.WardenRage.NUMBER, MobEvents::annoyed, WardenAngerChangeEvent.class);
        bridge.on(Events.BatSleeps.NUMBER, MobEvents::slept, BatToggleSleepEvent.class);
        bridge.on(Events.StriderShivers.NUMBER, MobEvents::shivered, StriderTemperatureChangeEvent.class);
        bridge.on(Events.DragonPhase.NUMBER, MobEvents::turned, EnderDragonChangePhaseEvent.class);
    }

    private static void tamed(Events.Tame e) {
        EventBridge.call(e, new EntityTameEvent(Wire.entity(e.id(), LivingEntity.class), Wire.entity(e.by(), AnimalTamer.class)));
    }

    private static void bartered(Events.Barter e) {
        List<ItemStack> usual = Wire.items(e.items());
        PiglinBarterEvent event = new PiglinBarterEvent(
                Wire.entity(e.id(), Piglin.class), Wire.item(e.it()), new ArrayList<>(usual));
        if (EventBridge.call(e, event) && !event.getOutcome().equals(usual)) {
            e.items(Wire.wire(event.getOutcome()));
        }
    }

    /** Camels are no horses for this event, but llamas are. */
    private static void jumped(Events.MountJump e) {
        if (Wire.entity(e.id()) instanceof AbstractHorse horse) {
            EventBridge.call(e, new HorseJumpEvent(horse, e.power()));
        }
    }

    private static void hidden(Events.GoesInside e) {
        EventBridge.call(e, new EntityEnterBlockEvent(Wire.entity(e.id(), Entity.class), Wire.block(e.w(), e.block())));
    }

    private static void cast(Events.SpellCast e) {
        EventBridge.call(e, new EntitySpellCastEvent(Wire.entity(e.id(), Spellcaster.class), SPELLS[e.spell()]));
    }

    private static void enraged(Events.PiglinRage e) {
        PigZombieAngerEvent event = new PigZombieAngerEvent(
                Wire.entity(e.id(), PigZombie.class), Wire.entity(e.target()), e.ticks());
        if (EventBridge.call(e, event) && event.getNewAnger() != e.ticks()) {
            e.ticks(event.getNewAnger());
        }
    }

    private static void annoyed(Events.WardenRage e) {
        WardenAngerChangeEvent event = new WardenAngerChangeEvent(
                Wire.entity(e.id(), Warden.class), Wire.entity(e.target()), e.was(), e.now());
        if (EventBridge.call(e, event) && event.getNewAnger() != e.now()) {
            e.now(event.getNewAnger());
        }
    }

    private static void slept(Events.BatSleeps e) {
        EventBridge.call(e, new BatToggleSleepEvent(Wire.entity(e.id(), Bat.class), !e.on()));
    }

    private static void shivered(Events.StriderShivers e) {
        EventBridge.call(e, new StriderTemperatureChangeEvent(Wire.entity(e.id(), Strider.class), e.on()));
    }

    private static void turned(Events.DragonPhase e) {
        EnderDragonChangePhaseEvent event = new EnderDragonChangePhaseEvent(
                Wire.entity(e.id(), EnderDragon.class), PHASES[e.was()], PHASES[e.now()]);
        if (EventBridge.call(e, event) && event.getNewPhase() != PHASES[e.now()]) {
            e.now((byte) event.getNewPhase().ordinal());
        }
    }
}
