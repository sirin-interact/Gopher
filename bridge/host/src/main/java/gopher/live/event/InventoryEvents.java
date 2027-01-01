package gopher.live.event;

import com.destroystokyo.paper.loottable.LootableInventory;
import com.destroystokyo.paper.loottable.LootableInventoryReplenishEvent;
import gopher.gen.Click;
import gopher.gen.Drag;
import gopher.gen.Events;
import gopher.gen.Item;
import gopher.gen.SlotAction;
import gopher.live.Enums;
import gopher.live.Live;
import gopher.live.LiveServer;
import gopher.live.inventory.AnvilTraits;
import gopher.live.inventory.HostView;
import gopher.live.player.HostPlayer;
import gopher.value.item.Stacks;
import io.papermc.paper.block.LockableTileState;
import io.papermc.paper.event.block.BlockLockCheckEvent;
import java.util.HashMap;
import java.util.Map;
import java.util.Objects;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.sound.Sound;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.block.Block;
import org.bukkit.entity.Entity;
import org.bukkit.event.Event.Result;
import org.bukkit.event.inventory.ClickType;
import org.bukkit.event.inventory.CraftItemEvent;
import org.bukkit.event.inventory.HopperInventorySearchEvent;
import org.bukkit.event.inventory.InventoryAction;
import org.bukkit.event.inventory.InventoryClickEvent;
import org.bukkit.event.inventory.InventoryCloseEvent;
import org.bukkit.event.inventory.InventoryCreativeEvent;
import org.bukkit.event.inventory.InventoryDragEvent;
import org.bukkit.event.inventory.InventoryMoveItemEvent;
import org.bukkit.event.inventory.InventoryOpenEvent;
import org.bukkit.event.inventory.InventoryPickupItemEvent;
import org.bukkit.event.inventory.PrepareAnvilEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.Recipe;
import org.bukkit.inventory.view.AnvilView;

/** What happens in windows and between containers. */
final class InventoryEvents {
    // In the order of the core.
    static final ClickType[] CLICKS = Enums.table(ClickType.class, Click.values(), ClickType.UNKNOWN);
    static final InventoryAction[] ACTIONS =
            Enums.table(InventoryAction.class, SlotAction.values(), InventoryAction.UNKNOWN);

    private static final Sound.Source[] SOURCES = Sound.Source.values();

    private InventoryEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.InventoryClick.NUMBER, InventoryEvents::clicked, InventoryClickEvent.class,
                InventoryCreativeEvent.class);
        bridge.on(Events.InventoryClose.NUMBER, InventoryEvents::closed, InventoryCloseEvent.class);
        bridge.always(Events.InventoryClose.NUMBER);
        bridge.on(Events.InventoryOpen.NUMBER, InventoryEvents::opened, InventoryOpenEvent.class);
        bridge.on(Events.LootRefill.NUMBER, InventoryEvents::refilled, LootableInventoryReplenishEvent.class);
        bridge.on(Events.BlockLock.NUMBER, InventoryEvents::unlocked, BlockLockCheckEvent.class);
        bridge.on(Events.InventoryDrag.NUMBER, InventoryEvents::dragged, InventoryDragEvent.class);
        bridge.on(Events.InventoryMoveItem.NUMBER, InventoryEvents::moved, InventoryMoveItemEvent.class);
        bridge.on(Events.InventoryPickupItem.NUMBER, InventoryEvents::sucked, InventoryPickupItemEvent.class);
        bridge.on(Events.HopperSearch.NUMBER, InventoryEvents::searched, HopperInventorySearchEvent.class);
        if (EventBridge.exists("io.papermc.paper.event.inventory.PrepareHopperTransferEvent")) {
            NewerHopperEvents.register(bridge);
        }
        bridge.on(Events.CraftItem.NUMBER, InventoryEvents::crafted, CraftItemEvent.class);
        bridge.on(Events.PrepareAnvil.NUMBER, InventoryEvents::repaired, PrepareAnvilEvent.class);
    }

    private static void clicked(Events.InventoryClick e) {
        HostPlayer player = Wire.player(e.p());
        HostView view = player.view(e.view());
        ClickType click = CLICKS[e.click()];
        InventoryClickEvent event = click == ClickType.CREATIVE
                ? new InventoryCreativeEvent(view, view.getSlotType(e.raw()), e.raw(), Wire.item(e.cursor()))
                : new InventoryClickEvent(view, view.getSlotType(e.raw()), e.raw(), click, ACTIONS[e.action()], e.hotbar());
        event.setResult(Wire.result(e.result()));
        Bukkit.getPluginManager().callEvent(event);
        int result = Wire.number(event.getResult());
        if (result != e.result()) {
            e.result(result);
        }
        if (event.isCancelled()) {
            e.cancelled(true);
        }
    }

    private static void refilled(Events.LootRefill e) {
        Object holder = e.w() < 0 ? Wire.entity(e.id(), Entity.class) : Wire.block(e.w(), e.block()).getState(false);
        if (!(holder instanceof LootableInventory inventory)) {
            return;
        }
        LootableInventoryReplenishEvent event = new LootableInventoryReplenishEvent(Wire.player(e.p()), inventory);
        event.setCancelled(!e.allowed());
        Bukkit.getPluginManager().callEvent(event);
        if (event.isCancelled() == e.allowed()) {
            e.allowed(!event.isCancelled());
        }
    }

    private static void unlocked(Events.BlockLock e) {
        Block block = Wire.block(e.w(), e.block());
        if (!(block.getState(false) instanceof LockableTileState)) {
            return;
        }
        Component said = Wire.text(e.said());
        Sound sound = Sound.sound(Key.key(e.sound()), SOURCES[e.source()], e.volume(), e.pitch());
        BlockLockCheckEvent event = new BlockLockCheckEvent(block, Wire.player(e.p()), said, sound);
        Bukkit.getPluginManager().callEvent(event);
        if (event.isUsingCustomKeyItemStack()) {
            e.key(Stacks.toWire(event.getKeyItem()));
        }
        e.verdict(Wire.number(event.getResult()));
        if (!Objects.equals(event.getLockedMessage(), said)) {
            e.said(Wire.text(event.getLockedMessage()));
        }
        Sound now = event.getLockedSound();
        if (now == null) {
            e.sound("");
        } else if (!now.equals(sound)) {
            e.sound(now.name().asString());
            e.source(now.source().ordinal());
            e.volume(now.volume());
            e.pitch(now.pitch());
        }
    }

    private static void opened(Events.InventoryOpen e) {
        InventoryOpenEvent event = new InventoryOpenEvent(Wire.player(e.p()).view(e.view()));
        EventBridge.call(e, event);
        Component title = event.titleOverride();
        if (title != null) {
            e.title(Wire.text(title));
        }
    }

    private static void closed(Events.InventoryClose e) {
        HostPlayer player = Wire.player(e.p());
        if (EventBridge.hasListener(InventoryCloseEvent.getHandlerList())) {
            InventoryCloseEvent.Reason reason = Enums.named(InventoryCloseEvent.Reason.class, e.reason(),
                    InventoryCloseEvent.Reason.UNKNOWN);
            EventBridge.call(e, new InventoryCloseEvent(player.view(e.view()), reason));
            if (reason == InventoryCloseEvent.Reason.DISCONNECT && e.view() == HostView.OWN) { // which comes after the quit
                PlayerEvents.left(player);
            }
        }
        player.closed(e.view());
    }

    private static void dragged(Events.InventoryDrag e) {
        Map<Integer, ItemStack> items = new HashMap<>();
        for (int i = 0; i < e.slots().length; i++) {
            items.put((int) e.slots()[i], Wire.item(e.items().get(i)));
        }
        InventoryDragEvent event = new InventoryDragEvent(Wire.player(e.p()).view(e.view()), Wire.itemOrNull(e.cursor()),
                Wire.item(e.old()), e.kind() == Drag.SINGLE.ordinal(), items);
        Bukkit.getPluginManager().callEvent(event);
        if (event.getResult() == Result.DENY) {
            e.cancelled(true);
            return;
        }
        Item cursor = Stacks.toWire(event.getCursor());
        if (!Wire.same(cursor, e.cursor())) {
            e.cursor(cursor);
        }
    }

    private static void moved(Events.InventoryMoveItem e) {
        InventoryMoveItemEvent event = new InventoryMoveItemEvent(Live.inventories().byId(e.from()),
                Wire.item(e.it()), Live.inventories().byId(e.to()), !e.pull());
        EventBridge.call(e, event);
        Item item = Stacks.toWire(event.getItem());
        if (!Wire.same(item, e.it())) {
            e.it(item);
        }
    }

    private static void searched(Events.HopperSearch e) {
        HopperInventorySearchEvent event = new HopperInventorySearchEvent(Live.inventories().byId(e.i()),
                e.pull() ? HopperInventorySearchEvent.ContainerType.SOURCE : HopperInventorySearchEvent.ContainerType.DESTINATION,
                Wire.block(e.w(), e.hopper()), Wire.block(e.w(), e.at()));
        EventBridge.call(e, event);
        int now = Live.inventories().numberOf(event.getInventory(), e.i());
        if (now != e.i()) {
            e.i(now);
        }
    }

    private static void sucked(Events.InventoryPickupItem e) {
        EventBridge.call(e, new InventoryPickupItemEvent(
                Live.inventories().byId(e.i()), Wire.entity(e.it(), org.bukkit.entity.Item.class)));
    }

    private static void crafted(Events.CraftItem e) {
        HostView view = Wire.player(e.p()).view(e.view());
        Recipe recipe = ((LiveServer) Bukkit.getServer()).crafted(e.recipe());
        CraftItemEvent event = new CraftItemEvent(recipe, view, view.getSlotType(0), 0, CLICKS[e.click()],
                ACTIONS[e.action()], e.hotbar());
        Bukkit.getPluginManager().callEvent(event);
        if (event.isCancelled()) {
            e.cancelled(true);
        }
    }

    private static void repaired(Events.PrepareAnvil e) {
        HostView view = Wire.player(e.p()).view(e.view());
        PrepareAnvilEvent event = new PrepareAnvilEvent((AnvilView) view, Wire.itemOrNull(e.result()));
        int[] now = AnvilTraits.ask(view, new int[] {e.cost(), e.materials(), e.most(), e.beyond() ? 1 : 0},
                () -> Bukkit.getPluginManager().callEvent(event));
        Item result = Stacks.toWire(event.getResult());
        if (!Wire.same(result, e.result())) {
            e.result(result);
        }
        if (now[0] != e.cost()) {
            e.cost(now[0]);
        }
        if (now[1] != e.materials()) {
            e.materials(now[1]);
        }
        if (now[2] != e.most()) {
            e.most(now[2]);
        }
        if (now[3] != 0 != e.beyond()) {
            e.beyond(now[3] != 0);
        }
    }
}
