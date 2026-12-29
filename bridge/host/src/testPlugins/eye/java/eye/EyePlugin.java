package eye;

import com.destroystokyo.paper.ClientOption;
import com.destroystokyo.paper.brigadier.BukkitBrigadierCommandSource;
import com.destroystokyo.paper.event.block.AnvilDamagedEvent;
import com.destroystokyo.paper.event.brigadier.AsyncPlayerSendSuggestionsEvent;
import com.destroystokyo.paper.event.brigadier.CommandRegisteredEvent;
import com.destroystokyo.paper.event.player.PlayerAttackEntityCooldownResetEvent;
import com.destroystokyo.paper.event.player.PlayerClientOptionsChangeEvent;
import com.destroystokyo.paper.event.player.PlayerHandshakeEvent;
import com.destroystokyo.paper.event.player.PlayerLaunchProjectileEvent;
import com.destroystokyo.paper.event.player.PlayerReadyArrowEvent;
import com.destroystokyo.paper.event.player.PlayerSetSpawnEvent;
import com.destroystokyo.paper.event.server.AsyncTabCompleteEvent;
import com.destroystokyo.paper.event.server.PaperServerListPingEvent;
import com.destroystokyo.paper.event.server.ServerTickEndEvent;
import com.destroystokyo.paper.event.server.ServerTickStartEvent;
import com.mojang.brigadier.arguments.IntegerArgumentType;
import com.mojang.brigadier.builder.LiteralArgumentBuilder;
import com.mojang.brigadier.builder.RequiredArgumentBuilder;
import com.mojang.brigadier.suggestion.Suggestion;
import com.mojang.brigadier.suggestion.Suggestions;
import io.papermc.paper.entity.PlayerGiveResult;
import io.papermc.paper.event.block.PlayerShearBlockEvent;
import io.papermc.paper.event.inventory.ItemCraftedEvent;
import io.papermc.paper.event.packet.ClientTickEndEvent;
import io.papermc.paper.event.packet.UncheckedSignChangeEvent;
import io.papermc.paper.event.player.AsyncChatCommandDecorateEvent;
import io.papermc.paper.event.player.AsyncChatDecorateEvent;
import io.papermc.paper.event.player.AsyncChatEvent;
import io.papermc.paper.event.player.CartographyItemEvent;
import io.papermc.paper.event.player.ChatEvent;
import io.papermc.paper.event.player.PlayerBedFailEnterEvent;
import io.papermc.paper.event.player.PlayerChangeBeaconEffectEvent;
import io.papermc.paper.event.player.PlayerDeepSleepEvent;
import io.papermc.paper.event.player.PlayerFlowerPotManipulateEvent;
import io.papermc.paper.event.player.PlayerInventorySlotChangeEvent;
import io.papermc.paper.event.player.PlayerItemCooldownEvent;
import io.papermc.paper.event.player.PlayerLoomPatternSelectEvent;
import io.papermc.paper.event.player.PlayerPurchaseEvent;
import io.papermc.paper.event.player.PlayerStonecutterRecipeSelectEvent;
import io.papermc.paper.event.player.PlayerStopUsingItemEvent;
import io.papermc.paper.event.player.PlayerSwapWithEquipmentSlotEvent;
import io.papermc.paper.event.player.PlayerTrackEntityEvent;
import io.papermc.paper.event.player.PlayerTradeEvent;
import io.papermc.paper.event.player.PlayerUntrackEntityEvent;
import io.papermc.paper.event.player.PrePlayerAttackEntityEvent;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import org.bukkit.Input;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.damage.DamageSource;
import org.bukkit.damage.DamageType;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.enchantments.EnchantmentOffer;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.event.Cancellable;
import org.bukkit.event.Event;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.block.BlockBreakEvent;
import org.bukkit.event.entity.EntityDamageByEntityEvent;
import org.bukkit.event.entity.EntityExhaustionEvent;
import org.bukkit.event.entity.EntityRegainHealthEvent;
import org.bukkit.event.inventory.FurnaceExtractEvent;
import org.bukkit.event.inventory.PrepareAnvilEvent;
import org.bukkit.event.inventory.SmithItemEvent;
import org.bukkit.event.inventory.TradeSelectEvent;
import org.bukkit.event.player.PlayerExpCooldownChangeEvent;
import org.bukkit.event.player.PlayerFishEvent;
import org.bukkit.event.player.PlayerHarvestBlockEvent;
import org.bukkit.event.player.PlayerHideEntityEvent;
import org.bukkit.event.player.PlayerInputEvent;
import org.bukkit.event.player.PlayerPreLoginEvent;
import org.bukkit.event.player.PlayerShowEntityEvent;
import org.bukkit.event.player.PlayerSpawnChangeEvent;
import org.bukkit.event.player.PlayerStatisticIncrementEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.MenuType;
import org.bukkit.inventory.Merchant;
import org.bukkit.inventory.MerchantRecipe;
import org.bukkit.inventory.view.AnvilView;
import org.bukkit.inventory.view.EnchantmentView;
import org.bukkit.inventory.view.FurnaceView;
import org.bukkit.inventory.view.LoomView;
import org.bukkit.inventory.view.StonecutterView;
import org.bukkit.plugin.java.JavaPlugin;

/** Says once what it sees players do with themselves and in windows, and does some of it for them. */
public final class EyePlugin extends JavaPlugin implements Listener {
    private static final List<Class<? extends Event>> EVENTS = List.of(
            AnvilDamagedEvent.class, AsyncChatCommandDecorateEvent.class, AsyncChatDecorateEvent.class, AsyncChatEvent.class,
            ChatEvent.class, CommandRegisteredEvent.class, PaperServerListPingEvent.class, PlayerFishEvent.class, PlayerPreLoginEvent.class,
            ServerTickEndEvent.class, ServerTickStartEvent.class, BlockBreakEvent.class, CartographyItemEvent.class, EntityDamageByEntityEvent.class,
            EntityExhaustionEvent.class, EntityRegainHealthEvent.class, FurnaceExtractEvent.class, ItemCraftedEvent.class,
            PlayerAttackEntityCooldownResetEvent.class, PlayerBedFailEnterEvent.class, PlayerChangeBeaconEffectEvent.class,
            PlayerClientOptionsChangeEvent.class, PlayerDeepSleepEvent.class, PlayerExpCooldownChangeEvent.class,
            PlayerFlowerPotManipulateEvent.class, PlayerHarvestBlockEvent.class, PlayerHideEntityEvent.class, PlayerInputEvent.class,
            PlayerInventorySlotChangeEvent.class, PlayerItemCooldownEvent.class, PlayerLaunchProjectileEvent.class,
            PlayerLoomPatternSelectEvent.class, PlayerPurchaseEvent.class, PlayerReadyArrowEvent.class, PlayerSetSpawnEvent.class,
            PlayerShearBlockEvent.class, PlayerShowEntityEvent.class, PlayerSpawnChangeEvent.class,
            PlayerStatisticIncrementEvent.class, PlayerStonecutterRecipeSelectEvent.class, PlayerStopUsingItemEvent.class,
            PlayerSwapWithEquipmentSlotEvent.class, PrepareAnvilEvent.class, PrePlayerAttackEntityEvent.class, SmithItemEvent.class,
            PlayerTrackEntityEvent.class, PlayerUntrackEntityEvent.class, TradeSelectEvent.class, ClientTickEndEvent.class,
            PlayerHandshakeEvent.class, UncheckedSignChangeEvent.class, AsyncTabCompleteEvent.class, AsyncPlayerSendSuggestionsEvent.class);
    /** The older versions do not have these. */
    private static final List<String> NEWER = List.of("io.papermc.paper.event.player.PlayerAdvancementRevokeEvent",
            "io.papermc.paper.event.player.PlayerAdvancementCriterionRevokeEvent");

    private final Set<String> said = new HashSet<>();
    private final Set<String> refused = new HashSet<>();
    private boolean lifts;
    private int started;

    @Override
    public void onEnable() {
        List<Class<? extends Event>> events = new ArrayList<>(EVENTS);
        for (String newer : NEWER) {
            try {
                events.add(Class.forName(newer).asSubclass(Event.class));
            } catch (ClassNotFoundException e) {
                say("There is no " + newer);
            }
        }
        for (Class<? extends Event> event : events) {
            getServer().getPluginManager().registerEvent(event, this, EventPriority.NORMAL, (listener, seen) -> {
                if (event.isInstance(seen)) {
                    see(seen);
                }
            }, this);
        }
    }

    /** What command frameworks do so that clients know the words of a command. */
    private static void plants(CommandRegisteredEvent<BukkitBrigadierCommandSource> event) {
        if (event.getCommandLabel().equals("eyeplugin:eye")) {
            event.setCancelled(true);
        } else if (event.getCommandLabel().equals("eye")) {
            event.setLiteral(LiteralArgumentBuilder.<BukkitBrigadierCommandSource>literal("eye")
                    .requires(event.getBrigadierCommand())
                    .then(LiteralArgumentBuilder.<BukkitBrigadierCommandSource>literal("lift").executes(event.getBrigadierCommand()))
                    .then(LiteralArgumentBuilder.<BukkitBrigadierCommandSource>literal("secret").requires(source -> false))
                    .then(RequiredArgumentBuilder.<BukkitBrigadierCommandSource, Integer>argument("times", IntegerArgumentType.integer(1, 5))
                            .suggests(event.getBrigadierCommand()).executes(event.getBrigadierCommand())).build());
        }
    }

    /** The first makes a line louder, and the others have to see that. */
    private void speaks(Event event) {
        PlainTextComponentSerializer plain = PlainTextComponentSerializer.plainText();
        if (event instanceof AsyncChatDecorateEvent decorated) {
            decorated.result(Component.text(plain.serialize(decorated.originalMessage()) + '!'));
            say("Saw " + event.getEventName() + ' ' + name(decorated.player()) + ' ' + plain.serialize(decorated.originalMessage()));
        } else if (event instanceof AsyncChatEvent chat) {
            say("Saw AsyncChatEvent " + plain.serialize(chat.message()));
            if (plain.serialize(chat.message()).startsWith("between us")) {
                chat.viewers().remove(getServer().getConsoleSender());
            }
        }
    }

    /** What plugins do behind a proxy that writes into the host who somebody is. */
    private void greets(PlayerHandshakeEvent event) {
        String[] parts = event.getOriginalHandshake().split("///");
        say("Saw PlayerHandshakeEvent " + parts[0] + ' ' + event.getOriginalSocketAddressHostname() + ' ' + event.isCancelled());
        if (parts.length < 2) {
            return;
        }
        event.setCancelled(false);
        if (parts[1].equals("nobody")) {
            event.setFailed(true);
            event.failMessage(Component.text("the proxy does not know you"));
            return;
        }
        event.setServerHostname(parts[0]);
        event.setSocketAddressHostname(parts[1]);
        event.setUniqueId(new UUID(11, 12));
        event.setPropertiesJson("[{\"name\":\"textures\",\"value\":\"e30=\"}]");
    }

    /** The words get a tooltip on their way, and then others. */
    private static void suggests(AsyncPlayerSendSuggestionsEvent event) {
        if (!event.getBuffer().equals("/eye ti")) {
            return;
        }
        Suggestion first = event.getSuggestions().getList().getFirst();
        event.setSuggestions(Suggestions.create(event.getBuffer(), List.of(new Suggestion(event.getSuggestions().getRange(),
                first.getText() + " with " + first.getTooltip().getString()))));
    }

    private void see(Event event) {
        if (event instanceof PlayerHandshakeEvent handshake) {
            greets(handshake);
            return;
        }
        if (event instanceof AsyncTabCompleteEvent asked) {
            if (asked.getBuffer().equals("/eye ti")) {
                asked.completions(List.of(AsyncTabCompleteEvent.Completion.completion("time", Component.text("a tip"))));
                asked.setHandled(true);
            }
            return;
        }
        if (event instanceof AsyncPlayerSendSuggestionsEvent sent) {
            suggests(sent);
            return;
        }
        if (event instanceof CommandRegisteredEvent<?>) {
            @SuppressWarnings("unchecked")
            CommandRegisteredEvent<BukkitBrigadierCommandSource> registered = (CommandRegisteredEvent<BukkitBrigadierCommandSource>) event;
            plants(registered);
            return;
        }
        if (event instanceof PaperServerListPingEvent ping) {
            say("Saw a client of protocol " + ping.getClient().getProtocolVersion());
            return;
        }
        if (event instanceof AsyncChatEvent || event instanceof AsyncChatDecorateEvent) {
            speaks(event);
            return;
        }
        if (!getServer().isPrimaryThread()) {
            getLogger().severe(event.getEventName() + " comes on a wrong thread");
        }
        String text = describe(event).strip();
        boolean no = event instanceof Cancellable && refused.contains(event.getEventName());
        if (no) {
            ((Cancellable) event).setCancelled(true);
        }
        say((no ? "Refused " : "Saw ") + event.getEventName() + (text.isEmpty() ? "" : ' ' + text));
    }

    private void say(String line) {
        if (said.add(line)) {
            getLogger().info(line);
        }
    }

    private static String name(Entity entity) {
        return entity == null ? "nobody" : entity instanceof Player player ? player.getName() : entity.getType().name();
    }

    private static String keys(Input input) {
        return (input.isForward() ? "forward " : "") + (input.isJump() ? "jump " : "") + (input.isSneak() ? "sneak" : "");
    }

    private String describe(Event event) {
        return switch (event) {
            case AnvilDamagedEvent e -> e.getDamageState().name();
            case BlockBreakEvent e -> name(e.getPlayer()) + ' ' + e.getBlock().getType() + " for " + (e.getExpToDrop() > 0 ? "some" : "no");
            case PlayerFishEvent e -> e.getState() + " with " + e.getHand();
            case PlayerPreLoginEvent e -> e.getName() + ' ' + e.getResult();
            case ServerTickStartEvent e -> {
                started = e.getTickNumber();
                yield "";
            }
            case ServerTickEndEvent e -> (e.getTickNumber() == started) + " " + (e.getTickDuration() > 0) + ' ' + (e.getTimeRemaining() < 50_000_000);
            case ChatEvent e -> name(e.getPlayer()) + ' ' + PlainTextComponentSerializer.plainText().serialize(e.message());
            case SmithItemEvent e -> e.getInventory().getResult().getType() + " in slot " + e.getRawSlot() + " by " + e.getClick();
            case CartographyItemEvent e -> e.getInventory().getResult().getType() + " in slot " + e.getRawSlot() + " by " + e.getClick();
            case EntityDamageByEntityEvent e -> name(e.getEntity()) + " by " + name(e.getDamager()) + ' ' + e.getCause()
                    + " of " + name(e.getDamageSource().getCausingEntity());
            case EntityExhaustionEvent e -> e.getExhaustionReason().name();
            case EntityRegainHealthEvent e -> name(e.getEntity()) + ' ' + e.getAmount() + ' ' + e.getRegainReason();
            case FurnaceExtractEvent e -> {
                e.setExpToDrop(77);
                yield e.getItemAmount() + " " + e.getItemType() + " from " + e.getBlock().getType();
            }
            case ItemCraftedEvent e -> e.getCraftedItem().getAmount() + " " + e.getCraftedItem().getType();
            case PlayerAttackEntityCooldownResetEvent e -> name(e.getAttackedEntity());
            case PlayerBedFailEnterEvent e -> {
                e.setMessage(Component.text("no sleep for you"));
                yield e.getFailReason() + " " + e.getBed().getType() + ' ' + e.getWillExplode();
            }
            case PlayerChangeBeaconEffectEvent e -> e.getPrimary().getKey().getKey() + " and " + e.getSecondary();
            case PlayerClientOptionsChangeEvent e -> e.getLocale() + (e.hasLocaleChanged() ? " is new, " : " is old, ")
                    + e.getViewDistance() + (e.hasViewDistanceChanged() ? " is new" : " is old") + (e.hasSkinPartsChanged() ? " with other skin" : "");
            case PlayerDeepSleepEvent e -> name(e.getPlayer());
            case PlayerExpCooldownChangeEvent e -> e.getReason() + " " + e.getNewCooldown();
            case PlayerFlowerPotManipulateEvent e -> e.getItem().getType() + (e.isPlacing() ? " into " : " out of ") + e.getFlowerpot().getType();
            case PlayerHarvestBlockEvent e -> {
                e.getItemsHarvested().clear();
                e.getItemsHarvested().add(new ItemStack(Material.DIAMOND));
                yield e.getHarvestedBlock().getType() + " with " + e.getHand();
            }
            case PlayerHideEntityEvent e -> name(e.getEntity());
            case PlayerShowEntityEvent e -> name(e.getEntity());
            case PlayerTrackEntityEvent e -> name(e.getEntity());
            case PlayerUntrackEntityEvent e -> name(e.getEntity());
            case PlayerInputEvent e -> keys(e.getInput()) + " after " + keys(e.getPlayer().getCurrentInput());
            case PlayerInventorySlotChangeEvent e -> e.getSlot() + " or " + e.getRawSlot() + " from " + e.getOldItemStack().getType() + " to "
                    + e.getNewItemStack().getType();
            case PlayerItemCooldownEvent e -> e.getType() + " for " + e.getCooldown();
            case PlayerLaunchProjectileEvent e -> {
                e.setShouldConsume(false);
                yield name(e.getProjectile()) + " out of " + e.getItemStack().getType();
            }
            case PlayerLoomPatternSelectEvent e -> e.getLoomInventory().getItem(0).getType().name();
            case PlayerTradeEvent e -> name((Entity) e.getVillager()) + " sells " + e.getTrade().getResult().getType();
            case PlayerPurchaseEvent e -> {
                e.setIncreaseTradeUses(false);
                yield e.getMerchant().getRecipeCount() + " offers, sells " + e.getTrade().getResult().getType();
            }
            case PlayerReadyArrowEvent e -> e.getArrow().getType() + " for " + e.getBow().getType();
            case PlayerSetSpawnEvent e -> {
                e.setNotification(Component.text("home, sweet home"));
                yield e.getCause() + " " + (e.getLocation() == null ? "nowhere" : e.getLocation().getBlock().getType()) + ' ' + e.willNotifyPlayer();
            }
            case PlayerSpawnChangeEvent e -> e.getCause() + " " + e.isForced();
            case PlayerShearBlockEvent e -> e.getBlock().getType() + " drops " + e.getDrops().size();
            case PlayerStatisticIncrementEvent e -> e.getStatistic() + " " + (e.getMaterial() == null ? "" : e.getMaterial()) + " by "
                    + (e.getNewValue() - e.getPreviousValue());
            case PlayerStonecutterRecipeSelectEvent e -> e.getStonecuttingRecipe().getResult().getType() + " out of "
                    + e.getStonecutterInventory().getInputItem().getType();
            case PlayerStopUsingItemEvent e -> e.getItem().getType() + (e.getTicksHeldFor() > 0 ? " after a while" : " at once");
            case PlayerSwapWithEquipmentSlotEvent e -> e.getItemInHand().getType() + " in " + e.getSlot() + " for " + e.getItemToSwap().getType();
            case PrePlayerAttackEntityEvent e -> name(e.getAttacked()) + ' ' + e.willAttack();
            case PrepareAnvilEvent e -> {
                AnvilView view = e.getView();
                String cost = view.getRepairCost() + " of " + view.getMaximumRepairCost();
                if (lifts) {
                    view.setMaximumRepairCost(1000);
                    view.bypassEnchantmentLevelRestriction(true);
                }
                yield (e.getResult() == null ? "nothing" : e.getResult().getType()) + " for " + cost;
            }
            case UncheckedSignChangeEvent e -> e.getSide() + " " + PlainTextComponentSerializer.plainText().serialize(e.lines().get(1)) + ' '
                    + e.lines().size() + ' ' + e.getEditedBlockPosition().toLocation(e.getPlayer().getWorld()).getBlock().getType();
            case TradeSelectEvent e -> e.getIndex() + " of " + e.getMerchant().getRecipeCount();
            default -> "";
        };
    }

    private static Merchant shop(Component title) {
        MerchantRecipe offer = new MerchantRecipe(new ItemStack(Material.EMERALD), 5);
        offer.addIngredient(new ItemStack(Material.DIRT));
        Merchant merchant = org.bukkit.Bukkit.createMerchant(title);
        merchant.setRecipes(List.of(offer));
        return merchant;
    }

    private void opens(Player player, String what) {
        switch (what) {
            case "anvil" -> {
                AnvilView view = MenuType.ANVIL.create(player, Component.text("Made anvil"));
                view.getTopInventory().setFirstItem(new ItemStack(Material.IRON_SWORD));
                view.setMaximumRepairCost(99);
                say("Made anvil with " + view.getTopInventory().getFirstItem().getType() + " up to " + view.getMaximumRepairCost());
                view.open();
                say("Opened anvil " + (player.getOpenInventory() == view) + ' ' + view.getTopInventory().getFirstItem().getType() + " up to "
                        + view.getMaximumRepairCost());
            }
            case "chest" -> {
                var view = MenuType.GENERIC_9X2.create(player, Component.text("Made chest"));
                view.setItem(3, new ItemStack(Material.STICK, 7));
                player.openInventory(view);
                say("Opened chest " + (player.getOpenInventory() == view) + ' ' + view.getTopInventory().getSize());
            }
            case "far" -> {
                player.openInventory(MenuType.SMITHING.builder().title(Component.text("Far away")).checkReachable(true)
                        .location(player.getLocation().add(50, 0, 0)).build(player));
                say("Opened far " + player.getOpenInventory().getType());
            }
            case "merchant" -> {
                player.openInventory(MenuType.MERCHANT.builder().merchant(shop(Component.text("Shop"))).title(Component.text("Made shop"))
                        .build(player));
                say("Opened merchant " + player.getOpenInventory().getType());
            }
            case "all" -> {
                int opened = 0;
                for (MenuType menu : org.bukkit.Registry.MENU) {
                    var view = menu.typed().builder().title(Component.text("All")).build(player);
                    opened += view.getTopInventory().getSize() > 0 ? 1 : 0;
                }
                say("Made all but " + (org.bukkit.Registry.MENU.size() - opened));
            }
            default -> throw new IllegalArgumentException(what);
        }
    }

    private void looks(Player player) {
        String seen = switch (player.getOpenInventory()) {
            case EnchantmentView view -> {
                EnchantmentOffer[] offers = view.getOffers();
                String before = Arrays.stream(offers).anyMatch(offer -> offer != null) ? "offers" : "nothing";
                offers[0] = new EnchantmentOffer(Enchantment.UNBREAKING, 3, 1);
                offers[1] = null;
                view.setOffers(offers);
                yield before + ", now " + view.getOffers()[0].getEnchantment().getKey().getKey() + ' ' + (view.getOffers()[1] == null);
            }
            case FurnaceView view -> {
                view.setBurnTime(400, 800);
                view.setCookTime(100, 200);
                yield view.isBurning() + " " + view.getBurnTime() + ' ' + view.getCookTime();
            }
            case StonecutterView view -> view.getRecipeAmount() + " recipes, " + view.getRecipes().size() + " known, chosen "
                    + (view.getSelectedRecipeIndex() >= 0);
            case LoomView view -> view.getSelectablePatterns().size() + " patterns, chosen " + view.getSelectedPatternIndex();
            default -> player.getOpenInventory().getType().name();
        };
        say("Looks at " + seen);
    }

    private void acts(Player player, String what) {
        Block near = player.getLocation().add(2, 0, 0).getBlock();
        switch (what) {
            case "give" -> {
                PlayerGiveResult some = player.give(new ItemStack(Material.APPLE, 3), new ItemStack(Material.BREAD));
                PlayerGiveResult many = player.give(List.of(new ItemStack(Material.DIRT, 64 * 41)), true);
                say("Gave, left " + some.leftovers().size() + ", dropped the rest " + (many.drops().size() > 5
                        && many.leftovers().size() == many.drops().size()));
            }
            case "mine" -> say("Mined " + player.breakBlock(near) + ' ' + near.getType());
            case "break" -> say("Broke " + near.breakNaturally(new ItemStack(Material.IRON_PICKAXE), true, true));
            case "hit" -> {
                player.getWorld().getEntitiesByClass(Cow.class).forEach(player::attack);
                say("Hit");
            }
            case "heal" -> {
                player.setHealth(10);
                player.heal(3);
                say("Healed to " + player.getHealth());
            }
            case "hurt" -> {
                LivingEntity cow = player.getWorld().getEntitiesByClass(Cow.class).iterator().next();
                Entity arrow = player.getWorld().spawnArrow(new Location(player.getWorld(), 0, 200, 0), player.getLocation().getDirection(), 1, 0);
                cow.damage(1, DamageSource.builder(DamageType.ARROW).withCausingEntity(player).withDirectEntity(arrow).build());
                say("Hurt");
            }
            case "hide" -> {
                Entity cow = player.getWorld().getEntitiesByClass(Cow.class).iterator().next();
                player.hideEntity(this, cow);
                player.showEntity(this, cow);
            }
            case "options" -> say("Options " + player.getClientOption(ClientOption.VIEW_DISTANCE) + ' '
                    + player.getClientOption(ClientOption.SKIN_PARTS).hasCapeEnabled() + ' ' + player.getClientOption(ClientOption.CHAT_VISIBILITY));
            case "lift" -> lifts = true;
            case "who" -> {
                Player bob = getServer().getPlayer("Bob");
                say("Bob is " + bob.getUniqueId() + " from " + bob.getAddress().getAddress().getHostAddress() + " at "
                        + bob.getVirtualHost().getHostString() + " with " + bob.getPlayerProfile().getProperties().size());
            }
            default -> throw new IllegalArgumentException(what);
        }
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        switch (arguments[0]) {
            case "refuse" -> refused.add(arguments[1]);
            case "allow" -> refused.remove(arguments[1]);
            default -> {
                Player player = getServer().getOnlinePlayers().iterator().next();
                switch (arguments[0]) {
                    case "open" -> opens(player, arguments[1]);
                    case "look" -> looks(player);
                    default -> acts(player, arguments[0]);
                }
                return true;
            }
        }
        getLogger().info("Now to " + arguments[0] + ' ' + arguments[1]);
        return true;
    }
}
