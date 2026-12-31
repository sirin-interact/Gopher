package gopher.live.event;

import com.destroystokyo.paper.event.entity.EntityAddToWorldEvent;
import com.destroystokyo.paper.event.entity.EntityRemoveFromWorldEvent;
import com.destroystokyo.paper.event.entity.ExperienceOrbMergeEvent;
import com.destroystokyo.paper.event.entity.PlayerNaturallySpawnCreaturesEvent;
import com.destroystokyo.paper.event.entity.PreCreatureSpawnEvent;
import com.destroystokyo.paper.event.entity.PreSpawnerSpawnEvent;
import gopher.gen.Events;
import gopher.gen.Vec;
import gopher.live.Enums;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.entity.Entities;
import gopher.live.trade.Merchants;
import gopher.live.world.Places;
import gopher.live.world.Worlds;
import io.papermc.paper.event.entity.EntityInsideBlockEvent;
import io.papermc.paper.event.entity.EntityMoveEvent;
import io.papermc.paper.event.entity.EntityPortalReadyEvent;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.PortalType;
import org.bukkit.Registry;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.entity.AbstractVillager;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.ExperienceOrb;
import org.bukkit.entity.Item;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.entity.Pose;
import org.bukkit.entity.Vehicle;
import org.bukkit.entity.Villager;
import org.bukkit.event.entity.ArrowBodyCountChangeEvent;
import org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason;
import org.bukkit.event.entity.EntityAirChangeEvent;
import org.bukkit.event.entity.EntityDropItemEvent;
import org.bukkit.event.entity.EntityPortalEnterEvent;
import org.bukkit.event.entity.EntityPortalExitEvent;
import org.bukkit.event.entity.EntityPoseChangeEvent;
import org.bukkit.event.entity.EntityRemoveEvent;
import org.bukkit.event.entity.VillagerAcquireTradeEvent;
import org.bukkit.event.entity.VillagerCareerChangeEvent;
import org.bukkit.event.entity.VillagerReplenishTradeEvent;
import org.bukkit.event.vehicle.VehicleBlockCollisionEvent;
import org.bukkit.event.vehicle.VehicleEntityCollisionEvent;
import org.bukkit.event.vehicle.VehicleUpdateEvent;
import org.bukkit.inventory.MerchantRecipe;
import org.bukkit.util.Vector;

/** How beings and things come, move and go. */
final class LifeEvents {
    private static final Pose[] POSES = Pose.values();
    private static final PortalType[] PORTALS = {PortalType.NETHER, PortalType.ENDER,
        Enums.named(PortalType.class, "END_GATEWAY", PortalType.CUSTOM)};
    private static final int NO_WORLD = -1;
    /** The place of an offer that the villager does not have. */
    private static final int NOT_YET = Integer.MAX_VALUE;
    private static final int AIR = 0;

    private LifeEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.EntityEnters.NUMBER, LifeEvents::entered, EntityAddToWorldEvent.class);
        bridge.on(Events.EntityLeaves.NUMBER, LifeEvents::left, EntityRemoveEvent.class, EntityRemoveFromWorldEvent.class);
        bridge.on(Events.EntitySheds.NUMBER, LifeEvents::shed, EntityDropItemEvent.class);
        bridge.on(Events.PortalTouch.NUMBER, LifeEvents::touched, EntityPortalEnterEvent.class);
        bridge.on(Events.PortalExit.NUMBER, LifeEvents::arrived, EntityPortalExitEvent.class);
        bridge.on(Events.PortalReady.NUMBER, LifeEvents::readied, EntityPortalReadyEvent.class);
        bridge.on(Events.SpawnPlan.NUMBER, LifeEvents::planned, PreCreatureSpawnEvent.class);
        bridge.on(Events.PlayerLures.NUMBER, LifeEvents::lured, PlayerNaturallySpawnCreaturesEvent.class);
        bridge.on(Events.VehicleBump.NUMBER, LifeEvents::bumped, VehicleBlockCollisionEvent.class,
                VehicleEntityCollisionEvent.class);
        bridge.on(Events.VehicleTick.NUMBER, LifeEvents::ticked, VehicleUpdateEvent.class);
        bridge.on(Events.BodyCount.NUMBER, LifeEvents::counted, EntityAirChangeEvent.class, ArrowBodyCountChangeEvent.class);
        bridge.on(Events.EntityMove.NUMBER, LifeEvents::moved, EntityMoveEvent.class);
        bridge.on(Events.InsideBlock.NUMBER, LifeEvents::crossed, EntityInsideBlockEvent.class);
        bridge.on(Events.OrbMerge.NUMBER, LifeEvents::merged, ExperienceOrbMergeEvent.class);
        bridge.on(Events.VillagerOffer.NUMBER, LifeEvents::offered, VillagerAcquireTradeEvent.class, VillagerReplenishTradeEvent.class);
        bridge.on(Events.VillagerJob.NUMBER, LifeEvents::hired, VillagerCareerChangeEvent.class);
        bridge.on(Events.PoseChange.NUMBER, LifeEvents::posed, EntityPoseChangeEvent.class);
    }

    private static void offered(Events.VillagerOffer e) {
        AbstractVillager villager = Wire.entity(e.id(), AbstractVillager.class);
        MerchantRecipe offer = Merchants.offer(e.offer(), e.id(), NOT_YET);
        MerchantRecipe chosen;
        if (e.fills()) {
            VillagerReplenishTradeEvent event = new VillagerReplenishTradeEvent(villager, offer);
            EventBridge.call(e, event);
            chosen = event.getRecipe();
        } else {
            VillagerAcquireTradeEvent event = new VillagerAcquireTradeEvent(villager, offer);
            EventBridge.call(e, event);
            chosen = event.getRecipe();
        }
        e.offer(Merchants.written(chosen));
    }

    private static void hired(Events.VillagerJob e) {
        Villager.Profession job = Registry.VILLAGER_PROFESSION.get(NamespacedKey.fromString(e.job()));
        VillagerCareerChangeEvent event = new VillagerCareerChangeEvent(Wire.entity(e.id(), Villager.class), job,
                job == Villager.Profession.NONE ? VillagerCareerChangeEvent.ChangeReason.LOSING_JOB
                        : VillagerCareerChangeEvent.ChangeReason.EMPLOYED);
        if (EventBridge.call(e, event)) {
            e.job(event.getProfession().getKey().toString());
        }
    }

    private static void entered(Events.EntityEnters e) {
        EventBridge.call(e, new EntityAddToWorldEvent(Live.entities().of(e.info()), Wire.world(e.w())));
    }

    /** Players only have the event of Paper. */
    private static void left(Events.EntityLeaves e) {
        Entity entity = Wire.entity(e.id(), Entity.class);
        if (entity instanceof Player) {
            Live.players().leavesWorld();
        }
        if (!e.why().isEmpty() && !(entity instanceof Player) && EventBridge.hasListener(EntityRemoveEvent.getHandlerList())) {
            EventBridge.call(e, new EntityRemoveEvent(entity,
                    Enums.named(EntityRemoveEvent.Cause.class, e.why(), EntityRemoveEvent.Cause.DESPAWN)));
        }
        if (EventBridge.hasListener(EntityRemoveFromWorldEvent.getHandlerList())) {
            EventBridge.call(e, new EntityRemoveFromWorldEvent(entity, Wire.world(e.w())));
        }
    }

    private static void shed(Events.EntitySheds e) {
        EventBridge.call(e, new EntityDropItemEvent(Wire.entity(e.id(), Entity.class), Wire.entity(e.it(), Item.class)));
    }

    private static void touched(Events.PortalTouch e) {
        EventBridge.call(e, new EntityPortalEnterEvent(Wire.entity(e.id(), Entity.class),
                Wire.block(e.w(), e.block()).getLocation(), PORTALS[e.kind()]));
    }

    private static void arrived(Events.PortalExit e) {
        Location to = Wire.location(e.to());
        Vector after = Wire.vector(e.after());
        EntityPortalExitEvent event = new EntityPortalExitEvent(Wire.entity(e.id(), Entity.class), Wire.location(e.from()),
                to.clone(), Wire.vector(e.before()), after.clone());
        if (!EventBridge.call(e, event)) {
            return;
        }
        if (event.getTo() != null && !event.getTo().equals(to)) {
            e.to(Places.toWire(event.getTo()));
        }
        Vector now = event.getAfter();
        if (!now.equals(after)) {
            e.after(new Vec(now.getX(), now.getY(), now.getZ()));
        }
    }

    private static void readied(Events.PortalReady e) {
        World to = e.to() == NO_WORLD ? null : Wire.world(e.to());
        EntityPortalReadyEvent event = new EntityPortalReadyEvent(Wire.entity(e.id(), Entity.class), to, PORTALS[e.kind()]);
        if (EventBridge.call(e, event) && event.getTargetWorld() != to) {
            e.to(event.getTargetWorld() == null ? NO_WORLD : Worlds.idOf(event.getTargetWorld()));
        }
    }

    private static void planned(Events.SpawnPlan e) {
        Location at = Wire.location(e.at());
        EntityType kind = Registries.ENTITIES.get(e.kind());
        Block cage = Wire.block(e.at().w(), e.cage());
        PreCreatureSpawnEvent event = cage != null ? new PreSpawnerSpawnEvent(at, kind, cage.getLocation())
                : new PreCreatureSpawnEvent(at, kind, Enums.named(SpawnReason.class, e.reason(), SpawnReason.DEFAULT));
        EventBridge.call(e, event);
        if (event.shouldAbortSpawn()) {
            e.stop(true);
        }
    }

    private static void lured(Events.PlayerLures e) {
        byte usual = (byte) Math.min(e.reach(), Byte.MAX_VALUE);
        PlayerNaturallySpawnCreaturesEvent event = new PlayerNaturallySpawnCreaturesEvent(Wire.player(e.p()), usual);
        EventBridge.call(e, event);
        if (event.getSpawnRadius() != usual) {
            e.reach(event.getSpawnRadius());
        }
    }

    private static void bumped(Events.VehicleBump e) {
        Vehicle vehicle = Wire.entity(e.id(), Vehicle.class);
        if (e.other() == Entities.NOBODY) {
            if (EventBridge.hasListener(VehicleBlockCollisionEvent.getHandlerList())) {
                EventBridge.call(e, new VehicleBlockCollisionEvent(vehicle, Wire.block(vehicle, e.block()), Wire.vector(e.v())));
            }
            return;
        }
        if (!EventBridge.hasListener(VehicleEntityCollisionEvent.getHandlerList())) {
            return;
        }
        VehicleEntityCollisionEvent event = new VehicleEntityCollisionEvent(vehicle, Wire.entity(e.other(), Entity.class));
        event.setPickupCancelled(!e.takes());
        EventBridge.call(e, event);
        if (event.isPickupCancelled() == e.takes()) {
            e.takes(!event.isPickupCancelled());
        }
        if (event.isCollisionCancelled() && e.pushes()) {
            e.pushes(false);
        }
    }

    private static void ticked(Events.VehicleTick e) {
        EventBridge.call(e, new VehicleUpdateEvent(Wire.entity(e.id(), Vehicle.class)));
    }

    private static void counted(Events.BodyCount e) {
        int now;
        if (e.what() == AIR) {
            if (!EventBridge.hasListener(EntityAirChangeEvent.getHandlerList())) {
                return;
            }
            EntityAirChangeEvent event = new EntityAirChangeEvent(Wire.entity(e.id(), Entity.class), e.now());
            if (!EventBridge.call(e, event)) {
                return;
            }
            now = event.getAmount();
        } else {
            if (!EventBridge.hasListener(ArrowBodyCountChangeEvent.getHandlerList())) {
                return;
            }
            ArrowBodyCountChangeEvent event = new ArrowBodyCountChangeEvent(
                    Wire.entity(e.id(), LivingEntity.class), e.was(), e.now(), e.anew());
            if (!EventBridge.call(e, event)) {
                return;
            }
            now = event.getNewAmount();
        }
        if (now != e.now()) {
            e.now(now);
        }
    }

    private static void moved(Events.EntityMove e) {
        Location from = Wire.location(e.from());
        Location to = Wire.location(e.to());
        EntityMoveEvent event = new EntityMoveEvent(Wire.entity(e.id(), LivingEntity.class), from.clone(), to.clone());
        EventBridge.call(e, event);
        if (!event.getFrom().equals(from)) {
            e.from(Places.toWire(event.getFrom()));
        }
        if (!event.getTo().equals(to)) {
            e.to(Places.toWire(event.getTo()));
        }
    }

    private static void crossed(Events.InsideBlock e) {
        EventBridge.call(e, new EntityInsideBlockEvent(Wire.entity(e.id(), Entity.class), Wire.block(e.w(), e.block())));
    }

    private static void merged(Events.OrbMerge e) {
        EventBridge.call(e, new ExperienceOrbMergeEvent(
                Wire.entity(e.into(), ExperienceOrb.class), Wire.entity(e.id(), ExperienceOrb.class)));
    }

    private static void posed(Events.PoseChange e) {
        EventBridge.call(e, new EntityPoseChangeEvent(Wire.entity(e.id(), Entity.class), POSES[e.pose()]));
    }
}
