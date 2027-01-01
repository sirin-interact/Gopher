package gopher.live.event;

import com.destroystokyo.paper.event.entity.EntityTeleportEndGatewayEvent;
import com.destroystokyo.paper.event.entity.ProjectileCollideEvent;
import com.destroystokyo.paper.event.player.PlayerElytraBoostEvent;
import com.google.common.base.Function;
import gopher.gen.Blast;
import gopher.gen.Bolt;
import gopher.gen.DeathCry;
import gopher.gen.Events;
import gopher.gen.Pos;
import gopher.live.Enums;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.entity.Entities;
import gopher.live.world.Effects;
import gopher.live.world.Places;
import gopher.synth.Constructors;
import gopher.value.block.BlockForms;
import gopher.value.damage.DamageSources;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodType;
import java.util.Arrays;
import java.util.EnumMap;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.bukkit.ExplosionResult;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.PortalType;
import org.bukkit.Registry;
import org.bukkit.Sound;
import org.bukkit.SoundCategory;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeInstance;
import org.bukkit.block.Block;
import org.bukkit.block.CreatureSpawner;
import org.bukkit.block.EndGateway;
import org.bukkit.block.TrialSpawner;
import org.bukkit.block.data.BlockData;
import org.bukkit.block.data.type.Door;
import org.bukkit.damage.DamageSource;
import org.bukkit.damage.DamageType;
import org.bukkit.entity.Boss;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Firework;
import org.bukkit.entity.HumanEntity;
import org.bukkit.entity.Item;
import org.bukkit.entity.LightningStrike;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.entity.Projectile;
import org.bukkit.entity.ThrownPotion;
import org.bukkit.entity.Vehicle;
import org.bukkit.event.entity.CreatureSpawnEvent;
import org.bukkit.event.entity.EntityBreakDoorEvent;
import org.bukkit.event.entity.EntityChangeBlockEvent;
import org.bukkit.event.entity.EntityCombustByBlockEvent;
import org.bukkit.event.entity.EntityCombustByEntityEvent;
import org.bukkit.event.entity.EntityCombustEvent;
import org.bukkit.event.entity.EntityDamageByBlockEvent;
import org.bukkit.event.entity.EntityDamageByEntityEvent;
import org.bukkit.event.entity.EntityDamageEvent.DamageCause;
import org.bukkit.event.entity.EntityDamageEvent.DamageModifier;
import org.bukkit.event.entity.EntityDamageEvent;
import org.bukkit.event.entity.EntityDeathEvent;
import org.bukkit.event.entity.EntityDismountEvent;
import org.bukkit.event.entity.EntityExplodeEvent;
import org.bukkit.event.entity.EntityInteractEvent;
import org.bukkit.event.entity.EntityMountEvent;
import org.bukkit.event.entity.EntityPickupItemEvent;
import org.bukkit.event.entity.EntityTeleportEvent;
import org.bukkit.event.player.PlayerPickupArrowEvent;
import org.bukkit.event.vehicle.VehicleCreateEvent;
import org.bukkit.event.entity.EntityPortalEvent;
import org.bukkit.event.entity.EntityRegainHealthEvent;
import org.bukkit.event.entity.EntityResurrectEvent;
import org.bukkit.event.entity.EntityShootBowEvent;
import org.bukkit.event.entity.EntitySpawnEvent;
import org.bukkit.event.entity.EntityTargetEvent;
import org.bukkit.event.entity.EntityTargetLivingEntityEvent;
import org.bukkit.event.entity.ExplosionPrimeEvent;
import org.bukkit.event.entity.FireworkExplodeEvent;
import org.bukkit.event.entity.ItemSpawnEvent;
import org.bukkit.event.entity.PlayerDeathEvent;
import org.bukkit.event.entity.PotionSplashEvent;
import org.bukkit.event.entity.ProjectileHitEvent;
import org.bukkit.event.entity.ProjectileLaunchEvent;
import org.bukkit.event.entity.SpawnerSpawnEvent;
import org.bukkit.event.entity.TrialSpawnerSpawnEvent;
import org.bukkit.event.player.PlayerAttemptPickupItemEvent;
import org.bukkit.event.player.PlayerPickupItemEvent;
import org.bukkit.event.vehicle.VehicleDamageEvent;
import org.bukkit.event.vehicle.VehicleEnterEvent;
import org.bukkit.event.vehicle.VehicleExitEvent;
import org.bukkit.event.vehicle.VehicleMoveEvent;
import org.bukkit.event.weather.LightningStrikeEvent;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;

/** What happens to entities. */
final class EntityEvents {
    private static final DamageModifier[] MODIFIERS = DamageModifier.values();
    private static final double SAME = 1e-6;
    private static final Set<String> TOUCHES = Set.of("CONTACT", "HOT_FLOOR", "CAMPFIRE", "FIRE", "LAVA");
    /** What counts as the harm of a block that nobody can name. */
    private static final Set<String> NAMELESS = Set.of("VOID", "BLOCK_EXPLOSION");
    static final ExplosionResult[] BLASTS =
            Enums.table(ExplosionResult.class, Blast.values(), ExplosionResult.DESTROY);
    private static final LightningStrikeEvent.Cause[] BOLTS =
            Enums.table(LightningStrikeEvent.Cause.class, Bolt.values(), LightningStrikeEvent.Cause.UNKNOWN);
    private static final SoundCategory[] SOURCES = SoundCategory.values();
    private static final MethodHandle VEHICLE_DAMAGE = Constructors.of(MethodType.methodType(
            VehicleDamageEvent.class, Vehicle.class, DamageSource.class, Entity.class, double.class));

    private EntityEvents() {}

    static void register(EventBridge bridge) {
        // Whoever hears of a death may ask for the last damage.
        bridge.on(Events.EntityDamage.NUMBER, EntityEvents::damaged, EntityDamageEvent.class, EntityDeathEvent.class,
                PlayerDeathEvent.class);
        bridge.on(Events.EntityExplode.NUMBER, EntityEvents::exploded, EntityExplodeEvent.class);
        bridge.on(Events.EntityChangeBlock.NUMBER, EntityEvents::changedBlock, EntityChangeBlockEvent.class);
        bridge.on(Events.EntityPickupItem.NUMBER, EntityEvents::pickedUp, EntityPickupItemEvent.class,
                PlayerPickupItemEvent.class, PlayerAttemptPickupItemEvent.class, PlayerPickupArrowEvent.class);
        bridge.on(Events.EntityDeath.NUMBER, EntityEvents::died, EntityDeathEvent.class);
        bridge.on(Events.ProjectileLaunch.NUMBER, EntityEvents::launched, ProjectileLaunchEvent.class,
                EntitySpawnEvent.class);
        bridge.on(Events.CreatureSpawn.NUMBER, EntityEvents::spawned, CreatureSpawnEvent.class, EntitySpawnEvent.class,
                VehicleCreateEvent.class);
        bridge.on(Events.SpawnerSpawn.NUMBER, EntityEvents::released, SpawnerSpawnEvent.class,
                TrialSpawnerSpawnEvent.class, EntitySpawnEvent.class);
        bridge.on(Events.EntityRegainHealth.NUMBER, EntityEvents::healed, EntityRegainHealthEvent.class);
        bridge.on(Events.ProjectileHit.NUMBER, EntityEvents::hit, ProjectileCollideEvent.class, ProjectileHitEvent.class);
        bridge.on(Events.VehicleDamage.NUMBER, EntityEvents::vehicleDamaged, VehicleDamageEvent.class);
        bridge.on(Events.EntityInteract.NUMBER, EntityEvents::interacted, EntityInteractEvent.class);
        bridge.on(Events.EntityTarget.NUMBER, EntityEvents::targeted, EntityTargetEvent.class);
        bridge.on(Events.PotionSplash.NUMBER, EntityEvents::splashed, PotionSplashEvent.class);
        bridge.on(Events.EntityCombust.NUMBER, EntityEvents::ignited, EntityCombustEvent.class);
        bridge.on(Events.EntityShootBow.NUMBER, EntityEvents::shot, EntityShootBowEvent.class);
        bridge.on(Events.ItemSpawn.NUMBER, EntityEvents::itemSpawned, ItemSpawnEvent.class, EntitySpawnEvent.class);
        bridge.on(Events.VehicleMove.NUMBER, EntityEvents::vehicleMoved, VehicleMoveEvent.class);
        bridge.on(Events.EntityPortal.NUMBER, EntityEvents::ported, EntityPortalEvent.class, EntityTeleportEvent.class,
                EntityTeleportEndGatewayEvent.class);
        bridge.on(Events.ExplosionPrime.NUMBER, EntityEvents::primed, ExplosionPrimeEvent.class);
        bridge.on(Events.FireworkExplode.NUMBER, EntityEvents::burst, FireworkExplodeEvent.class);
        bridge.on(Events.PlayerElytraBoost.NUMBER, EntityEvents::boosted, PlayerElytraBoostEvent.class);
        bridge.on(Events.VehicleEnter.NUMBER, EntityEvents::boarded, VehicleEnterEvent.class, VehicleExitEvent.class,
                EntityMountEvent.class, EntityDismountEvent.class);
        bridge.on(Events.EntityResurrect.NUMBER, EntityEvents::revived, EntityResurrectEvent.class);
        bridge.on(Events.LightningStrike.NUMBER, EntityEvents::struck, LightningStrikeEvent.class);
    }

    /** Later parts take away from what earlier ones have left, so each is a share of the rest. */
    private static void damaged(Events.EntityDamage e) {
        Entity entity = Wire.entity(e.id(), Entity.class);
        Entity by = Wire.entity(e.by());
        Entity direct = e.direct() == Entities.NOBODY ? by : Wire.entity(e.direct());
        Block block = Wire.block(entity, e.block());
        DamageSource source = DamageSources.of(Registries.DAMAGE.get(e.type()), by, direct,
                block == null || TOUCHES.contains(e.cause()) ? null : block.getLocation());
        DamageCause cause = Enums.named(DamageCause.class, e.cause(), DamageCause.CUSTOM);
        Map<DamageModifier, Double> parts = new EnumMap<>(DamageModifier.class);
        Map<DamageModifier, Function<? super Double, Double>> shares =
                new EnumMap<>(DamageModifier.class);
        double[] given = e.parts();
        double[] was = new double[MODIFIERS.length]; // the event writes into the map that it gets
        double left = 0;
        for (int i = 0; i < MODIFIERS.length; i++) {
            boolean known = i < given.length && (MODIFIERS[i] != DamageModifier.BLOCKING || entity instanceof HumanEntity);
            if (i == 0 || known) {
                double part = known ? given[i] : e.damage();
                was[i] = part;
                parts.put(MODIFIERS[i], part);
                shares.put(MODIFIERS[i], share(MODIFIERS[i], entity, left, part));
                left += part;
            }
        }
        EntityDamageEvent event = direct != null
                ? new EntityDamageByEntityEvent(direct, entity, cause, source, parts, shares, e.crit())
                : block != null || NAMELESS.contains(e.cause())
                ? new EntityDamageByBlockEvent(block, block == null || TOUCHES.contains(e.cause()) ? null : block.getState(), entity, cause, source,
                        parts, shares)
                : new EntityDamageEvent(entity, cause, source, parts, shares);
        event.setCancelled(e.refused());
        if (!EventBridge.call(e, event)) {
            return;
        }
        entity.setLastDamageCause(event);
        double[] now = new double[MODIFIERS.length];
        boolean changed = false;
        for (int i = 0; i < now.length; i++) {
            if (event.isApplicable(MODIFIERS[i])) {
                now[i] = event.getDamage(MODIFIERS[i]);
                changed |= now[i] != was[i];
            }
        }
        if (!changed) {
            return;
        }
        boolean decided = false;
        double rest = 0;
        for (int i = 0; i < now.length; i++) {
            if (event.isApplicable(MODIFIERS[i])) {
                double due = i == 0 ? now[i] : shares.get(MODIFIERS[i]).apply(rest);
                decided |= Math.abs(now[i] - due) > SAME;
                rest += due;
            }
        }
        e.damage(event.getDamage());
        if (decided) { // otherwise the core counts them again, which is exact
            e.parts(now);
        }
    }

    /** What a part becomes when a handler makes the hit harder or weaker, so that there is another rest for it. */
    private static Function<Double, Double> share(DamageModifier kind, Entity entity, double rest, double part) {
        double share = rest == 0 ? 0 : part / rest;
        return switch (kind) {
            case INVULNERABILITY_REDUCTION -> now -> Math.max(part, -now);
            case ARMOR -> now -> share == 0 ? 0
                    : now * Math.clamp(share + armor((LivingEntity) entity, rest) - armor((LivingEntity) entity, now), -1, 0);
            case ABSORPTION -> now -> -Math.min(now, ((LivingEntity) entity).getAbsorptionAmount());
            default -> now -> share * now;
        };
    }

    private static double armor(LivingEntity entity, double hit) {
        double points = Math.floor(value(entity, Attribute.ARMOR));
        double least = Math.max(points - hit / (2 + value(entity, Attribute.ARMOR_TOUGHNESS) / 4), points / 5);
        return Math.min(least, 20) / 25;
    }

    private static double value(LivingEntity entity, Attribute attribute) {
        AttributeInstance found = entity.getAttribute(attribute);
        return found == null ? 0 : found.getValue();
    }

    private static void exploded(Events.EntityExplode e) {
        EntityExplodeEvent event = new EntityExplodeEvent(Wire.entity(e.id()), Wire.location(e.at()),
                Wire.blocks(Wire.world(e.at().w()), e.blocks()), e.yield(), BLASTS[e.result()]);
        EventBridge.call(e, event);
        List<Pos> left = Wire.places(event.blockList());
        if (!left.equals(e.blocks())) {
            e.blocks(left);
        }
        if (event.getYield() != e.yield()) {
            e.yield(event.getYield());
        }
    }

    private static void changedBlock(Events.EntityChangeBlock e) {
        Entity entity = Wire.entity(e.id(), Entity.class);
        Block block = Wire.block(e.w(), e.block());
        BlockData to = BlockForms.of(e.to());
        boolean breaksDoor = entity instanceof LivingEntity && !(entity instanceof Boss) && to.getMaterial().isAir() && block.getBlockData() instanceof Door;
        EventBridge.call(e, breaksDoor ? new EntityBreakDoorEvent((LivingEntity) entity, block, to) : new EntityChangeBlockEvent(entity, block, to));
    }

    /** Old plugins listen to events that only know players. */
    @SuppressWarnings("deprecation")
    private static void pickedUp(Events.EntityPickupItem e) {
        if (e.arrow() != Entities.NOBODY) {
            DetailEvents.arrowTaken(e);
            return;
        }
        LivingEntity entity = Wire.entity(e.id(), LivingEntity.class);
        Item item = Wire.entity(e.it(), Item.class);
        if (entity instanceof Player player) {
            if (!EventBridge.call(e, new PlayerAttemptPickupItemEvent(player, item, e.left()))
                    || !EventBridge.call(e, new PlayerPickupItemEvent(player, item, e.left()))) {
                return;
            }
        }
        EventBridge.call(e, new EntityPickupItemEvent(entity, item, e.left()));
    }

    private static void died(Events.EntityDeath e) {
        List<ItemStack> drops = Wire.items(e.drops());
        EntityDeathEvent event = new EntityDeathEvent(Wire.entity(e.id(), LivingEntity.class),
                Wire.source(e.type(), e.by(), e.direct(), e.at()), drops, e.xp());
        DeathCry cry = lend(event, e.cry());
        if (e.health() > 0) {
            event.setReviveHealth(e.health());
        }
        EventBridge.call(e, event);
        e.drops(Wire.wire(event.getDrops()));
        if (event.getDroppedExp() != e.xp()) {
            e.xp(event.getDroppedExp());
        }
        if (event.getReviveHealth() != e.health()) {
            e.health(event.getReviveHealth());
        }
        DeathCry now = cry(event);
        if (!now.equals(cry)) {
            e.cry(now);
        }
    }

    /** Lets handlers find the sound of a death. Returns it as it comes back when nobody changes it. */
    static DeathCry lend(EntityDeathEvent event, DeathCry cry) {
        event.setShouldPlayDeathSound(cry.plays());
        NamespacedKey name = cry.name().isEmpty() ? null : NamespacedKey.fromString(cry.name());
        event.setDeathSound(name == null ? null : Registry.SOUND_EVENT.get(name));
        event.setDeathSoundCategory(SOURCES[cry.source()]);
        event.setDeathSoundVolume(cry.volume());
        event.setDeathSoundPitch(cry.pitch());
        return cry(event);
    }

    static DeathCry cry(EntityDeathEvent event) {
        Sound sound = event.getDeathSound();
        return new DeathCry(event.shouldPlayDeathSound(), sound == null ? "" : Effects.nameOf(sound),
                event.getDeathSoundCategory().ordinal(), event.getDeathSoundVolume(), event.getDeathSoundPitch());
    }

    private static void launched(Events.ProjectileLaunch e) {
        EventBridge.call(e, new ProjectileLaunchEvent(Wire.entity(e.id(), Entity.class)));
    }

    private static void spawned(Events.CreatureSpawn e) {
        Entity entity = Live.entities().of(e.info());
        EventBridge.call(e, switch (entity) {
            case LivingEntity living -> new CreatureSpawnEvent(living, Enums.named(CreatureSpawnEvent.SpawnReason.class,
                    e.reason(), CreatureSpawnEvent.SpawnReason.DEFAULT));
            case Vehicle vehicle -> new VehicleCreateEvent(vehicle); // and no other one, as on Paper
            case Projectile shot -> new ProjectileLaunchEvent(shot);
            default -> new EntitySpawnEvent(entity);
        });
    }

    private static void released(Events.SpawnerSpawn e) {
        Entity entity = Live.entities().of(e.info());
        switch (Wire.block(e.w(), e.block()).getState(false)) {
            case CreatureSpawner spawner -> EventBridge.call(e, new SpawnerSpawnEvent(entity, spawner));
            case TrialSpawner spawner -> EventBridge.call(e, new TrialSpawnerSpawnEvent(entity, spawner));
            default -> EventBridge.call(e, new SpawnerSpawnEvent(entity, null)); // it comes from a minecart
        }
    }

    private static void healed(Events.EntityRegainHealth e) {
        EntityRegainHealthEvent event = new EntityRegainHealthEvent(Wire.entity(e.id(), Entity.class), e.amount(),
                Enums.named(EntityRegainHealthEvent.RegainReason.class, e.reason(),
                        EntityRegainHealthEvent.RegainReason.CUSTOM));
        EventBridge.call(e, event);
        if (event.getAmount() != e.amount()) {
            e.amount(event.getAmount());
        }
    }

    /** Old plugins know another event for entities that are hit. */
    @SuppressWarnings("deprecation")
    private static void hit(Events.ProjectileHit e) {
        Projectile projectile = Wire.entity(e.id(), Projectile.class);
        Block block = Wire.block(projectile, e.block());
        Entity target = Wire.entity(e.hit());
        if (target != null && EventBridge.hasListener(ProjectileCollideEvent.getHandlerList())
                && !EventBridge.call(e, new ProjectileCollideEvent(projectile, target))) {
            return;
        }
        if (!EventBridge.hasListener(ProjectileHitEvent.getHandlerList())) {
            return;
        }
        EventBridge.call(e, new ProjectileHitEvent(projectile, target, block,
                block == null ? null : Places.face(e.face())));
    }

    private static void vehicleDamaged(Events.VehicleDamage e) {
        Entity by = Wire.entity(e.by());
        DamageSource source = DamageSources.of(DamageType.GENERIC, by, by, null);
        VehicleDamageEvent event;
        try {
            event = (VehicleDamageEvent) VEHICLE_DAMAGE.invokeExact(Wire.entity(e.id(), Vehicle.class), source, by, e.damage());
        } catch (Throwable failure) {
            throw Failures.unchecked(failure);
        }
        EventBridge.call(e, event);
        if (event.getDamage() != e.damage()) {
            e.damage(event.getDamage());
        }
    }

    private static void interacted(Events.EntityInteract e) {
        EventBridge.call(e, new EntityInteractEvent(Wire.entity(e.id(), Entity.class), Wire.block(e.w(), e.block())));
    }

    private static void targeted(Events.EntityTarget e) {
        Entity entity = Wire.entity(e.id(), Entity.class);
        Entity target = Wire.entity(e.target());
        EntityTargetEvent.TargetReason reason = Enums.named(
                EntityTargetEvent.TargetReason.class, e.reason(), EntityTargetEvent.TargetReason.UNKNOWN);
        EntityTargetEvent event = target == null || target instanceof LivingEntity
                ? new EntityTargetLivingEntityEvent(entity, (LivingEntity) target, reason)
                : new EntityTargetEvent(entity, target, reason);
        EventBridge.call(e, event);
        int chosen = Entities.idOf(event.getTarget());
        if (chosen != e.target()) {
            e.target(chosen);
        }
    }

    private static void splashed(Events.PotionSplash e) {
        ThrownPotion potion = Wire.entity(e.id(), ThrownPotion.class);
        Map<LivingEntity, Double> affected = new HashMap<>();
        LivingEntity[] hit = new LivingEntity[e.hit().length];
        for (int i = 0; i < hit.length; i++) {
            hit[i] = Wire.entity(e.hit()[i], LivingEntity.class);
            affected.put(hit[i], e.intensity()[i]);
        }
        PotionSplashEvent event = new PotionSplashEvent(potion, Wire.entity(e.struck()),
                Wire.block(potion, e.block()), Wire.face(e.face()), affected);
        EventBridge.call(e, event);
        double[] intensity = new double[hit.length];
        for (int i = 0; i < hit.length; i++) {
            intensity[i] = event.getIntensity(hit[i]);
        }
        if (!Arrays.equals(intensity, e.intensity())) {
            e.intensity(intensity);
        }
    }

    private static void ignited(Events.EntityCombust e) {
        Entity entity = Wire.entity(e.id(), Entity.class);
        Entity by = Wire.entity(e.by());
        Block block = Wire.block(entity, e.block());
        EntityCombustEvent event = by != null ? new EntityCombustByEntityEvent(by, entity, e.seconds())
                : block != null ? new EntityCombustByBlockEvent(block, entity, e.seconds())
                : new EntityCombustEvent(entity, e.seconds());
        EventBridge.call(e, event);
        float seconds = event.getDuration();
        if (seconds != e.seconds()) {
            e.seconds(seconds);
        }
    }

    private static void shot(Events.EntityShootBow e) {
        EntityShootBowEvent event = new EntityShootBowEvent(Wire.entity(e.id(), LivingEntity.class),
                Wire.item(e.bow()), Wire.itemOrNull(e.arrow()), Wire.entity(e.projectile(), Entity.class),
                Wire.hand(e.hand()), e.force(), e.consume());
        EventBridge.call(e, event);
        if (event.shouldConsumeItem() != e.consume()) {
            e.consume(event.shouldConsumeItem());
        }
        int projectile = Entities.idOf(event.getProjectile());
        if (projectile != e.projectile()) {
            e.projectile(projectile);
        }
    }

    private static void itemSpawned(Events.ItemSpawn e) {
        EventBridge.call(e, new ItemSpawnEvent(Wire.entity(e.id(), Item.class)));
    }

    private static void vehicleMoved(Events.VehicleMove e) {
        EventBridge.call(e, new VehicleMoveEvent(
                Wire.entity(e.id(), Vehicle.class), Wire.location(e.from()), Wire.location(e.to())));
    }

    private static void ported(Events.EntityPortal e) {
        Location to = Wire.location(e.to());
        Entity entity = Wire.entity(e.id(), Entity.class);
        if (!EventBridge.hasListener(e.through() ? EntityPortalEvent.getHandlerList() : EntityTeleportEvent.getHandlerList())) {
            return;
        }
        Location from = Wire.location(e.from());
        EndGateway gateway = e.gateway() ? PlayerEvents.gatewayAt(from) : null;
        EntityTeleportEvent event = e.through() ? new EntityPortalEvent(entity, from, to.clone(),
                        e.search(), e.create(), e.reach(), e.end() ? PortalType.ENDER : PortalType.NETHER)
                : gateway != null ? new EntityTeleportEndGatewayEvent(entity, from, to.clone(), gateway)
                : new EntityTeleportEvent(entity, from, to.clone());
        if (!EventBridge.call(e, event)) {
            return;
        }
        if (event.getTo() == null) {
            e.cancelled(true);
            return;
        }
        if (!event.getTo().equals(to)) {
            e.to(Places.toWire(event.getTo()));
        }
        if (event instanceof EntityPortalEvent portal) {
            searched(e, portal);
        }
    }

    private static void searched(Events.EntityPortal e, EntityPortalEvent event) {
        if (event.getSearchRadius() != e.search()) {
            e.search(event.getSearchRadius());
        }
        if (event.getCanCreatePortal() != e.create()) {
            e.create(event.getCanCreatePortal());
        }
        if (event.getCreationRadius() != e.reach()) {
            e.reach(event.getCreationRadius());
        }
    }

    private static void primed(Events.ExplosionPrime e) {
        ExplosionPrimeEvent event = new ExplosionPrimeEvent(Wire.entity(e.id(), Entity.class), e.radius(), e.fire());
        EventBridge.call(e, event);
        if (event.getRadius() != e.radius()) {
            e.radius(event.getRadius());
        }
        if (event.getFire() != e.fire()) {
            e.fire(event.getFire());
        }
    }

    /** Without a totem the event starts cancelled, and whoever dies lives on when a plugin changes that. */
    private static void revived(Events.EntityResurrect e) {
        EquipmentSlot hand = Wire.hand(e.hand());
        EntityResurrectEvent event = new EntityResurrectEvent(Wire.entity(e.id(), LivingEntity.class), hand);
        event.setCancelled(hand == null);
        EventBridge.call(e, event);
    }

    /** Anything can be ridden, but only boats, carts, horses and the like are vehicles. */
    private static void boarded(Events.VehicleEnter e) {
        Entity mount = Wire.entity(e.id(), Entity.class);
        Entity rider = Wire.entity(e.by(), Entity.class);
        if (mount instanceof Vehicle vehicle && !(e.exit() && !(rider instanceof LivingEntity))
                && EventBridge.hasListener(e.exit() ? VehicleExitEvent.getHandlerList() : VehicleEnterEvent.getHandlerList())
                && !EventBridge.call(e, e.exit() ? new VehicleExitEvent(vehicle, (LivingEntity) rider)
                        : new VehicleEnterEvent(vehicle, rider))) {
            return;
        }
        if (EventBridge.hasListener(e.exit() ? EntityDismountEvent.getHandlerList() : EntityMountEvent.getHandlerList())) {
            EventBridge.call(e, e.exit() ? new EntityDismountEvent(rider, mount) : new EntityMountEvent(rider, mount));
        }
    }

    private static void burst(Events.FireworkExplode e) {
        EventBridge.call(e, new FireworkExplodeEvent(Wire.entity(e.id(), Firework.class)));
    }

    private static void boosted(Events.PlayerElytraBoost e) {
        PlayerElytraBoostEvent event = new PlayerElytraBoostEvent(Wire.entity(e.p(), Player.class), Wire.item(e.it()),
                Wire.entity(e.id(), Firework.class), Wire.hand(e.hand()));
        event.setShouldConsume(e.consume());
        EventBridge.call(e, event);
        if (event.shouldConsume() != e.consume()) {
            e.consume(event.shouldConsume());
        }
    }

    private static void struck(Events.LightningStrike e) {
        EventBridge.call(e, new LightningStrikeEvent(
                Wire.location(e.at()).getWorld(), Wire.entity(e.id(), LightningStrike.class), BOLTS[e.cause()]));
    }
}
