package gopher.live.event;

import com.destroystokyo.paper.event.inventory.PrepareResultEvent;
import gopher.gen.Cauldron;
import gopher.gen.Cooking;
import gopher.gen.EnchantOffer;
import gopher.gen.Events;
import gopher.gen.Item;
import gopher.gen.PortalReason;
import gopher.gen.Pos;
import gopher.live.Enums;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.inventory.HostView;
import gopher.live.player.HostPlayer;
import gopher.live.world.HostWorld;
import gopher.value.block.BlockForms;
import gopher.value.item.Stacks;
import io.papermc.paper.event.player.PlayerOpenSignEvent;
import io.papermc.paper.event.player.PlayerSignCommandPreprocessEvent;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.bukkit.Bukkit;
import org.bukkit.NamespacedKey;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.block.BrewingStand;
import org.bukkit.block.Sign;
import org.bukkit.block.sign.Side;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.enchantments.EnchantmentOffer;
import org.bukkit.event.block.BlockCookEvent;
import org.bukkit.event.block.CauldronLevelChangeEvent;
import org.bukkit.event.enchantment.EnchantItemEvent;
import org.bukkit.event.enchantment.PrepareItemEnchantEvent;
import org.bukkit.event.inventory.BrewEvent;
import org.bukkit.event.inventory.BrewingStandFuelEvent;
import org.bukkit.event.inventory.FurnaceBurnEvent;
import org.bukkit.event.inventory.FurnaceSmeltEvent;
import org.bukkit.event.inventory.FurnaceStartSmeltEvent;
import org.bukkit.event.inventory.PrepareGrindstoneEvent;
import org.bukkit.event.inventory.PrepareItemCraftEvent;
import org.bukkit.event.inventory.PrepareSmithingEvent;
import org.bukkit.event.player.PlayerCommandPreprocessEvent;
import org.bukkit.event.player.PlayerSignOpenEvent;
import org.bukkit.event.weather.ThunderChangeEvent;
import org.bukkit.event.weather.WeatherChangeEvent;
import org.bukkit.event.world.PortalCreateEvent;
import org.bukkit.inventory.CookingRecipe;
import org.bukkit.inventory.CraftingInventory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.view.EnchantmentView;

/** What blocks make, offer and turn into, and the weather. */
final class StationEvents {
    private static final CauldronLevelChangeEvent.ChangeReason[] POURS = Enums.table(
            CauldronLevelChangeEvent.ChangeReason.class, Cauldron.values(), CauldronLevelChangeEvent.ChangeReason.UNKNOWN);
    private static final PortalCreateEvent.CreateReason[] PORTALS = Enums.table(
            PortalCreateEvent.CreateReason.class, PortalReason.values(), PortalCreateEvent.CreateReason.FIRE);
    private static final int JUST_LOOKS = -1;

    private StationEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.Weather.NUMBER, StationEvents::weather, WeatherChangeEvent.class, ThunderChangeEvent.class);
        bridge.on(Events.PrepareResult.NUMBER, StationEvents::prepared, PrepareItemCraftEvent.class,
                PrepareResultEvent.class, PrepareSmithingEvent.class, PrepareGrindstoneEvent.class);
        bridge.on(Events.Enchant.NUMBER, StationEvents::enchanted, PrepareItemEnchantEvent.class, EnchantItemEvent.class);
        bridge.on(Events.PlayerOpenSign.NUMBER, StationEvents::signOpened, PlayerOpenSignEvent.class,
                PlayerSignOpenEvent.class);
        bridge.on(Events.Cook.NUMBER, StationEvents::cooked, FurnaceBurnEvent.class, FurnaceStartSmeltEvent.class,
                BlockCookEvent.class);
        bridge.on(Events.Brew.NUMBER, StationEvents::brewed, BrewEvent.class, BrewingStandFuelEvent.class);
        bridge.on(Events.PortalCreate.NUMBER, StationEvents::portalMade, PortalCreateEvent.class);
        bridge.on(Events.CauldronLevel.NUMBER, StationEvents::poured, CauldronLevelChangeEvent.class);
    }

    private static void weather(Events.Weather e) {
        HostWorld world = Wire.world(e.w());
        EventBridge.call(e, e.thunder()
                ? new ThunderChangeEvent(world, e.on(),
                        Enums.named(ThunderChangeEvent.Cause.class, e.cause(), ThunderChangeEvent.Cause.UNKNOWN))
                : new WeatherChangeEvent(world, e.on(),
                        Enums.named(WeatherChangeEvent.Cause.class, e.cause(), WeatherChangeEvent.Cause.UNKNOWN)));
    }

    private static void prepared(Events.PrepareResult e) {
        HostView view = Wire.player(e.p()).view(e.view());
        if (view.getTopInventory() instanceof CraftingInventory grid) {
            if (EventBridge.hasListener(PrepareItemCraftEvent.getHandlerList())) {
                EventBridge.call(e, new PrepareItemCraftEvent(grid, view, e.repair()));
            }
            return;
        }
        ItemStack made = Wire.itemOrNull(e.result());
        PrepareResultEvent event = switch (view.getTopInventory().getType()) {
            case SMITHING -> new PrepareSmithingEvent(view, made);
            case GRINDSTONE -> new PrepareGrindstoneEvent(view, made);
            default -> new PrepareResultEvent(view, made);
        };
        EventBridge.call(e, event);
        Item result = Stacks.toWire(event.getResult());
        if (!Wire.same(result, e.result())) {
            e.result(result);
        }
    }

    private static void enchanted(Events.Enchant e) {
        HostPlayer player = Wire.player(e.p());
        HostView view = player.view(e.view());
        Block table = Wire.block(player, e.block());
        if (e.button() == JUST_LOOKS) {
            if (EventBridge.hasListener(PrepareItemEnchantEvent.getHandlerList())) {
                offered(e, player, view, table);
            }
            return;
        }
        if (!EventBridge.hasListener(EnchantItemEvent.getHandlerList())) {
            return;
        }
        Map<Enchantment, Integer> given = new LinkedHashMap<>();
        for (EnchantOffer offer : e.offers()) {
            Enchantment enchantment = Registries.ENCHANTMENTS.get(offer.enchant());
            if (enchantment != null) {
                given.put(enchantment, offer.level());
            }
        }
        if (given.isEmpty()) {
            return;
        }
        EnchantmentOffer shown = ((EnchantmentView) view).getOffers()[e.button()];
        Map.Entry<Enchantment, Integer> hint = shown == null ? given.entrySet().iterator().next()
                : Map.entry(shown.getEnchantment(), shown.getEnchantmentLevel());
        EnchantItemEvent event = new EnchantItemEvent(player, view, table, Wire.item(e.it()), e.cost(),
                new LinkedHashMap<>(given), hint.getKey(), hint.getValue(), e.button());
        if (!EventBridge.call(e, event)) {
            return;
        }
        if (event.getExpLevelCost() != e.cost()) {
            e.cost(event.getExpLevelCost());
        }
        if (!event.getEnchantsToAdd().equals(given)) {
            List<EnchantOffer> now = new ArrayList<>();
            event.getEnchantsToAdd().forEach((enchantment, level) ->
                    now.add(new EnchantOffer(Registries.ENCHANTMENTS.of(enchantment), level, 0)));
            e.offers(now);
        }
    }

    private static void offered(Events.Enchant e, HostPlayer player, HostView view, Block table) {
        EnchantmentOffer[] offers = new EnchantmentOffer[e.offers().size()];
        for (int i = 0; i < offers.length; i++) {
            EnchantOffer offer = e.offers().get(i);
            Enchantment enchantment = Registries.ENCHANTMENTS.get(offer.enchant());
            offers[i] = enchantment == null || offer.cost() <= 0 ? null
                    : new EnchantmentOffer(enchantment, offer.level(), offer.cost());
        }
        PrepareItemEnchantEvent event = new PrepareItemEnchantEvent(
                player, (EnchantmentView) view, table, Wire.item(e.it()), offers, e.bonus());
        if (!EventBridge.call(e, event)) {
            return;
        }
        List<EnchantOffer> now = new ArrayList<>();
        for (EnchantmentOffer offer : event.getOffers()) {
            now.add(offer == null ? new EnchantOffer(-1, -1, 0) : new EnchantOffer(
                    Registries.ENCHANTMENTS.of(offer.getEnchantment()), offer.getEnchantmentLevel(), offer.getCost()));
        }
        e.offers(now);
    }

    /** Returns the line without its slash, or null when a plugin does not want it to run. */
    static String signCommand(int id, Pos block, boolean front, String line) {
        HostPlayer player = Wire.player(id);
        String whole = line.startsWith("/") ? line : '/' + line;
        if (EventBridge.hasListener(PlayerCommandPreprocessEvent.getHandlerList())
                && Wire.block(player, block).getState() instanceof Sign sign) {
            PlayerCommandPreprocessEvent event = new PlayerSignCommandPreprocessEvent(player, whole,
                    new HashSet<>(Live.players().online()), sign, front ? Side.FRONT : Side.BACK);
            Bukkit.getPluginManager().callEvent(event);
            if (event.isCancelled()) {
                return null;
            }
            whole = event.getMessage();
        }
        return whole.startsWith("/") ? whole.substring(1) : whole;
    }

    private static void signOpened(Events.PlayerOpenSign e) {
        HostPlayer player = Wire.player(e.p());
        if (!(Wire.block(player, e.block()).getState() instanceof Sign sign)) {
            return;
        }
        Side side = e.front() ? Side.FRONT : Side.BACK;
        if (EventBridge.hasListener(PlayerOpenSignEvent.getHandlerList())
                && !EventBridge.call(e, new PlayerOpenSignEvent(player, sign, side, Enums.named(
                        PlayerOpenSignEvent.Cause.class, e.cause(), PlayerOpenSignEvent.Cause.UNKNOWN)))) {
            return;
        }
        if (EventBridge.hasListener(PlayerSignOpenEvent.getHandlerList())) {
            EventBridge.call(e, new PlayerSignOpenEvent(player, sign, side, Enums.named(
                    PlayerSignOpenEvent.Cause.class, e.cause(), PlayerSignOpenEvent.Cause.UNKNOWN)));
        }
    }

    private static CookingRecipe<?> recipe(String name) {
        NamespacedKey key = NamespacedKey.fromString(name);
        return key != null && Bukkit.getRecipe(key) instanceof CookingRecipe<?> recipe ? recipe : null;
    }

    private static void cooked(Events.Cook e) {
        Block block = Wire.block(e.w(), e.block());
        ItemStack item = Wire.item(e.it());
        switch (Cooking.values()[e.what()]) {
            case BURN -> {
                if (!EventBridge.hasListener(FurnaceBurnEvent.getHandlerList())) {
                    return;
                }
                FurnaceBurnEvent event = new FurnaceBurnEvent(block, item, e.ticks());
                EventBridge.call(e, event);
                if (event.getBurnTime() != e.ticks()) {
                    e.ticks(event.getBurnTime());
                }
                if (event.isBurning() != e.lit()) {
                    e.lit(event.isBurning());
                }
                if (event.willConsumeFuel() != e.uses()) {
                    e.uses(event.willConsumeFuel());
                }
            }
            case START -> {
                CookingRecipe<?> recipe = recipe(e.recipe());
                if (recipe == null || !EventBridge.hasListener(FurnaceStartSmeltEvent.getHandlerList())) {
                    return;
                }
                FurnaceStartSmeltEvent event = new FurnaceStartSmeltEvent(block, item, recipe, e.ticks());
                EventBridge.call(e, event);
                if (event.getTotalCookTime() != e.ticks()) {
                    e.ticks(event.getTotalCookTime());
                }
            }
            case FINISH -> {
                if (!EventBridge.hasListener(BlockCookEvent.getHandlerList())) {
                    return;
                }
                FurnaceSmeltEvent event = new FurnaceSmeltEvent(block, item, Wire.item(e.made()), recipe(e.recipe()));
                EventBridge.call(e, event);
                Item made = Stacks.toWire(event.getResult());
                if (!Wire.same(made, e.made())) {
                    e.made(made);
                }
            }
        }
    }

    private static void brewed(Events.Brew e) {
        Block block = Wire.block(e.w(), e.block());
        if (e.fuel()) {
            if (EventBridge.hasListener(BrewingStandFuelEvent.getHandlerList())) {
                BrewingStandFuelEvent event = new BrewingStandFuelEvent(block, Wire.item(e.it()), e.power());
                EventBridge.call(e, event);
                if (event.getFuelPower() != e.power()) {
                    e.power(event.getFuelPower());
                }
                if (event.isConsuming() != e.uses()) {
                    e.uses(event.isConsuming());
                }
            }
            return;
        }
        if (!EventBridge.hasListener(BrewEvent.getHandlerList()) || !(block.getState(false) instanceof BrewingStand stand)) {
            return;
        }
        List<ItemStack> made = Wire.items(e.made());
        BrewEvent event = new BrewEvent(block, stand.getInventory(), made, e.power());
        if (EventBridge.call(e, event)) {
            List<Item> now = new ArrayList<>();
            event.getResults().forEach(bottle -> now.add(Stacks.toWire(bottle)));
            e.made(now);
        }
    }

    private static void portalMade(Events.PortalCreate e) {
        HostWorld world = Wire.world(e.w());
        List<BlockState> blocks = Wire.states(world, e.blocks());
        PortalCreateEvent event = new PortalCreateEvent(blocks, world, Wire.entity(e.by()), PORTALS[e.reason()]);
        if (EventBridge.call(e, event)) {
            List<gopher.gen.BlockSet> now = Wire.sets(event.getBlocks());
            if (!now.equals(e.blocks())) {
                e.blocks(now);
            }
        }
    }

    private static void poured(Events.CauldronLevel e) {
        Block block = Wire.block(e.w(), e.block());
        CauldronLevelChangeEvent event = new CauldronLevelChangeEvent(
                block, Wire.entity(e.by()), POURS[e.reason()], Wire.state(block, e.to()));
        if (EventBridge.call(e, event)) {
            int now = BlockForms.stateOf(event.getNewState().getBlockData());
            if (now != e.to()) {
                e.to(now);
            }
        }
    }
}
