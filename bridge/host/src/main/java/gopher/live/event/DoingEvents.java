package gopher.live.event;

import com.destroystokyo.paper.event.player.PlayerAttackEntityCooldownResetEvent;
import com.destroystokyo.paper.event.player.PlayerClientOptionsChangeEvent;
import com.destroystokyo.paper.event.player.PlayerLaunchProjectileEvent;
import com.destroystokyo.paper.event.player.PlayerReadyArrowEvent;
import com.destroystokyo.paper.event.player.PlayerSetSpawnEvent;
import gopher.gen.BedResult;
import gopher.gen.ClientSettings;
import gopher.gen.Events;
import gopher.gen.Item;
import gopher.gen.Loc;
import gopher.live.Enums;
import gopher.live.player.ClientOptions;
import gopher.live.player.HostInput;
import gopher.live.player.HostPlayer;
import gopher.live.player.Statistics;
import gopher.live.world.Places;
import io.papermc.paper.event.block.PlayerShearBlockEvent;
import io.papermc.paper.event.entity.EntityLoadCrossbowEvent;
import io.papermc.paper.event.packet.ClientTickEndEvent;
import io.papermc.paper.event.packet.UncheckedSignChangeEvent;
import io.papermc.paper.event.player.PlayerBedFailEnterEvent;
import io.papermc.paper.event.player.PlayerDeepSleepEvent;
import io.papermc.paper.event.player.PlayerFailMoveEvent;
import io.papermc.paper.event.player.PlayerFlowerPotManipulateEvent;
import io.papermc.paper.event.player.PlayerItemCooldownEvent;
import io.papermc.paper.event.player.PlayerItemGroupCooldownEvent;
import io.papermc.paper.event.player.PlayerShieldDisableEvent;
import io.papermc.paper.event.player.PlayerStopUsingItemEvent;
import io.papermc.paper.event.player.PlayerSwapWithEquipmentSlotEvent;
import io.papermc.paper.event.player.PlayerTrackEntityEvent;
import io.papermc.paper.event.player.PlayerUntrackEntityEvent;
import io.papermc.paper.event.player.PrePlayerAttackEntityEvent;
import io.papermc.paper.math.Position;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import net.kyori.adventure.text.Component;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.Statistic;
import org.bukkit.block.sign.Side;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Projectile;
import org.bukkit.event.entity.EntityExhaustionEvent;
import org.bukkit.event.player.PlayerExpCooldownChangeEvent;
import org.bukkit.event.player.PlayerHarvestBlockEvent;
import org.bukkit.event.player.PlayerInputEvent;
import org.bukkit.event.player.PlayerSpawnChangeEvent;
import org.bukkit.event.player.PlayerStatisticIncrementEvent;
import org.bukkit.inventory.ItemStack;

/** What players do with themselves and with what they hold. */
final class DoingEvents {
    private static final PlayerBedFailEnterEvent.FailReason[] RESTLESS = Enums.table(PlayerBedFailEnterEvent.FailReason.class,
            BedResult.values(), PlayerBedFailEnterEvent.FailReason.OTHER_PROBLEM);
    private static final PlayerFailMoveEvent.FailReason[] BLOCKED = {PlayerFailMoveEvent.FailReason.MOVED_INTO_UNLOADED_CHUNK,
        PlayerFailMoveEvent.FailReason.MOVED_TOO_QUICKLY, PlayerFailMoveEvent.FailReason.MOVED_WRONGLY,
        PlayerFailMoveEvent.FailReason.CLIPPED_INTO_BLOCK};
    /** What takes the place of somebody away has a name of its own in the older of the two events. */
    private static final String RESET = "RESET";

    private DoingEvents() {}

    static void register(EventBridge bridge) {
        bridge.<Events.PlayerInput>on(Events.PlayerInput.NUMBER,
                e -> EventBridge.call(e, new PlayerInputEvent(Wire.player(e.p()), HostInput.of(e.keys()))), PlayerInputEvent.class);
        bridge.on(Events.Tracking.NUMBER, DoingEvents::tracked, PlayerTrackEntityEvent.class, PlayerUntrackEntityEvent.class);
        bridge.on(Events.StatisticGrow.NUMBER, DoingEvents::counted, PlayerStatisticIncrementEvent.class);
        bridge.on(Events.PlayerHome.NUMBER, DoingEvents::settled, PlayerSpawnChangeEvent.class, PlayerSetSpawnEvent.class);
        bridge.<Events.DeepSleep>on(Events.DeepSleep.NUMBER,
                e -> EventBridge.call(e, new PlayerDeepSleepEvent(Wire.player(e.p()))), PlayerDeepSleepEvent.class);
        bridge.<Events.StopUsing>on(Events.StopUsing.NUMBER, e -> EventBridge.call(e,
                new PlayerStopUsingItemEvent(Wire.player(e.p()), Wire.item(e.it()), e.ticks())), PlayerStopUsingItemEvent.class);
        bridge.on(Events.Cooldown.NUMBER, DoingEvents::cooled, PlayerItemGroupCooldownEvent.class, PlayerItemCooldownEvent.class);
        bridge.on(Events.ShieldDisable.NUMBER, DoingEvents::disabled, PlayerShieldDisableEvent.class);
        bridge.<Events.ReadyArrow>on(Events.ReadyArrow.NUMBER, e -> EventBridge.call(e,
                new PlayerReadyArrowEvent(Wire.player(e.p()), Wire.item(e.bow()), Wire.item(e.arrow()))), PlayerReadyArrowEvent.class);
        bridge.on(Events.PlayerThrow.NUMBER, DoingEvents::thrown, PlayerLaunchProjectileEvent.class);
        bridge.<Events.PreAttack>on(Events.PreAttack.NUMBER, e -> EventBridge.call(e,
                new PrePlayerAttackEntityEvent(Wire.player(e.p()), Wire.entity(e.id(), Entity.class), e.can())),
                PrePlayerAttackEntityEvent.class);
        bridge.<Events.AttackReset>on(Events.AttackReset.NUMBER, e -> EventBridge.call(e, new PlayerAttackEntityCooldownResetEvent(
                Wire.player(e.p()), Wire.entity(e.id(), Entity.class), e.force())), PlayerAttackEntityCooldownResetEvent.class);
        bridge.on(Events.ClientOptions.NUMBER, DoingEvents::adjusted, PlayerClientOptionsChangeEvent.class);
        bridge.on(Events.BedFail.NUMBER, DoingEvents::restless, PlayerBedFailEnterEvent.class);
        bridge.on(Events.Harvest.NUMBER, DoingEvents::harvested, PlayerHarvestBlockEvent.class);
        bridge.on(Events.FlowerPot.NUMBER, DoingEvents::potted, PlayerFlowerPotManipulateEvent.class);
        bridge.on(Events.ShearBlock.NUMBER, DoingEvents::sheared, PlayerShearBlockEvent.class);
        bridge.on(Events.OrbPause.NUMBER, DoingEvents::sated, PlayerExpCooldownChangeEvent.class);
        bridge.on(Events.FailMove.NUMBER, DoingEvents::stopped, PlayerFailMoveEvent.class);
        bridge.<Events.GearSwap>on(Events.GearSwap.NUMBER, e -> EventBridge.call(e, new PlayerSwapWithEquipmentSlotEvent(
                Wire.player(e.p()), Wire.item(e.held()), DetailEvents.GEAR[e.slot()], Wire.item(e.worn()))), PlayerSwapWithEquipmentSlotEvent.class);
        bridge.on(Events.Exhaustion.NUMBER, DoingEvents::tired, EntityExhaustionEvent.class);
        bridge.on(Events.LoadCrossbow.NUMBER, DoingEvents::loaded, EntityLoadCrossbowEvent.class);
        bridge.<Events.ClientTick>on(Events.ClientTick.NUMBER,
                e -> EventBridge.call(e, new ClientTickEndEvent(Wire.player(e.p()))), ClientTickEndEvent.class);
        bridge.on(Events.SignText.NUMBER, DoingEvents::written, UncheckedSignChangeEvent.class);
    }

    private static void written(Events.SignText e) {
        List<Component> lines = new ArrayList<>(e.lines().size());
        e.lines().forEach(line -> lines.add(Component.text(line)));
        EventBridge.call(e, new UncheckedSignChangeEvent(Wire.player(e.p()), Position.block(e.block().x(), e.block().y(), e.block().z()),
                e.front() ? Side.FRONT : Side.BACK, Collections.unmodifiableList(lines)));
    }

    private static void tracked(Events.Tracking e) {
        HostPlayer player = Wire.player(e.p());
        Entity entity = Wire.entity(e.id());
        if (entity != null) {
            EventBridge.call(e, e.on() ? new PlayerTrackEntityEvent(player, entity) : new PlayerUntrackEntityEvent(player, entity));
        }
    }

    private static void counted(Events.StatisticGrow e) {
        HostPlayer player = Wire.player(e.p());
        Statistic statistic = Statistics.find(e.kind(), e.name());
        NamespacedKey name = NamespacedKey.fromString(e.name());
        if (statistic == null || name == null) { // the API does not have all of them
            return;
        }
        PlayerStatisticIncrementEvent event = switch (statistic.getType()) {
            case UNTYPED -> new PlayerStatisticIncrementEvent(player, statistic, e.was(), e.now());
            case ENTITY -> new PlayerStatisticIncrementEvent(player, statistic, e.was(), e.now(), Registry.ENTITY_TYPE.get(name));
            case ITEM, BLOCK -> new PlayerStatisticIncrementEvent(player, statistic, e.was(), e.now(),
                    Material.matchMaterial(e.name()));
        };
        EventBridge.call(e, event);
    }

    /** The newer event sees what the older one has decided. */
    private static void settled(Events.PlayerHome e) {
        HostPlayer player = Wire.player(e.p());
        Location place = e.at() == null ? null : Wire.location(e.at());
        boolean forced = e.forced();
        if (EventBridge.hasListener(PlayerSpawnChangeEvent.getHandlerList())) {
            PlayerSpawnChangeEvent event = new PlayerSpawnChangeEvent(player, place, forced, Enums.named(PlayerSpawnChangeEvent.Cause.class,
                    place == null ? RESET : e.cause(), PlayerSpawnChangeEvent.Cause.UNKNOWN));
            if (!EventBridge.call(e, event)) {
                return;
            }
            place = event.getNewSpawn();
            forced = event.isForced();
        }
        if (EventBridge.hasListener(PlayerSetSpawnEvent.getHandlerList())) {
            Component note = Wire.text(e.note());
            PlayerSetSpawnEvent event = new PlayerSetSpawnEvent(player, Enums.named(PlayerSetSpawnEvent.Cause.class, e.cause(),
                    PlayerSetSpawnEvent.Cause.UNKNOWN), place, forced, e.tells(), note);
            if (!EventBridge.call(e, event)) {
                return;
            }
            place = event.getLocation();
            forced = event.isForced();
            if (event.willNotifyPlayer() != e.tells()) {
                e.tells(event.willNotifyPlayer());
            }
            if (event.getNotification() != note) {
                e.note(Wire.text(event.getNotification()));
            }
        }
        Loc now = place == null ? null : Places.toWire(place);
        if (now == null ? e.at() != null : !now.equals(e.at())) {
            e.at(now);
        }
        if (forced != e.forced()) {
            e.forced(forced);
        }
    }

    private static void cooled(Events.Cooldown e) {
        HostPlayer player = Wire.player(e.p());
        NamespacedKey group = NamespacedKey.fromString(e.group());
        if (group == null) {
            return;
        }
        ItemStack item = Wire.item(e.it());
        PlayerItemGroupCooldownEvent event = item.isEmpty() ? new PlayerItemGroupCooldownEvent(player, group, e.ticks())
                : new PlayerItemCooldownEvent(player, item.getType(), group, e.ticks());
        EventBridge.call(e, event);
        if (event.getCooldown() != e.ticks()) {
            e.ticks(event.getCooldown());
        }
    }

    private static void disabled(Events.ShieldDisable e) {
        PlayerShieldDisableEvent event =
                new PlayerShieldDisableEvent(Wire.player(e.p()), Wire.entity(e.by(), Entity.class), e.ticks());
        EventBridge.call(e, event);
        if (event.getCooldown() != e.ticks()) {
            e.ticks(event.getCooldown());
        }
    }

    private static void thrown(Events.PlayerThrow e) {
        PlayerLaunchProjectileEvent event = new PlayerLaunchProjectileEvent(
                Wire.player(e.p()), Wire.item(e.it()), Wire.entity(e.id(), Projectile.class));
        EventBridge.call(e, event);
        if (event.shouldConsume() != e.uses()) {
            e.uses(event.shouldConsume());
        }
    }

    private static void adjusted(Events.ClientOptions e) {
        ClientSettings now = e.now();
        EventBridge.call(e, new PlayerClientOptionsChangeEvent(Wire.player(e.p()), ClientOptions.all(now)));
    }

    private static void restless(Events.BedFail e) {
        HostPlayer player = Wire.player(e.p());
        Component note = Wire.text(e.note());
        PlayerBedFailEnterEvent event = new PlayerBedFailEnterEvent(player, RESTLESS[e.result()], Wire.block(player, e.bed()),
                e.explodes(), note, BedActions.of(PlayerEvents.BEDS[e.result()], e.light()));
        EventBridge.call(e, event);
        if (event.getMessage() != note) {
            e.note(Wire.text(event.getMessage()));
        }
        if (event.getWillExplode() != e.explodes()) {
            e.explodes(event.getWillExplode());
        }
    }

    private static List<Item> kept(List<Item> before, List<ItemStack> now) {
        List<Item> items = Wire.wire(now);
        boolean same = items.size() == before.size();
        for (int i = 0; same && i < items.size(); i++) {
            same = Wire.same(items.get(i), before.get(i));
        }
        return same ? null : items;
    }

    private static void harvested(Events.Harvest e) {
        HostPlayer player = Wire.player(e.p());
        List<ItemStack> drops = new ArrayList<>(Wire.items(e.drops()));
        if (!EventBridge.call(e, new PlayerHarvestBlockEvent(player, Wire.block(player, e.block()), Wire.hand(e.hand()), drops))) {
            return;
        }
        List<Item> now = kept(e.drops(), drops);
        if (now != null) {
            e.drops(now);
        }
    }

    private static void sheared(Events.ShearBlock e) {
        HostPlayer player = Wire.player(e.p());
        PlayerShearBlockEvent event = new PlayerShearBlockEvent(player, Wire.block(player, e.block()), Wire.item(e.tool()),
                Wire.hand(e.hand()), new ArrayList<>(Wire.items(e.drops())));
        if (!EventBridge.call(e, event)) {
            return;
        }
        List<Item> now = kept(e.drops(), event.getDrops());
        if (now != null) {
            e.drops(now);
        }
    }

    private static void potted(Events.FlowerPot e) {
        HostPlayer player = Wire.player(e.p());
        EventBridge.call(e, new PlayerFlowerPotManipulateEvent(player, Wire.block(player, e.block()), Wire.item(e.it()), e.places()));
    }

    private static void sated(Events.OrbPause e) {
        PlayerExpCooldownChangeEvent event = new PlayerExpCooldownChangeEvent(
                Wire.player(e.p()), e.ticks(), PlayerExpCooldownChangeEvent.ChangeReason.PICKUP_ORB);
        EventBridge.call(e, event);
        if (event.getNewCooldown() != e.ticks()) {
            e.ticks(event.getNewCooldown());
        }
    }

    private static void stopped(Events.FailMove e) {
        HostPlayer player = Wire.player(e.p());
        PlayerFailMoveEvent event = new PlayerFailMoveEvent(player, BLOCKED[e.why()], e.allowed(), e.warns(),
                player.getLocation(), Wire.location(e.to()));
        EventBridge.call(e, event);
        if (event.isAllowed() != e.allowed()) {
            e.allowed(event.isAllowed());
        }
        if (event.getLogWarning() != e.warns()) {
            e.warns(event.getLogWarning());
        }
    }

    private static void tired(Events.Exhaustion e) {
        EntityExhaustionEvent event = new EntityExhaustionEvent(Wire.player(e.p()), Enums.named(
                EntityExhaustionEvent.ExhaustionReason.class, e.why(), EntityExhaustionEvent.ExhaustionReason.UNKNOWN), e.points());
        EventBridge.call(e, event);
        if (event.getExhaustion() != e.points()) {
            e.points(event.getExhaustion());
        }
    }

    private static void loaded(Events.LoadCrossbow e) {
        EntityLoadCrossbowEvent event = new EntityLoadCrossbowEvent(
                Wire.entity(e.id(), LivingEntity.class), Wire.item(e.bow()), Wire.hand(e.hand()));
        event.setConsumeItem(e.uses());
        EventBridge.call(e, event);
        if (event.shouldConsumeItem() != e.uses()) {
            e.uses(event.shouldConsumeItem());
        }
    }
}
