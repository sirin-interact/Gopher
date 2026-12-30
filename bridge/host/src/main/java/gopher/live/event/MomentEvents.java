package gopher.live.event;

import gopher.gen.Events;
import gopher.live.entity.Entities;
import gopher.value.block.BlockForms;
import io.papermc.paper.event.block.BellRevealRaiderEvent;
import io.papermc.paper.event.block.DragonEggFormEvent;
import io.papermc.paper.event.entity.ElderGuardianAppearanceEvent;
import io.papermc.paper.event.entity.EntityFertilizeEggEvent;
import io.papermc.paper.event.entity.EntityToggleSitEvent;
import io.papermc.paper.event.entity.FishHookStateChangeEvent;
import io.papermc.paper.event.entity.ShulkerDuplicateEvent;
import io.papermc.paper.event.entity.TameableDeathMessageEvent;
import java.util.ArrayList;
import java.util.List;
import net.kyori.adventure.text.Component;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.entity.ElderGuardian;
import org.bukkit.entity.Entity;
import org.bukkit.entity.FishHook;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.entity.Raider;
import org.bukkit.entity.Shulker;
import org.bukkit.entity.Tameable;
import org.bukkit.event.block.BellResonateEvent;

/** Moments in the lives of beings: they sit down, lay eggs, are mourned, or a bell shows them. */
final class MomentEvents {
    private static final FishHook.HookState[] HOOKED = FishHook.HookState.values();

    private MomentEvents() {}

    static void register(EventBridge bridge) {
        bridge.<Events.ElderAppears>on(Events.ElderAppears.NUMBER, e -> EventBridge.call(e, new ElderGuardianAppearanceEvent(
                Wire.entity(e.id(), ElderGuardian.class), Wire.player(e.p()))), ElderGuardianAppearanceEvent.class);
        bridge.<Events.ShulkerSplits>on(Events.ShulkerSplits.NUMBER, e -> EventBridge.call(e, new ShulkerDuplicateEvent(
                Wire.entity(e.id(), Shulker.class), Wire.entity(e.parent(), Shulker.class))), ShulkerDuplicateEvent.class);
        bridge.on(Events.EggFertilized.NUMBER, MomentEvents::conceived, EntityFertilizeEggEvent.class);
        bridge.<Events.SitsDown>on(Events.SitsDown.NUMBER, e -> EventBridge.call(e, new EntityToggleSitEvent(
                Wire.entity(e.id(), Entity.class), e.on())), EntityToggleSitEvent.class);
        bridge.<Events.HookState>on(Events.HookState.NUMBER, e -> EventBridge.call(e, new FishHookStateChangeEvent(
                Wire.entity(e.id(), FishHook.class), HOOKED[e.now()])), FishHookStateChangeEvent.class);
        bridge.on(Events.PetMourned.NUMBER, MomentEvents::mourned, TameableDeathMessageEvent.class);
        bridge.on(Events.BellHums.NUMBER, MomentEvents::hummed, BellResonateEvent.class);
        bridge.<Events.BellReveals>on(Events.BellReveals.NUMBER, e -> EventBridge.call(e, new BellRevealRaiderEvent(
                Wire.block(e.w(), e.block()), Wire.entity(e.id(), Raider.class))), BellRevealRaiderEvent.class);
        bridge.on(Events.DragonEgg.NUMBER, MomentEvents::bequeathed, DragonEggFormEvent.class);
        if (EventBridge.exists("io.papermc.paper.event.entity.EntityConstructEvent")) {
            NewerMoments.Buildings.register(bridge);
        }
        if (EventBridge.exists("io.papermc.paper.event.entity.ItemTransportingEntitySortEvent")) {
            NewerMoments.Sorting.register(bridge);
        }
        if (EventBridge.exists("io.papermc.paper.event.entity.SulfurCubeSwallowItemEvent")) {
            NewerMoments.Meals.register(bridge);
        }
    }

    private static void conceived(Events.EggFertilized e) {
        Player breeder = Wire.entity(e.by()) instanceof Player player ? player : null;
        EntityFertilizeEggEvent event = new EntityFertilizeEggEvent(Wire.entity(e.id(), LivingEntity.class),
                Wire.entity(e.father(), LivingEntity.class), breeder, Wire.itemOrNull(e.meal()), e.xp());
        if (EventBridge.call(e, event) && event.getExperience() != e.xp()) {
            e.xp(event.getExperience());
        }
    }

    private static void mourned(Events.PetMourned e) {
        Component usual = Wire.text(e.note());
        TameableDeathMessageEvent event = new TameableDeathMessageEvent(Wire.entity(e.id(), Tameable.class), usual);
        if (EventBridge.call(e, event) && !event.deathMessage().equals(usual)) {
            e.note(Wire.text(event.deathMessage()));
        }
    }

    private static void hummed(Events.BellHums e) {
        List<LivingEntity> usual = new ArrayList<>();
        for (int id : e.shown()) {
            usual.add(Wire.entity(id, LivingEntity.class));
        }
        BellResonateEvent event = new BellResonateEvent(Wire.block(e.w(), e.block()), new ArrayList<>(usual));
        EventBridge.call(e, event);
        if (!event.getResonatedEntities().equals(usual)) {
            e.shown(event.getResonatedEntities().stream().mapToInt(Entities::idOf).toArray());
        }
    }

    private static void bequeathed(Events.DragonEgg e) {
        Block block = Wire.block(e.w(), e.block());
        BlockState egg = Wire.state(block, e.to());
        DragonEggFormEvent event = new DragonEggFormEvent(block, egg, Wire.world(e.w()).getEnderDragonBattle());
        event.setCancelled(!e.leaves());
        if (EventBridge.call(e, event)) {
            int state = BlockForms.stateOf(egg.getBlockData());
            if (state != e.to()) {
                e.to(state);
            }
        }
    }
}
