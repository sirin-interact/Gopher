package gopher.live.event;

import com.destroystokyo.paper.event.block.BeaconEffectEvent;
import gopher.gen.EffectState;
import gopher.gen.Events;
import gopher.gen.Item;
import gopher.live.Registries;
import gopher.live.entity.HostLiving;
import gopher.live.player.HostPlayer;
import gopher.live.world.Places;
import gopher.synth.Constructors;
import gopher.value.item.Stacks;
import io.papermc.paper.event.block.BellRingEvent;
import io.papermc.paper.event.player.PlayerNameEntityEvent;
import io.papermc.paper.event.player.PlayerPickBlockEvent;
import io.papermc.paper.event.player.PlayerPickEntityEvent;
import io.papermc.paper.event.player.PlayerPickItemEvent;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodType;
import java.util.Objects;
import net.kyori.adventure.text.Component;
import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.event.player.PlayerEditBookEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.BookMeta;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;

/** What players pick, write and name, and the bells and beacons around them. */
final class HandEvents {
    private static final MethodHandle PICK_BLOCK = Constructors.of(MethodType.methodType(PlayerPickBlockEvent.class,
            Player.class, Block.class, ItemStack.class, boolean.class, int.class, int.class));
    private static final MethodHandle PICK_ENTITY = Constructors.of(MethodType.methodType(PlayerPickEntityEvent.class,
            Player.class, Entity.class, ItemStack.class, boolean.class, int.class, int.class));
    private static final int HOTBAR = 9;
    private static final int CARRIED = 36;
    private static final int OFF_HAND = 40;

    private HandEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.PlayerPick.NUMBER, HandEvents::picked, PlayerPickItemEvent.class, PlayerPickBlockEvent.class,
                PlayerPickEntityEvent.class);
        bridge.on(Events.BellRing.NUMBER, HandEvents::rung, org.bukkit.event.block.BellRingEvent.class, BellRingEvent.class);
        bridge.on(Events.BeaconEffect.NUMBER, HandEvents::blessed, BeaconEffectEvent.class);
        bridge.on(Events.PlayerEditBook.NUMBER, HandEvents::written, PlayerEditBookEvent.class);
        bridge.on(Events.PlayerNameEntity.NUMBER, HandEvents::named, PlayerNameEntityEvent.class);
    }

    private static void picked(Events.PlayerPick e) {
        HostPlayer player = Wire.player(e.p());
        Entity entity = Wire.entity(e.id());
        PlayerPickItemEvent event;
        try {
            event = entity == null
                    ? (PlayerPickBlockEvent) PICK_BLOCK.invokeExact((Player) player, Wire.block(player, e.block()),
                            Wire.item(e.it()), e.data(), (int) e.to(), (int) e.from())
                    : (PlayerPickEntityEvent) PICK_ENTITY.invokeExact((Player) player, entity, Wire.item(e.it()), e.data(),
                            (int) e.to(), (int) e.from());
        } catch (Throwable failure) {
            throw Failures.unchecked(failure);
        }
        if (!EventBridge.call(e, event)) {
            return;
        }
        if (event.getTargetSlot() != e.to() && event.getTargetSlot() >= 0 && event.getTargetSlot() < HOTBAR) {
            e.to((byte) event.getTargetSlot());
        }
        if (event.getSourceSlot() != e.from() && event.getSourceSlot() >= -1 && event.getSourceSlot() < CARRIED) {
            e.from((byte) event.getSourceSlot());
        }
    }

    private static void rung(Events.BellRing e) {
        EventBridge.call(e, new BellRingEvent(Wire.block(e.w(), e.block()), Places.face(e.face()), Wire.entity(e.by())));
    }

    private static void blessed(Events.BeaconEffect e) {
        PotionEffectType type = Registries.EFFECTS.get(e.now().type());
        if (type == null) {
            return;
        }
        PotionEffect usual = HostLiving.effect(type, e.now().ticks(), e.now().amp(), e.now().flags());
        BeaconEffectEvent event = new BeaconEffectEvent(Wire.block(e.w(), e.block()), usual, Wire.player(e.p()), e.primary());
        if (EventBridge.call(e, event) && !usual.equals(event.getEffect())) {
            PotionEffect now = event.getEffect();
            e.now(new EffectState(Registries.EFFECTS.of(now.getType()), now.getDuration(), now.getAmplifier(), e.now().flags()));
        }
    }

    private static void written(Events.PlayerEditBook e) {
        ItemStack old = Wire.item(e.old());
        ItemStack now = Wire.item(e.now());
        if (!(old.getItemMeta() instanceof BookMeta before) || !(now.getItemMeta() instanceof BookMeta after)) {
            return;
        }
        PlayerEditBookEvent event = new PlayerEditBookEvent(
                Wire.player(e.p()), e.slot() == OFF_HAND ? -1 : e.slot(), before, after, e.signs());
        if (!EventBridge.call(e, event)) {
            return;
        }
        if (event.isSigning() != e.signs() || !Objects.equals(event.getNewBookMeta(), now.getItemMeta())) {
            ItemStack changed = new ItemStack(event.isSigning() ? Material.WRITTEN_BOOK : Material.WRITABLE_BOOK, now.getAmount());
            changed.setItemMeta(event.getNewBookMeta());
            Item made = Stacks.toWire(changed);
            e.now(made);
            e.signs(event.isSigning());
        }
    }

    private static void named(Events.PlayerNameEntity e) {
        Component name = Wire.text(e.name());
        if (!(Wire.entity(e.id()) instanceof LivingEntity being)) {
            return;
        }
        PlayerNameEntityEvent event = new PlayerNameEntityEvent(Wire.player(e.p()), being, name, e.keeps());
        if (!EventBridge.call(e, event)) {
            return;
        }
        if (!Objects.equals(event.getName(), name)) {
            e.name(Wire.text(event.getName()));
        }
        if (event.getEntity() != being) {
            e.target(event.getEntity().getEntityId());
        }
        if (event.isPersistent() != e.keeps()) {
            e.keeps(event.isPersistent());
        }
    }
}
