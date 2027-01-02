package gopher.live.event;

import com.destroystokyo.paper.event.entity.CreeperIgniteEvent;
import com.destroystokyo.paper.event.entity.EndermanAttackPlayerEvent;
import com.destroystokyo.paper.event.entity.EntityJumpEvent;
import com.destroystokyo.paper.event.entity.EntityPathfindEvent;
import com.destroystokyo.paper.event.entity.PhantomPreSpawnEvent;
import com.destroystokyo.paper.event.entity.SkeletonHorseTrapEvent;
import com.destroystokyo.paper.event.entity.SlimeChangeDirectionEvent;
import com.destroystokyo.paper.event.entity.SlimePathfindEvent;
import com.destroystokyo.paper.event.entity.SlimeSwimEvent;
import com.destroystokyo.paper.event.entity.SlimeTargetLivingEntityEvent;
import com.destroystokyo.paper.event.entity.SlimeWanderEvent;
import gopher.gen.Events;
import io.papermc.paper.event.entity.ItemTransportingEntityValidateTargetEvent;
import io.papermc.paper.event.entity.WardenAngerChangeEvent;
import java.lang.reflect.Constructor;
import java.util.ArrayList;
import java.util.List;
import org.bukkit.entity.AbstractHorse;
import org.bukkit.entity.AnimalTamer;
import org.bukkit.entity.Bat;
import org.bukkit.entity.Creeper;
import org.bukkit.entity.EnderDragon;
import org.bukkit.entity.Enderman;
import org.bukkit.entity.Entity;
import org.bukkit.entity.HumanEntity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.PigZombie;
import org.bukkit.entity.Piglin;
import org.bukkit.entity.SkeletonHorse;
import org.bukkit.entity.Spellcaster;
import org.bukkit.entity.Strider;
import org.bukkit.entity.Warden;
import org.bukkit.event.entity.BatToggleSleepEvent;
import org.bukkit.event.entity.CreatureSpawnEvent;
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
    /** What slimes do. All other numbers are for turning. */
    private static final byte HOPS = 0;
    private static final byte HUNTS = 1;
    private static final byte SWIMS = 2;
    private static final Constructor<?> WANDERS = SlimeWanderEvent.class.getConstructors()[0];
    private static final Constructor<?> TARGETS = SlimeTargetLivingEntityEvent.class.getConstructors()[0];
    private static final Constructor<?> SWIM = SlimeSwimEvent.class.getConstructors()[0];
    private static final Constructor<?> TURNS = SlimeChangeDirectionEvent.class.getConstructors()[0];

    private static final boolean ANY_FUSE = EventBridge.exists("io.papermc.paper.event.entity.EntityIgniteEvent");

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
        bridge.on(Events.MobHops.NUMBER, MobEvents::hopped, EntityJumpEvent.class);
        bridge.on(Events.CreeperLit.NUMBER, MobEvents::lit, CreeperIgniteEvent.class);
        bridge.on(Events.TrapSprings.NUMBER, MobEvents::sprung, SkeletonHorseTrapEvent.class);
        bridge.on(Events.GolemVisits.NUMBER, MobEvents::visited, ItemTransportingEntityValidateTargetEvent.class);
        bridge.<Events.MobPath>on(Events.MobPath.NUMBER, e -> EventBridge.call(e, new EntityPathfindEvent(
                Wire.entity(e.id(), Entity.class), Wire.location(e.to()), Wire.entity(e.target()))), EntityPathfindEvent.class);
        bridge.on(Events.SlimeHops.NUMBER, MobEvents::bounced, SlimePathfindEvent.class);
        bridge.on(Events.PhantomPlan.NUMBER, MobEvents::haunted, PhantomPreSpawnEvent.class);
        bridge.on(Events.EndermanDares.NUMBER, MobEvents::stared, EndermanAttackPlayerEvent.class);
        if (ANY_FUSE) {
            NewerFuseEvents.register(bridge);
        }
        if (EventBridge.exists("io.papermc.paper.event.entity.EntityLungeEvent")) {
            NewerMobEvents.lunges(bridge);
        }
        if (EventBridge.exists("io.papermc.paper.event.player.PlayerToggleEntityAgeLockEvent")) {
            NewerMobEvents.ageLocks(bridge);
        }
    }

    /** Slimes and the event about them have another type in newer versions. */
    private static SlimePathfindEvent about(Constructor<?> type, Object... parts) {
        try {
            return (SlimePathfindEvent) type.newInstance(parts);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    private static void bounced(Events.SlimeHops e) {
        Entity slime = Wire.entity(e.id(), Entity.class);
        SlimePathfindEvent event = switch (e.what()) {
            case HOPS -> about(WANDERS, slime);
            case HUNTS -> about(TARGETS, slime, Wire.entity(e.target(), LivingEntity.class));
            case SWIMS -> about(SWIM, slime);
            default -> about(TURNS, slime, e.yaw());
        };
        if (EventBridge.call(e, event) && event instanceof SlimeChangeDirectionEvent turn && turn.getNewYaw() != e.yaw()) {
            e.yaw(turn.getNewYaw());
        }
    }

    private static void haunted(Events.PhantomPlan e) {
        PhantomPreSpawnEvent event = new PhantomPreSpawnEvent(
                Wire.location(e.at()), Wire.entity(e.about()), CreatureSpawnEvent.SpawnReason.NATURAL);
        if (!EventBridge.call(e, event)) {
            e.stop(event.shouldAbortSpawn());
        }
    }

    private static void stared(Events.EndermanDares e) {
        EndermanAttackPlayerEvent event = new EndermanAttackPlayerEvent(Wire.entity(e.id(), Enderman.class), Wire.player(e.p()));
        event.setCancelled(!e.stared());
        EventBridge.call(e, event);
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

    private static void hopped(Events.MobHops e) {
        EventBridge.call(e, new EntityJumpEvent(Wire.entity(e.id(), LivingEntity.class)));
    }

    /** All that have a fuse. Older versions only have an event for creepers. */
    static void lit(Events.CreeperLit e) {
        if (!(Wire.entity(e.id(), Entity.class) instanceof Creeper creeper)) {
            if (ANY_FUSE) {
                NewerFuseEvents.lit(e);
            }
            return;
        }
        CreeperIgniteEvent event = new CreeperIgniteEvent(creeper, e.lit());
        if (EventBridge.call(e, event) && event.isIgnited() != e.lit()) {
            e.lit(event.isIgnited());
        }
    }

    private static void sprung(Events.TrapSprings e) {
        List<HumanEntity> near = new ArrayList<>();
        for (int id : e.near()) {
            near.add(Wire.player(id));
        }
        EventBridge.call(e, new SkeletonHorseTrapEvent(Wire.entity(e.id(), SkeletonHorse.class), near));
    }

    /** Plugins that protect chests also keep golems out of them. */
    private static void visited(Events.GolemVisits e) {
        var event = new ItemTransportingEntityValidateTargetEvent(Wire.entity(e.id(), Entity.class), Wire.block(e.w(), e.block()));
        EventBridge.call(e, event);
        if (!event.isAllowed()) {
            e.allowed(false);
        }
    }

    private static void turned(Events.DragonPhase e) {
        EnderDragonChangePhaseEvent event = new EnderDragonChangePhaseEvent(
                Wire.entity(e.id(), EnderDragon.class), PHASES[e.was()], PHASES[e.now()]);
        if (EventBridge.call(e, event) && event.getNewPhase() != PHASES[e.now()]) {
            e.now((byte) event.getNewPhase().ordinal());
        }
    }
}
