package gopher.live.event;

import com.destroystokyo.paper.event.entity.ThrownEggHatchEvent;
import com.destroystokyo.paper.event.player.PlayerArmorChangeEvent;
import com.destroystokyo.paper.event.player.PlayerJumpEvent;
import com.destroystokyo.paper.event.player.PlayerPickupExperienceEvent;
import gopher.gen.EffectState;
import gopher.gen.Events;
import gopher.gen.Husbandry;
import gopher.gen.Item;
import gopher.gen.Learning;
import gopher.gen.Vec;
import gopher.live.Enums;
import gopher.live.Registries;
import gopher.live.entity.Entities;
import gopher.live.entity.HostLiving;
import gopher.live.player.Clients;
import gopher.live.player.HostPlayer;
import gopher.live.world.Places;
import gopher.synth.Constructors;
import gopher.value.damage.DamageSources;
import io.papermc.paper.event.entity.EntityDyeEvent;
import io.papermc.paper.event.entity.EntityEquipmentChangedEvent;
import io.papermc.paper.event.entity.EntityKnockbackEvent;
import io.papermc.paper.event.packet.PlayerChunkLoadEvent;
import io.papermc.paper.event.packet.PlayerChunkUnloadEvent;
import io.papermc.paper.event.player.PlayerArmSwingEvent;
import io.papermc.paper.event.player.PlayerClientLoadedWorldEvent;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodType;
import java.util.Arrays;
import java.util.EnumMap;
import java.util.List;
import java.util.Map;
import org.bukkit.Bukkit;
import org.bukkit.Chunk;
import org.bukkit.DyeColor;
import org.bukkit.Location;
import org.bukkit.World;
import org.bukkit.damage.DamageSource;
import org.bukkit.damage.DamageType;
import org.bukkit.entity.AbstractArrow;
import org.bukkit.entity.Animals;
import org.bukkit.entity.AreaEffectCloud;
import org.bukkit.entity.Egg;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.ExperienceOrb;
import org.bukkit.entity.HumanEntity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.entity.Sheep;
import org.bukkit.entity.ThrownExpBottle;
import org.bukkit.entity.ThrownPotion;
import org.bukkit.entity.Vehicle;
import org.bukkit.event.block.BlockShearEntityEvent;
import org.bukkit.event.entity.AreaEffectCloudApplyEvent;
import org.bukkit.event.entity.EntityBreedEvent;
import org.bukkit.event.entity.EntityEnterLoveModeEvent;
import org.bukkit.event.entity.EntityPlaceEvent;
import org.bukkit.event.entity.EntityPotionEffectEvent;
import org.bukkit.event.entity.EntityToggleGlideEvent;
import org.bukkit.event.entity.EntityToggleSwimEvent;
import org.bukkit.event.entity.EntityTransformEvent;
import org.bukkit.event.entity.ExpBottleEvent;
import org.bukkit.event.entity.ItemDespawnEvent;
import org.bukkit.event.entity.ItemMergeEvent;
import org.bukkit.event.entity.LingeringPotionSplashEvent;
import org.bukkit.event.entity.SheepDyeWoolEvent;
import org.bukkit.event.entity.SheepRegrowWoolEvent;
import org.bukkit.event.entity.SlimeSplitEvent;
import org.bukkit.event.player.PlayerAnimationEvent;
import org.bukkit.event.player.PlayerBedLeaveEvent;
import org.bukkit.event.player.PlayerChangedMainHandEvent;
import org.bukkit.event.player.PlayerEggThrowEvent;
import org.bukkit.event.player.PlayerExpChangeEvent;
import org.bukkit.event.player.PlayerItemBreakEvent;
import org.bukkit.event.player.PlayerItemDamageEvent;
import org.bukkit.event.player.PlayerItemMendEvent;
import org.bukkit.event.player.PlayerLevelChangeEvent;
import org.bukkit.event.player.PlayerLocaleChangeEvent;
import org.bukkit.event.player.PlayerPickupArrowEvent;
import org.bukkit.event.player.PlayerResourcePackStatusEvent;
import org.bukkit.event.player.PlayerShearEntityEvent;
import org.bukkit.event.player.PlayerVelocityEvent;
import org.bukkit.event.vehicle.VehicleDestroyEvent;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.MainHand;
import org.bukkit.inventory.meta.Damageable;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.util.Vector;
import org.spigotmc.event.player.PlayerSpawnLocationEvent;

/** What happens to players and beings beside the large events. */
final class DetailEvents {
    /** In the order of the core. */
    static final EquipmentSlot[] GEAR = {EquipmentSlot.HAND, EquipmentSlot.OFF_HAND, EquipmentSlot.FEET,
        EquipmentSlot.LEGS, EquipmentSlot.CHEST, EquipmentSlot.HEAD, EquipmentSlot.BODY, EquipmentSlot.SADDLE};
    private static final int HANDS = 2;
    private static final int SAME_HAND = 255;
    private static final int LEFT = 1;
    private static final int GIVEN = -2;
    /** Newer versions have other beings that fall apart, too. */
    private static final MethodHandle SPLIT = Constructors.of(
            MethodType.methodType(SlimeSplitEvent.class, Entity.class, int.class));
    private static final MethodHandle DESTROYED = Constructors.of(MethodType.methodType(
            VehicleDestroyEvent.class, Vehicle.class, DamageSource.class, Entity.class));
    private static final MethodHandle AFFLICTED = Constructors.of(MethodType.methodType(EntityPotionEffectEvent.class,
            LivingEntity.class, PotionEffect.class, PotionEffect.class, Entity.class, EntityPotionEffectEvent.Cause.class,
            EntityPotionEffectEvent.Action.class, boolean.class));

    private DetailEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.PlayerSettings.NUMBER, DetailEvents::adjusted, PlayerLocaleChangeEvent.class,
                PlayerChangedMainHandEvent.class);
        bridge.on(Events.PlayerChunk.NUMBER, DetailEvents::seen, PlayerChunkLoadEvent.class, PlayerChunkUnloadEvent.class);
        bridge.on(Events.Shatter.NUMBER, DetailEvents::burst, PlayerEggThrowEvent.class, ThrownEggHatchEvent.class,
                ExpBottleEvent.class);
        bridge.on(Events.EntityShear.NUMBER, DetailEvents::sheared, PlayerShearEntityEvent.class, BlockShearEntityEvent.class);
        bridge.on(Events.Animal.NUMBER, DetailEvents::kept, SheepDyeWoolEvent.class, SheepRegrowWoolEvent.class,
                EntityEnterLoveModeEvent.class, EntityBreedEvent.class);
        bridge.on(Events.EntityTransform.NUMBER, DetailEvents::transformed, SlimeSplitEvent.class, EntityTransformEvent.class);
        bridge.on(Events.VehicleDestroy.NUMBER, DetailEvents::destroyed, VehicleDestroyEvent.class);
        bridge.on(Events.EntityPlace.NUMBER, DetailEvents::set, EntityPlaceEvent.class);
        bridge.on(Events.ItemWear.NUMBER, DetailEvents::worn, PlayerItemDamageEvent.class, PlayerItemBreakEvent.class,
                PlayerItemMendEvent.class);
        bridge.on(Events.PlayerExperience.NUMBER, DetailEvents::learned, PlayerPickupExperienceEvent.class,
                PlayerExpChangeEvent.class, PlayerLevelChangeEvent.class);
        bridge.on(Events.EntityEffect.NUMBER, DetailEvents::afflicted, EntityPotionEffectEvent.class);
        bridge.on(Events.Cloud.NUMBER, DetailEvents::clouded, LingeringPotionSplashEvent.class,
                AreaEffectCloudApplyEvent.class);
        bridge.on(Events.PlayerSwing.NUMBER, DetailEvents::swung, PlayerAnimationEvent.class);
        bridge.on(Events.ItemFate.NUMBER, DetailEvents::merged, ItemMergeEvent.class, ItemDespawnEvent.class);
        bridge.on(Events.EntityPose.NUMBER, DetailEvents::posed, EntityToggleGlideEvent.class, EntityToggleSwimEvent.class);
        bridge.on(Events.ClientState.NUMBER, DetailEvents::told, PlayerClientLoadedWorldEvent.class,
                PlayerResourcePackStatusEvent.class);
        bridge.always(Events.ClientState.NUMBER); // the host keeps what becomes of resource packs
        bridge.on(Events.PlayerBedLeave.NUMBER, DetailEvents::rose, PlayerBedLeaveEvent.class);
        bridge.on(Events.EntityPush.NUMBER, DetailEvents::pushed, EntityKnockbackEvent.class,
                org.bukkit.event.entity.EntityKnockbackEvent.class);
        bridge.on(Events.PlayerJump.NUMBER, DetailEvents::jumped, PlayerJumpEvent.class);
        bridge.on(Events.GearChange.NUMBER, DetailEvents::dressed, PlayerArmorChangeEvent.class,
                EntityEquipmentChangedEvent.class);
        bridge.on(Events.PlayerSpawnPlace.NUMBER, DetailEvents::settled, PlayerSpawnLocationEvent.class);
        bridge.on(Events.PlayerVelocity.NUMBER, DetailEvents::hurled, PlayerVelocityEvent.class);
    }

    private static void adjusted(Events.PlayerSettings e) {
        HostPlayer player = Wire.player(e.p());
        if (e.hand() != SAME_HAND) {
            EventBridge.call(e, new PlayerChangedMainHandEvent(player, e.hand() == LEFT ? MainHand.LEFT : MainHand.RIGHT));
        }
        if (!e.locale().isEmpty()) {
            EventBridge.call(e, new PlayerLocaleChangeEvent(player, e.locale()));
        }
    }

    private static void seen(Events.PlayerChunk e) {
        HostPlayer player = Wire.player(e.p());
        Chunk chunk = Wire.world(e.w()).getChunkAt(e.x(), e.z());
        EventBridge.call(e, e.on() ? new PlayerChunkLoadEvent(chunk, player) : new PlayerChunkUnloadEvent(chunk, player));
    }

    /** Instead of the usual event for items. The item is only there for the handlers. */
    @SuppressWarnings("deprecation")
    static void arrowTaken(Events.EntityPickupItem e) {
        Player player = Wire.player(e.id());
        AbstractArrow arrow = Wire.entity(e.arrow(), AbstractArrow.class);
        PlayerPickupArrowEvent event = new PlayerPickupArrowEvent(player, Wire.entity(e.it(), org.bukkit.entity.Item.class), arrow);
        boolean taken = EventBridge.call(e, event);
        if (taken && !event.getFlyAtPlayer()) {
            Pickups.vanish(arrow);
        } else if (!taken && event.getFlyAtPlayer()) {
            Pickups.fly(player, arrow, 1);
        }
    }

    private static void burst(Events.Shatter e) {
        if (Wire.entity(e.id()) instanceof ThrownExpBottle bottle) {
            if (!EventBridge.hasListener(ExpBottleEvent.getHandlerList())) {
                return;
            }
            ExpBottleEvent event = new ExpBottleEvent(bottle, Wire.entity(e.hit()),
                    Wire.block(bottle, e.block()), Wire.face(e.face()), e.n());
            event.setShowEffect(e.on());
            EventBridge.call(e, event);
            if (event.getExperience() != e.n()) {
                e.n(event.getExperience());
            }
            if (event.getShowEffect() != e.on()) {
                e.on(event.getShowEffect());
            }
            return;
        }
        Egg egg = Wire.entity(e.id(), Egg.class);
        EntityType usual = Registries.ENTITIES.get(e.kind());
        EntityType kind = usual;
        boolean hatches = e.on();
        int chicks = e.n();
        if (e.p() != Entities.NOBODY && EventBridge.hasListener(PlayerEggThrowEvent.getHandlerList())) {
            PlayerEggThrowEvent event = new PlayerEggThrowEvent(Wire.player(e.p()), egg, hatches, (byte) chicks, kind);
            EventBridge.call(e, event);
            chicks = event.getNumHatches();
            hatches = event.isHatching();
            kind = event.getHatchingType();
        }
        if (EventBridge.hasListener(ThrownEggHatchEvent.getHandlerList())) {
            ThrownEggHatchEvent event = new ThrownEggHatchEvent(egg, hatches, (byte) chicks, kind);
            EventBridge.call(e, event);
            chicks = event.getNumHatches();
            hatches = event.isHatching();
            kind = event.getHatchingType();
        }
        if (chicks != e.n()) {
            e.n(chicks);
        }
        if (hatches != e.on()) {
            e.on(hatches);
        }
        if (kind != usual) {
            e.kind(Registries.ENTITIES.of(kind));
        }
    }

    private static void sheared(Events.EntityShear e) {
        Entity entity = Wire.entity(e.id(), Entity.class);
        List<ItemStack> drops = Wire.items(e.drops());
        List<ItemStack> left;
        if (e.p() == Entities.NOBODY) {
            BlockShearEntityEvent event =
                    new BlockShearEntityEvent(Wire.block(entity, e.block()), entity, Wire.item(e.tool()), drops);
            EventBridge.call(e, event);
            left = event.getDrops();
        } else {
            HostPlayer player = Wire.player(e.p());
            PlayerShearEntityEvent event = new PlayerShearEntityEvent(player, entity,
                    player.getInventory().held(e.hand(), e.tool()), Wire.hand(e.hand()), drops);
            EventBridge.call(e, event);
            left = event.getDrops();
        }
        e.drops(Wire.wire(left));
    }

    private static void kept(Events.Animal e) {
        switch (Husbandry.values()[e.what()]) {
            case DYE -> {
                DyeColor color = DyeColor.values()[e.n()];
                Player by = Wire.entity(e.by()) instanceof Player player ? player : null;
                EntityDyeEvent event = Wire.entity(e.id()) instanceof Sheep sheep ? new SheepDyeWoolEvent(sheep, color, by)
                        : new EntityDyeEvent(Wire.entity(e.id()), color, by);
                if (EventBridge.call(e, event) && event.getColor() != color) {
                    e.n(event.getColor().ordinal());
                }
            }
            case REGROW -> EventBridge.call(e, new SheepRegrowWoolEvent(Wire.entity(e.id(), Sheep.class)));
            case LOVE -> {
                if (!(Wire.entity(e.id()) instanceof Animals animal)) {
                    return;
                }
                EntityEnterLoveModeEvent event = new EntityEnterLoveModeEvent(animal,
                        Wire.entity(e.by()) instanceof HumanEntity human ? human : null, e.n());
                if (EventBridge.call(e, event) && event.getTicksInLove() != e.n()) {
                    e.n(event.getTicksInLove());
                }
            }
            case BREED -> {
                EntityBreedEvent event = new EntityBreedEvent(Wire.entity(e.id(), LivingEntity.class),
                        Wire.entity(e.mother(), LivingEntity.class), Wire.entity(e.father(), LivingEntity.class),
                        Wire.entity(e.by()) instanceof LivingEntity breeder ? breeder : null, Wire.itemOrNull(e.it()), e.n());
                if (EventBridge.call(e, event) && event.getExperience() != e.n()) {
                    e.n(event.getExperience());
                }
            }
        }
    }

    private static void transformed(Events.EntityTransform e) {
        Entity entity = Wire.entity(e.id(), Entity.class);
        if (e.into().length == 0) {
            if (EventBridge.hasListener(SlimeSplitEvent.getHandlerList())) {
                SlimeSplitEvent event;
                try {
                    event = (SlimeSplitEvent) SPLIT.invokeExact(entity, e.n());
                } catch (Throwable failure) {
                    throw Failures.unchecked(failure);
                }
                if (EventBridge.call(e, event) && event.getCount() != e.n()) {
                    e.n(event.getCount());
                }
            }
            return;
        }
        EventBridge.call(e, new EntityTransformEvent(entity, Wire.entities(e.into(), Entity.class), Enums.named(
                EntityTransformEvent.TransformReason.class, e.reason(), EntityTransformEvent.TransformReason.UNKNOWN)));
    }

    private static void destroyed(Events.VehicleDestroy e) {
        Entity by = Wire.entity(e.by());
        VehicleDestroyEvent event;
        try {
            event = (VehicleDestroyEvent) DESTROYED.invokeExact(Wire.entity(e.id(), Vehicle.class),
                    DamageSources.of(DamageType.GENERIC, by, by, null), by);
        } catch (Throwable failure) {
            throw Failures.unchecked(failure);
        }
        EventBridge.call(e, event);
    }

    private static void set(Events.EntityPlace e) {
        Entity entity = Wire.entity(e.id(), Entity.class);
        EventBridge.call(e, new EntityPlaceEvent(entity, Wire.player(e.p()), Wire.block(entity, e.block()),
                Places.face(e.face()), Wire.hand(e.hand())));
    }

    private static ItemStack carried(HostPlayer player, int slot, Item item) {
        return slot < HANDS ? player.getInventory().held(slot, item) : Wire.item(item);
    }

    private static void worn(Events.ItemWear e) {
        HostPlayer player = Wire.player(e.p());
        ItemStack item = carried(player, e.slot(), e.it());
        if (e.orb() != Entities.NOBODY) {
            if (EventBridge.hasListener(PlayerItemMendEvent.getHandlerList())) {
                ExperienceOrb orb = e.orb() == GIVEN ? player.givenOrb() : Wire.entity(e.orb(), ExperienceOrb.class);
                PlayerItemMendEvent event = new PlayerItemMendEvent(player, item, GEAR[e.slot()], orb, e.points(), e.usual());
                if (EventBridge.call(e, event) && event.getRepairAmount() != e.points()) {
                    e.points(event.getRepairAmount());
                }
                if (e.orb() == GIVEN) {
                    orb.remove();
                }
            }
            return;
        }
        int points = e.points();
        if (EventBridge.hasListener(PlayerItemDamageEvent.getHandlerList())) {
            PlayerItemDamageEvent event = new PlayerItemDamageEvent(player, item, points, e.usual());
            if (!EventBridge.call(e, event)) {
                return;
            }
            if (event.getDamage() != points) {
                points = event.getDamage();
                e.points(points);
            }
        }
        if (EventBridge.hasListener(PlayerItemBreakEvent.getHandlerList()) && item.getAmount() == 1
                && item.getItemMeta() instanceof Damageable state) {
            int most = state.hasMaxDamage() ? state.getMaxDamage() : item.getType().getMaxDurability();
            if (points > 0 && state.getDamage() + points >= most) {
                Bukkit.getPluginManager().callEvent(new PlayerItemBreakEvent(player, item));
            }
        }
    }

    private static void learned(Events.PlayerExperience e) {
        HostPlayer player = Wire.player(e.p());
        switch (Learning.values()[e.what()]) {
            case ORB -> {
                if (EventBridge.hasListener(PlayerPickupExperienceEvent.getHandlerList())) {
                    EventBridge.call(e, new PlayerPickupExperienceEvent(player, Wire.entity(e.orb(), ExperienceOrb.class)));
                }
            }
            case POINTS -> {
                if (EventBridge.hasListener(PlayerExpChangeEvent.getHandlerList())) {
                    PlayerExpChangeEvent event = new PlayerExpChangeEvent(player, Wire.entity(e.orb()), e.n());
                    EventBridge.call(e, event);
                    if (event.getAmount() != e.n()) {
                        e.n(event.getAmount());
                    }
                }
            }
            case LEVEL -> {
                if (EventBridge.hasListener(PlayerLevelChangeEvent.getHandlerList())) {
                    EventBridge.call(e, new PlayerLevelChangeEvent(player, e.was(), e.n()));
                }
            }
        }
    }

    private static PotionEffect effect(EffectState state) {
        PotionEffectType type = state == null ? null : Registries.EFFECTS.get(state.type());
        return type == null ? null : HostLiving.effect(type, state.ticks(), state.amp(), state.flags());
    }

    private static void afflicted(Events.EntityEffect e) {
        PotionEffect was = effect(e.was());
        PotionEffect now = effect(e.now());
        if (was == null && now == null) {
            return;
        }
        EntityPotionEffectEvent event;
        try {
            event = (EntityPotionEffectEvent) AFFLICTED.invokeExact(Wire.entity(e.id(), LivingEntity.class), was, now,
                    Wire.entity(e.by()), Enums.named(EntityPotionEffectEvent.Cause.class, e.cause(),
                            EntityPotionEffectEvent.Cause.UNKNOWN),
                    EntityPotionEffectEvent.Action.values()[e.how()], e.replace());
        } catch (Throwable failure) {
            throw Failures.unchecked(failure);
        }
        if (EventBridge.call(e, event) && event.isOverride() != e.replace()) {
            e.replace(event.isOverride());
        }
    }

    private static void clouded(Events.Cloud e) {
        AreaEffectCloud cloud = Wire.entity(e.id(), AreaEffectCloud.class);
        if (e.potion() != Entities.NOBODY) {
            if (EventBridge.hasListener(LingeringPotionSplashEvent.getHandlerList())) {
                ThrownPotion potion = Wire.entity(e.potion(), ThrownPotion.class);
                LingeringPotionSplashEvent event = new LingeringPotionSplashEvent(potion, Wire.entity(e.hit()),
                        Wire.block(potion, e.block()), Wire.face(e.face()), cloud);
                if (EventBridge.call(e, event) && event.allowsEmptyCreation()) {
                    e.bare(true);
                }
            }
            return;
        }
        if (!EventBridge.hasListener(AreaEffectCloudApplyEvent.getHandlerList())) {
            return;
        }
        AreaEffectCloudApplyEvent event = new AreaEffectCloudApplyEvent(cloud, Wire.entities(e.near(), LivingEntity.class));
        if (EventBridge.call(e, event)) {
            int[] left = Wire.ids(event.getAffectedEntities());
            if (!Arrays.equals(left, e.near())) {
                e.near(left);
            }
        }
    }

    private static void swung(Events.PlayerSwing e) {
        EventBridge.call(e, new PlayerArmSwingEvent(Wire.player(e.p()), Wire.hand(e.hand())));
    }

    private static void merged(Events.ItemFate e) {
        org.bukkit.entity.Item item = Wire.entity(e.id(), org.bukkit.entity.Item.class);
        if (e.into() == Entities.NOBODY) {
            if (EventBridge.hasListener(ItemDespawnEvent.getHandlerList())) {
                EventBridge.call(e, new ItemDespawnEvent(item, item.getLocation()));
            }
        } else if (EventBridge.hasListener(ItemMergeEvent.getHandlerList())) {
            EventBridge.call(e, new ItemMergeEvent(item, Wire.entity(e.into(), org.bukkit.entity.Item.class)));
        }
    }

    private static void posed(Events.EntityPose e) {
        LivingEntity entity = Wire.entity(e.id(), LivingEntity.class);
        EventBridge.call(e, e.swims() ? new EntityToggleSwimEvent(entity, e.on()) : new EntityToggleGlideEvent(entity, e.on()));
    }

    private static void told(Events.ClientState e) {
        HostPlayer player = Wire.player(e.p());
        if (!e.loaded()) {
            Clients.unpacked(player, e.pack(), e.status());
        }
        EventBridge.call(e, e.loaded() ? new PlayerClientLoadedWorldEvent(player, e.late())
                : new PlayerResourcePackStatusEvent(player, e.pack(), Clients.PACKS[e.status()]));
    }

    private static void rose(Events.PlayerBedLeave e) {
        HostPlayer player = Wire.player(e.p());
        EventBridge.call(e, new PlayerBedLeaveEvent(player, Wire.block(player, e.bed()), true));
    }

    /** The event of Bukkit comes first, with the speed after the push. What it changes is what the one of Paper begins with. */
    @SuppressWarnings({"deprecation", "removal"})
    private static void pushed(Events.EntityPush e) {
        LivingEntity entity = Wire.entity(e.id(), LivingEntity.class);
        Entity by = Wire.entity(e.by());
        Vector push = Wire.vector(e.push());
        if (EventBridge.hasListener(org.bukkit.event.entity.EntityKnockbackEvent.getHandlerList())) {
            org.bukkit.event.entity.EntityKnockbackEvent.KnockbackCause cause = Enums.named(
                    org.bukkit.event.entity.EntityKnockbackEvent.KnockbackCause.class, e.cause(),
                    org.bukkit.event.entity.EntityKnockbackEvent.KnockbackCause.UNKNOWN);
            Vector was = entity.getVelocity();
            Vector then = was.clone().add(push);
            org.bukkit.event.entity.EntityKnockbackEvent event = by == null
                    ? new org.bukkit.event.entity.EntityKnockbackEvent(entity, cause, e.strength(), push.clone(), then.clone())
                    : new org.bukkit.event.entity.EntityKnockbackByEntityEvent(
                            entity, by, cause, e.strength(), push.clone(), then.clone());
            if (!EventBridge.call(e, event)) {
                return;
            }
            if (!event.getFinalKnockback().equals(then)) {
                push = event.getFinalKnockback().subtract(was);
            }
        }
        if (EventBridge.hasListener(EntityKnockbackEvent.getHandlerList())) {
            EntityKnockbackEvent.Cause cause = Enums.named(
                    EntityKnockbackEvent.Cause.class, e.cause(), EntityKnockbackEvent.Cause.UNKNOWN);
            EntityKnockbackEvent event = by == null ? new EntityKnockbackEvent(entity, cause, push)
                    : new com.destroystokyo.paper.event.entity.EntityKnockbackByEntityEvent(
                            entity, by, cause, (float) e.strength(), push);
            if (!EventBridge.call(e, event)) {
                return;
            }
            push = event.getKnockback();
        }
        if (!push.equals(Wire.vector(e.push()))) {
            e.push(new Vec(push.getX(), push.getY(), push.getZ()));
        }
    }

    private static void jumped(Events.PlayerJump e) {
        PlayerJumpEvent event = new PlayerJumpEvent(Wire.player(e.p()), Wire.location(e.from()), Wire.location(e.to()));
        if (!EventBridge.call(e, event)) {
            e.from(Places.toWire(event.getFrom()));
        }
    }

    public record Change(ItemStack oldItem, ItemStack newItem) implements EntityEquipmentChangedEvent.EquipmentChange {}

    private static void dressed(Events.GearChange e) {
        LivingEntity entity = Wire.entity(e.id(), LivingEntity.class);
        List<Integer> slots = e.slots();
        Map<EquipmentSlot, EntityEquipmentChangedEvent.EquipmentChange> changes = new EnumMap<>(EquipmentSlot.class);
        for (int i = 0; i < slots.size(); i++) {
            EquipmentSlot slot = GEAR[slots.get(i)];
            Change change = new Change(Wire.item(e.was().get(i)), Wire.item(e.now().get(i)));
            changes.put(slot, change);
            PlayerArmorChangeEvent.SlotType armor = Enums.named(PlayerArmorChangeEvent.SlotType.class, slot.name(), null);
            if (armor != null && entity instanceof Player player
                    && EventBridge.hasListener(PlayerArmorChangeEvent.getHandlerList())) {
                EventBridge.call(e, new PlayerArmorChangeEvent(player, armor, change.oldItem, change.newItem));
            }
        }
        if (EventBridge.hasListener(EntityEquipmentChangedEvent.getHandlerList())) {
            EventBridge.call(e, new EntityEquipmentChangedEvent(entity, changes));
        }
    }

    @SuppressWarnings({"deprecation", "removal"})
    private static void settled(Events.PlayerSpawnPlace e) {
        Location at = Wire.location(e.at());
        PlayerSpawnLocationEvent event = new PlayerSpawnLocationEvent(Wire.player(e.p()), at.clone());
        EventBridge.call(e, event);
        World world = event.getSpawnLocation().getWorld();
        if (world != null && !event.getSpawnLocation().equals(at)) {
            e.at(Places.toWire(event.getSpawnLocation()));
        }
    }

    private static void hurled(Events.PlayerVelocity e) {
        Vector speed = Wire.vector(e.v());
        PlayerVelocityEvent event = new PlayerVelocityEvent(Wire.player(e.p()), speed.clone());
        if (EventBridge.call(e, event) && !event.getVelocity().equals(speed)) {
            Vector now = event.getVelocity();
            e.v(new Vec(now.getX(), now.getY(), now.getZ()));
        }
    }
}
