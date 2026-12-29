package gopher.live.event;

import com.destroystokyo.paper.event.block.AnvilDamagedEvent;
import com.destroystokyo.paper.event.block.AnvilDamagedEvent.DamageState;
import gopher.gen.Click;
import gopher.gen.Events;
import gopher.gen.SlotAction;
import gopher.live.Enums;
import gopher.live.Registries;
import gopher.live.inventory.HostView;
import gopher.live.player.HostPlayer;
import gopher.live.trade.Merchants;
import gopher.value.block.BlockForms;
import io.papermc.paper.event.inventory.ItemCraftedEvent;
import io.papermc.paper.event.player.CartographyItemEvent;
import io.papermc.paper.event.player.PlayerChangeBeaconEffectEvent;
import io.papermc.paper.event.player.PlayerInventorySlotChangeEvent;
import io.papermc.paper.event.player.PlayerLoomPatternSelectEvent;
import io.papermc.paper.event.player.PlayerPurchaseEvent;
import io.papermc.paper.event.player.PlayerStonecutterRecipeSelectEvent;
import io.papermc.paper.event.player.PlayerTradeEvent;
import org.bukkit.Bukkit;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.block.banner.PatternType;
import org.bukkit.block.data.BlockData;
import org.bukkit.block.data.Directional;
import org.bukkit.entity.AbstractVillager;
import org.bukkit.event.inventory.ClickType;
import org.bukkit.event.inventory.FurnaceExtractEvent;
import org.bukkit.event.inventory.InventoryAction;
import org.bukkit.event.inventory.InventoryClickEvent;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.event.inventory.SmithItemEvent;
import org.bukkit.event.inventory.TradeSelectEvent;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.LoomInventory;
import org.bukkit.inventory.Merchant;
import org.bukkit.inventory.MerchantRecipe;
import org.bukkit.inventory.StonecutterInventory;
import org.bukkit.inventory.StonecuttingRecipe;
import org.bukkit.inventory.view.MerchantView;
import org.bukkit.potion.PotionEffectType;

/** What players choose, pay for and take in windows, and what changes in what they carry. */
final class WindowEvents {
    private static final ClickType[] CLICKS = Enums.table(ClickType.class, Click.values(), ClickType.UNKNOWN);
    private static final InventoryAction[] ACTIONS =
            Enums.table(InventoryAction.class, SlotAction.values(), InventoryAction.UNKNOWN);
    private static final int AIR = 0;

    private WindowEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.SlotChange.NUMBER, WindowEvents::changed, PlayerInventorySlotChangeEvent.class);
        bridge.on(Events.TradeDone.NUMBER, WindowEvents::traded, PlayerPurchaseEvent.class, PlayerTradeEvent.class);
        bridge.on(Events.TradeSelect.NUMBER, WindowEvents::selected, TradeSelectEvent.class);
        bridge.on(Events.TakeMade.NUMBER, WindowEvents::taken, SmithItemEvent.class, CartographyItemEvent.class);
        bridge.<Events.ItemCrafted>on(Events.ItemCrafted.NUMBER,
                e -> EventBridge.call(e, new ItemCraftedEvent(Wire.player(e.p()), Wire.item(e.it()))), ItemCraftedEvent.class);
        bridge.on(Events.WindowChoice.NUMBER, WindowEvents::chosen, PlayerStonecutterRecipeSelectEvent.class,
                PlayerLoomPatternSelectEvent.class);
        bridge.on(Events.BeaconChoice.NUMBER, WindowEvents::tuned, PlayerChangeBeaconEffectEvent.class);
        bridge.on(Events.FurnaceExtract.NUMBER, WindowEvents::emptied, FurnaceExtractEvent.class);
        bridge.on(Events.AnvilWear.NUMBER, WindowEvents::worn, AnvilDamagedEvent.class);
        if (EventBridge.exists("io.papermc.paper.event.inventory.PlayerBundleItemSelectEvent")) {
            NewerWindowEvents.register(bridge);
        }
    }

    private static void changed(Events.SlotChange e) {
        PlayerInventorySlotChangeEvent event = new PlayerInventorySlotChangeEvent(
                Wire.player(e.p()), e.raw(), Wire.item(e.was()), Wire.item(e.now()));
        EventBridge.call(e, event);
        if (!event.shouldTriggerAdvancements()) {
            e.counts(false);
        }
    }

    private static void traded(Events.TradeDone e) {
        HostPlayer player = Wire.player(e.p());
        Merchant merchant = Merchants.byId(e.id());
        if (merchant == null) {
            return;
        }
        MerchantRecipe offer = Merchants.offer(e.offer(), e.id(), e.index());
        PlayerPurchaseEvent event = merchant instanceof AbstractVillager trader
                ? new PlayerTradeEvent(player, trader, offer, e.gives(), e.uses())
                : new PlayerPurchaseEvent(player, merchant, offer, e.gives(), e.uses());
        if (!EventBridge.call(e, event)) {
            return;
        }
        if (event.getTrade() != offer) {
            e.offer(Merchants.written(event.getTrade()));
        }
        if (event.isRewardingExp() != e.gives()) {
            e.gives(event.isRewardingExp());
        }
        if (event.willIncreaseTradeUses() != e.uses()) {
            e.uses(event.willIncreaseTradeUses());
        }
    }

    private static void selected(Events.TradeSelect e) {
        if (Wire.player(e.p()).view(e.view()) instanceof MerchantView view) {
            EventBridge.call(e, new TradeSelectEvent(view, e.index()));
        }
    }

    private static void taken(Events.TakeMade e) {
        HostView view = Wire.player(e.p()).view(e.view());
        InventoryType.SlotType slot = view.getSlotType(e.raw());
        ClickType click = CLICKS[e.click()];
        InventoryAction action = ACTIONS[e.action()];
        InventoryClickEvent event = view.getTopInventory().getType() == InventoryType.CARTOGRAPHY
                ? new CartographyItemEvent(view, slot, e.raw(), click, action, e.hotbar())
                : new SmithItemEvent(view, slot, e.raw(), click, action, e.hotbar());
        EventBridge.call(e, event);
    }

    private static void chosen(Events.WindowChoice e) {
        HostPlayer player = Wire.player(e.p());
        Inventory top = player.view(e.view()).getTopInventory();
        NamespacedKey name = NamespacedKey.fromString(e.choice());
        NamespacedKey now = name;
        if (top instanceof LoomInventory loom) {
            PatternType pattern = Registry.BANNER_PATTERN.get(name);
            if (pattern == null) {
                return;
            }
            PlayerLoomPatternSelectEvent event = new PlayerLoomPatternSelectEvent(player, loom, pattern);
            if (EventBridge.call(e, event)) {
                now = Registry.BANNER_PATTERN.getKey(event.getPatternType());
            }
        } else if (top instanceof StonecutterInventory table && Bukkit.getRecipe(name) instanceof StonecuttingRecipe recipe) {
            PlayerStonecutterRecipeSelectEvent event = new PlayerStonecutterRecipeSelectEvent(player, table, recipe);
            if (EventBridge.call(e, event)) {
                now = event.getStonecuttingRecipe().getKey();
            }
        }
        if (now != null && !now.equals(name)) {
            e.choice(now.toString());
        }
    }

    private static void tuned(Events.BeaconChoice e) {
        HostPlayer player = Wire.player(e.p());
        PlayerChangeBeaconEffectEvent event = new PlayerChangeBeaconEffectEvent(
                player, effect(e.primary()), effect(e.secondary()), Wire.block(player, e.block()));
        if (!EventBridge.call(e, event)) {
            return;
        }
        if (number(event.getPrimary()) != e.primary()) {
            e.primary(number(event.getPrimary()));
        }
        if (number(event.getSecondary()) != e.secondary()) {
            e.secondary(number(event.getSecondary()));
        }
        if (event.willConsumeItem() != e.uses()) {
            e.uses(event.willConsumeItem());
        }
    }

    private static PotionEffectType effect(int number) {
        return number < 0 ? null : Registries.EFFECTS.get(number);
    }

    private static int number(PotionEffectType effect) {
        return effect == null ? -1 : Registries.EFFECTS.of(effect);
    }

    private static void emptied(Events.FurnaceExtract e) {
        HostPlayer player = Wire.player(e.p());
        ItemStack item = Wire.item(e.it());
        FurnaceExtractEvent event = new FurnaceExtractEvent(player, Wire.block(player, e.block()), item, item.getAmount(), e.xp());
        EventBridge.call(e, event);
        if (event.getExpToDrop() != e.xp()) {
            e.xp(event.getExpToDrop());
        }
    }

    private static void worn(Events.AnvilWear e) {
        AnvilDamagedEvent event = new AnvilDamagedEvent(
                Wire.player(e.p()).view(e.view()), e.to() == AIR ? null : BlockForms.of(e.to()));
        DamageState usual = event.getDamageState();
        if (!EventBridge.call(e, event) || event.getDamageState() == usual) {
            return;
        }
        if (event.isBreaking()) {
            e.to(AIR);
            return;
        }
        BlockData now = event.getDamageState().getMaterial().createBlockData();
        if (now instanceof Directional turned && BlockForms.of(e.s()) instanceof Directional before) {
            turned.setFacing(before.getFacing());
        }
        e.to(BlockForms.stateOf(now));
    }
}
