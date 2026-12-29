package gopher.live.event;

import gopher.gen.Events;
import gopher.gen.Unhanging;
import gopher.live.Enums;
import gopher.live.world.Places;
import gopher.synth.Constructors;
import gopher.value.damage.DamageSources;
import gopher.value.item.Stacks;
import io.papermc.paper.event.entity.EntityBreakByEntityEvent;
import io.papermc.paper.event.entity.EntityBreakEvent;
import io.papermc.paper.event.player.PlayerItemFrameChangeEvent;
import io.papermc.paper.event.player.PlayerItemFrameChangeEvent.ItemFrameChangeAction;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodType;
import org.bukkit.block.BlockFace;
import org.bukkit.damage.DamageSource;
import org.bukkit.damage.DamageType;
import org.bukkit.entity.ArmorStand;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Hanging;
import org.bukkit.entity.ItemFrame;
import org.bukkit.entity.Player;
import org.bukkit.event.entity.EntityUnleashEvent;
import org.bukkit.event.entity.EntityUnleashEvent.UnleashReason;
import org.bukkit.event.entity.PlayerLeashEntityEvent;
import org.bukkit.event.hanging.HangingBreakByEntityEvent;
import org.bukkit.event.hanging.HangingBreakEvent;
import org.bukkit.event.hanging.HangingPlaceEvent;
import org.bukkit.event.player.PlayerArmorStandManipulateEvent;
import org.bukkit.event.player.PlayerUnleashEntityEvent;
import org.bukkit.inventory.EquipmentSlot;

/** What happens to frames, paintings, armor stands and leads. */
final class OrnamentEvents {
    private static final HangingBreakEvent.RemoveCause[] UNHANGINGS = Enums.table(
            HangingBreakEvent.RemoveCause.class, Unhanging.values(), HangingBreakEvent.RemoveCause.DEFAULT);
    private static final MethodHandle HANGING_BREAK = Constructors.of(MethodType.methodType(HangingBreakByEntityEvent.class,
            Hanging.class, Entity.class, DamageSource.class, HangingBreakEvent.RemoveCause.class));
    /** Only newer versions have an event for what lies on the ground. */
    private static final boolean CUSHIONS_BREAK = has("io.papermc.paper.event.entity.EntityBreakEvent");
    private static final EquipmentSlot[] SLOTS = EquipmentSlot.values();
    private static final int NO_FACE = 255;

    private OrnamentEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.HangingPlace.NUMBER, OrnamentEvents::hung, HangingPlaceEvent.class);
        bridge.on(Events.HangingBreak.NUMBER, OrnamentEvents::unhung, HangingBreakEvent.class);
        if (CUSHIONS_BREAK) {
            Cushions.register(bridge);
        }
        bridge.on(Events.PlayerFrameChange.NUMBER, OrnamentEvents::framed, PlayerItemFrameChangeEvent.class);
        bridge.on(Events.PlayerArmorStand.NUMBER, OrnamentEvents::dressed, PlayerArmorStandManipulateEvent.class);
        bridge.on(Events.EntityLeash.NUMBER, OrnamentEvents::leashed, PlayerLeashEntityEvent.class);
        bridge.on(Events.EntityUnleash.NUMBER, OrnamentEvents::unleashed, EntityUnleashEvent.class);
    }

    private static boolean has(String event) {
        try {
            Class.forName(event, false, org.bukkit.event.Event.class.getClassLoader());
            return true;
        } catch (ClassNotFoundException e) {
            return false;
        }
    }

    private static BlockFace face(int number) {
        return number < NO_FACE ? Places.face(number) : BlockFace.SELF;
    }

    private static void hung(Events.HangingPlace e) {
        Hanging hanging = Wire.entity(e.id(), Hanging.class);
        Player player = Wire.entity(e.p()) instanceof Player someone ? someone : null;
        EventBridge.call(e, new HangingPlaceEvent(hanging, player, Wire.block(hanging, e.block()),
                face(e.face()), Wire.hand(e.hand()), Wire.item(e.it())));
    }

    private static void unhung(Events.HangingBreak e) {
        Entity by = Wire.entity(e.by());
        if (!(Wire.entity(e.id()) instanceof Hanging hanging)) {
            if (CUSHIONS_BREAK) {
                Cushions.broken(e, by);
            }
            return;
        }
        if (by == null) {
            EventBridge.call(e, new HangingBreakEvent(hanging, UNHANGINGS[e.cause()]));
            return;
        }
        DamageSource source = DamageSources.of(DamageType.GENERIC, by, by, null);
        try {
            EventBridge.call(e, (HangingBreakByEntityEvent) HANGING_BREAK.invokeExact(
                    hanging, by, source, UNHANGINGS[e.cause()]));
        } catch (Throwable failure) {
            throw Failures.unchecked(failure);
        }
    }

    private static final class Cushions {
        private static final EntityBreakEvent.RemoveCause[] CAUSES = Enums.table(
                EntityBreakEvent.RemoveCause.class, Unhanging.values(), EntityBreakEvent.RemoveCause.DEFAULT);

        static void register(EventBridge bridge) {
            bridge.on(Events.HangingBreak.NUMBER, OrnamentEvents::unhung, EntityBreakEvent.class);
        }

        static void broken(Events.HangingBreak e, Entity by) {
            Entity cushion = Wire.entity(e.id(), Entity.class);
            EntityBreakEvent.RemoveCause cause = CAUSES[e.cause()];
            EventBridge.call(e, by == null ? new EntityBreakEvent(cushion, cause)
                    : new EntityBreakByEntityEvent(cushion, by, DamageSources.of(DamageType.GENERIC, by, by, null), cause));
        }
    }

    private static void framed(Events.PlayerFrameChange e) {
        PlayerItemFrameChangeEvent event = new PlayerItemFrameChangeEvent(Wire.player(e.p()),
                Wire.entity(e.id(), ItemFrame.class), Wire.item(e.it()), ItemFrameChangeAction.values()[e.what()]);
        EventBridge.call(e, event);
        gopher.gen.Item now = Stacks.toWire(event.getItemStack());
        if (!Wire.same(now, e.it())) {
            e.it(now);
        }
    }

    private static void dressed(Events.PlayerArmorStand e) {
        EventBridge.call(e, new PlayerArmorStandManipulateEvent(Wire.player(e.p()), Wire.entity(e.id(), ArmorStand.class),
                Wire.item(e.held()), Wire.item(e.worn()), SLOTS[e.slot()], Wire.hand(e.hand())));
    }

    private static void leashed(Events.EntityLeash e) {
        EventBridge.call(e, new PlayerLeashEntityEvent(Wire.entity(e.id(), Entity.class), Wire.entity(e.holder(), Entity.class),
                Wire.player(e.p()), Wire.hand(e.hand())));
    }

    private static void unleashed(Events.EntityUnleash e) {
        Entity entity = Wire.entity(e.id(), Entity.class);
        EntityUnleashEvent event = Wire.entity(e.p()) instanceof Player player
                ? new PlayerUnleashEntityEvent(entity, player, Wire.hand(e.hand()), e.drop())
                : new EntityUnleashEvent(entity, Enums.named(UnleashReason.class, e.reason(), UnleashReason.UNKNOWN), e.drop());
        EventBridge.call(e, event);
        if (event.isDropLeash() != e.drop()) {
            e.drop(event.isDropLeash());
        }
    }
}
