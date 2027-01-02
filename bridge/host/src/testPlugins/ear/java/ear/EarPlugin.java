package ear;

import com.destroystokyo.paper.event.block.BeaconEffectEvent;
import com.destroystokyo.paper.event.entity.EntityKnockbackByEntityEvent;
import com.destroystokyo.paper.event.entity.EntityZapEvent;
import com.destroystokyo.paper.event.player.PlayerArmorChangeEvent;
import com.destroystokyo.paper.event.player.PlayerJumpEvent;
import com.destroystokyo.paper.event.player.PlayerPickupExperienceEvent;
import io.papermc.paper.event.entity.EntityEquipmentChangedEvent;
import io.papermc.paper.event.packet.PlayerChunkLoadEvent;
import io.papermc.paper.event.packet.PlayerChunkUnloadEvent;
import io.papermc.paper.event.player.PlayerArmSwingEvent;
import io.papermc.paper.event.player.PlayerClientLoadedWorldEvent;
import io.papermc.paper.event.player.PlayerNameEntityEvent;
import io.papermc.paper.event.player.PlayerOpenSignEvent;
import io.papermc.paper.event.player.PlayerPickBlockEvent;
import io.papermc.paper.event.player.PlayerPickEntityEvent;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import net.kyori.adventure.text.Component;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.block.BlockState;
import org.bukkit.command.BlockCommandSender;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.LightningStrike;
import org.bukkit.entity.Player;
import org.bukkit.entity.minecart.CommandMinecart;
import org.bukkit.event.Cancellable;
import org.bukkit.event.Event;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.block.BellRingEvent;
import org.bukkit.event.block.BlockReceiveGameEvent;
import org.bukkit.event.block.CauldronLevelChangeEvent;
import org.bukkit.event.block.SculkBloomEvent;
import org.bukkit.event.enchantment.EnchantItemEvent;
import org.bukkit.event.enchantment.PrepareItemEnchantEvent;
import org.bukkit.event.entity.AreaEffectCloudApplyEvent;
import org.bukkit.event.entity.CreeperPowerEvent;
import org.bukkit.event.entity.EntityBreedEvent;
import org.bukkit.event.entity.EntityDismountEvent;
import org.bukkit.event.entity.EntityEnterLoveModeEvent;
import org.bukkit.event.entity.EntityMountEvent;
import org.bukkit.event.entity.EntityPlaceEvent;
import org.bukkit.event.entity.EntityPotionEffectEvent;
import org.bukkit.event.entity.EntityTeleportEvent;
import org.bukkit.event.entity.EntityTransformEvent;
import org.bukkit.event.entity.ExpBottleEvent;
import org.bukkit.event.entity.ItemDespawnEvent;
import org.bukkit.event.entity.ItemMergeEvent;
import org.bukkit.event.entity.LingeringPotionSplashEvent;
import org.bukkit.event.entity.PigZapEvent;
import org.bukkit.event.entity.SheepDyeWoolEvent;
import org.bukkit.event.entity.SheepRegrowWoolEvent;
import org.bukkit.event.entity.SlimeSplitEvent;
import org.bukkit.event.inventory.BrewEvent;
import org.bukkit.event.inventory.BrewingStandFuelEvent;
import org.bukkit.event.inventory.FurnaceBurnEvent;
import org.bukkit.event.inventory.FurnaceSmeltEvent;
import org.bukkit.event.inventory.FurnaceStartSmeltEvent;
import org.bukkit.event.inventory.PrepareGrindstoneEvent;
import org.bukkit.event.inventory.PrepareItemCraftEvent;
import org.bukkit.event.inventory.PrepareSmithingEvent;
import org.bukkit.event.player.PlayerAnimationEvent;
import org.bukkit.event.player.PlayerBedLeaveEvent;
import org.bukkit.event.player.PlayerEditBookEvent;
import org.bukkit.event.player.PlayerEggThrowEvent;
import org.bukkit.event.player.PlayerExpChangeEvent;
import org.bukkit.event.player.PlayerItemBreakEvent;
import org.bukkit.event.player.PlayerItemDamageEvent;
import org.bukkit.event.player.PlayerItemMendEvent;
import org.bukkit.event.player.PlayerLevelChangeEvent;
import org.bukkit.event.player.PlayerPickupArrowEvent;
import org.bukkit.event.player.PlayerShearEntityEvent;
import org.bukkit.event.player.PlayerSignOpenEvent;
import org.bukkit.event.player.PlayerVelocityEvent;
import org.bukkit.event.server.ServerCommandEvent;
import org.bukkit.event.vehicle.VehicleCreateEvent;
import org.bukkit.event.vehicle.VehicleDestroyEvent;
import org.bukkit.event.weather.LightningStrikeEvent;
import org.bukkit.event.weather.ThunderChangeEvent;
import org.bukkit.event.weather.WeatherChangeEvent;
import org.bukkit.event.world.AsyncStructureGenerateEvent;
import org.bukkit.event.world.EntitiesLoadEvent;
import org.bukkit.event.world.GenericGameEvent;
import org.bukkit.event.world.PortalCreateEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.BookMeta;
import org.bukkit.plugin.java.JavaPlugin;
import org.spigotmc.event.player.PlayerSpawnLocationEvent;

/** Says once what it hears of each event, refuses some on demand and changes others. */
public final class EarPlugin extends JavaPlugin implements Listener {
    private static final List<Class<? extends Event>> EVENTS = List.of(
            AreaEffectCloudApplyEvent.class, BrewEvent.class, BrewingStandFuelEvent.class, CauldronLevelChangeEvent.class,
            EnchantItemEvent.class, EntitiesLoadEvent.class, EntityBreedEvent.class, EntityDismountEvent.class,
            EntityEnterLoveModeEvent.class, EntityEquipmentChangedEvent.class, EntityKnockbackByEntityEvent.class,
            EntityMountEvent.class, EntityPlaceEvent.class, EntityPotionEffectEvent.class, EntityTeleportEvent.class,
            EntityTransformEvent.class, ExpBottleEvent.class, FurnaceBurnEvent.class, FurnaceSmeltEvent.class,
            FurnaceStartSmeltEvent.class, ItemDespawnEvent.class, ItemMergeEvent.class, LingeringPotionSplashEvent.class,
            PlayerAnimationEvent.class, PlayerArmorChangeEvent.class, PlayerBedLeaveEvent.class, PlayerChunkLoadEvent.class,
            PlayerChunkUnloadEvent.class, PlayerClientLoadedWorldEvent.class, PlayerEggThrowEvent.class,
            PlayerExpChangeEvent.class, PlayerItemBreakEvent.class, PlayerItemDamageEvent.class, PlayerItemMendEvent.class,
            PlayerJumpEvent.class, PlayerLevelChangeEvent.class, PlayerOpenSignEvent.class, PlayerPickupArrowEvent.class,
            PlayerPickupExperienceEvent.class, PlayerShearEntityEvent.class, PlayerSignOpenEvent.class,
            PlayerSpawnLocationEvent.class, PlayerVelocityEvent.class, PortalCreateEvent.class, PrepareGrindstoneEvent.class,
            PrepareItemCraftEvent.class, PrepareItemEnchantEvent.class, PrepareSmithingEvent.class, SheepDyeWoolEvent.class,
            SheepRegrowWoolEvent.class, SlimeSplitEvent.class, ThunderChangeEvent.class, VehicleCreateEvent.class,
            BlockReceiveGameEvent.class, CreeperPowerEvent.class, EntityZapEvent.class, GenericGameEvent.class,
            LightningStrikeEvent.class, SculkBloomEvent.class, ServerCommandEvent.class,
            VehicleDestroyEvent.class, WeatherChangeEvent.class, AsyncStructureGenerateEvent.class,
            BeaconEffectEvent.class, BellRingEvent.class, PlayerEditBookEvent.class, PlayerNameEntityEvent.class,
            PlayerPickBlockEvent.class, PlayerPickEntityEvent.class);

    private final Set<String> said = new HashSet<>();
    private final Set<String> refused = new HashSet<>();

    @Override
    public void onEnable() {
        for (Class<? extends Event> event : EVENTS) {
            getServer().getPluginManager().registerEvent(event, this, EventPriority.NORMAL, (listener, heard) -> {
                if (event.isInstance(heard)) {
                    hear(heard);
                }
            }, this);
        }
    }

    private void hear(Event event) {
        if (!getServer().isPrimaryThread()) {
            getLogger().severe(event.getEventName() + " comes on a wrong thread");
        }
        String text = describe(event).strip();
        boolean no = event instanceof Cancellable && refused.contains(event.getEventName());
        if (no) {
            ((Cancellable) event).setCancelled(true);
        }
        String line = (no ? "Refused " : "Heard ") + event.getEventName() + (text.isEmpty() ? "" : ' ' + text);
        if (said.add(line)) {
            getLogger().info(line);
        }
    }

    private static String name(Entity entity) {
        return entity == null ? "nobody" : entity instanceof Player player ? player.getName() : entity.getType().name();
    }

    private static String describe(Event event) {
        return switch (event) {
            case AreaEffectCloudApplyEvent e -> e.getAffectedEntities().size() + " in " + e.getEntity().getType();
            case BrewEvent e -> {
                e.getResults().set(0, new ItemStack(Material.HONEY_BOTTLE));
                yield e.getContents().getIngredient().getType() + " makes " + e.getResults().size();
            }
            case BrewingStandFuelEvent e -> e.getFuel().getType() + " for " + e.getFuelPower();
            case CauldronLevelChangeEvent e -> name(e.getEntity()) + ' ' + e.getReason() + ' ' + e.getNewState().getType();
            case EnchantItemEvent e -> {
                e.setExpLevelCost(e.getExpLevelCost());
                yield e.getItem().getType() + " with " + (e.getEnchantsToAdd().isEmpty() ? "nothing" : "something") + " for button "
                        + e.whichButton() + " at " + e.getEnchantBlock().getType();
            }
            case EntityBreedEvent e -> {
                e.setExperience(1);
                yield name(e.getEntity()) + " of " + name(e.getMother()) + " by " + name(e.getBreeder()) + " with " + e.getBredWith().getType();
            }
            case EntityDismountEvent e -> name(e.getEntity()) + " from " + name(e.getDismounted());
            case EntityEnterLoveModeEvent e -> name(e.getEntity()) + " by " + name(e.getHumanEntity()) + " for " + e.getTicksInLove();
            case EntityEquipmentChangedEvent e -> name(e.getEntity()) + ' ' + e.getEquipmentChanges().keySet();
            case EntityKnockbackByEntityEvent e -> name(e.getEntity()) + " by " + name(e.getHitBy()) + ' ' + e.getCause();
            case EntityMountEvent e -> name(e.getEntity()) + " on " + name(e.getMount());
            case EntityPlaceEvent e -> name(e.getPlayer()) + ' ' + name(e.getEntity()) + " on " + e.getBlockFace();
            case EntityPotionEffectEvent e -> name(e.getEntity()) + ' ' + e.getAction() + ' ' + e.getModifiedType().getKey().getKey()
                    + " by " + e.getCause() + ' ' + (e.getOldEffect() == null ? "" : "old ") + (e.getNewEffect() == null ? "" : "new");
            case EntityTeleportEvent e -> name(e.getEntity());
            case BlockReceiveGameEvent e -> e.getEvent().getKey().getKey() + " at " + e.getBlock().getType() + " by " + name(e.getEntity());
            case CreeperPowerEvent e -> name(e.getEntity()) + ' ' + e.getCause() + " by " + name(e.getLightning());
            case EntityZapEvent e -> name(e.getEntity()) + " into " + name(e.getReplacementEntity()) + " by " + name(e.getBolt())
                    + (e instanceof PigZapEvent ? " as a pig" : "");
            case GenericGameEvent e -> e.getEvent().getKey().getKey() + " by " + name(e.getEntity()) + " within " + e.getRadius()
                    + (e.getLocation().equals(e.getLocation().getBlock().getLocation()) ? " of a block" : "");
            case LightningStrikeEvent e -> e.getCause() + (e.getLightning().isEffect() ? " for show" : "")
                    + (e.getLightning().getFlashes() > 0 ? "" : " without a flash");
            case SculkBloomEvent e -> {
                e.setCharge(3);
                yield "at " + e.getBlock().getType();
            }
            case ServerCommandEvent e -> e.getCommand() + " by " + (e.getSender() instanceof BlockCommandSender block
                    ? block.getName() + " in " + block.getBlock().getType() : e.getSender() instanceof CommandMinecart ? "a minecart" : "others");
            case EntityTransformEvent e -> name(e.getEntity()) + ' ' + e.getTransformReason() + " into " + e.getTransformedEntities().size();
            case ExpBottleEvent e -> {
                e.setExperience(3);
                yield e.getExperience() + " shown " + e.getShowEffect();
            }
            case FurnaceBurnEvent e -> e.getFuel().getType() + " for " + e.getBurnTime();
            case FurnaceSmeltEvent e -> {
                String made = e.getSource().getType() + " to " + e.getResult().getType();
                e.setResult(new ItemStack(Material.GOLD_INGOT, 2));
                yield made + " by " + (e.getRecipe() == null ? "nothing" : e.getRecipe().getKey());
            }
            case FurnaceStartSmeltEvent e -> {
                int usual = e.getTotalCookTime();
                e.setTotalCookTime(5);
                yield e.getSource().getType() + " for " + usual;
            }
            case ItemDespawnEvent e -> e.getEntity().getItemStack().getType().name();
            case ItemMergeEvent e -> e.getEntity().getItemStack().getType() + " into " + e.getTarget().getItemStack().getType();
            case LingeringPotionSplashEvent e -> name(e.getAreaEffectCloud()) + " of " + name(e.getEntity());
            case PlayerArmorChangeEvent e -> e.getPlayer().getName() + ' ' + e.getSlotType() + ' ' + e.getOldItem().getType()
                    + " to " + e.getNewItem().getType();
            case PlayerArmSwingEvent e -> e.getPlayer().getName() + ' ' + e.getHand();
            case PlayerBedLeaveEvent e -> e.getPlayer().getName() + ' ' + e.getBed().getType();
            case PlayerEggThrowEvent e -> {
                e.setHatching(true);
                e.setNumHatches((byte) 2);
                e.setHatchingType(EntityType.PIG);
                yield e.getPlayer().getName();
            }
            case PlayerExpChangeEvent e -> {
                int points = e.getAmount();
                e.setAmount(points * 2);
                yield e.getPlayer().getName() + ' ' + points + " from " + name(e.getSource());
            }
            case PlayerItemBreakEvent e -> e.getPlayer().getName() + ' ' + e.getBrokenItem().getType();
            case PlayerItemDamageEvent e -> e.getPlayer().getName() + ' ' + e.getItem().getType() + ' ' + e.getDamage();
            case PlayerItemMendEvent e -> e.getItem().getType() + " in " + e.getSlot() + " by " + e.getRepairAmount();
            case PlayerJumpEvent e -> e.getPlayer().getName();
            case PlayerLevelChangeEvent e -> e.getPlayer().getName() + " from " + e.getOldLevel() + " to " + e.getNewLevel();
            case PlayerOpenSignEvent e -> e.getPlayer().getName() + ' ' + e.getCause() + ' ' + e.getSide() + ' ' + e.getSign().getType();
            case PlayerSignOpenEvent e -> e.getPlayer().getName() + ' ' + e.getCause();
            case PlayerPickupArrowEvent e -> name(e.getPlayer()) + ' ' + name(e.getArrow()) + " as " + e.getItem().getItemStack().getType();
            case PlayerPickupExperienceEvent e -> e.getExperienceOrb().getExperience() > 0 ? "something" : "nothing";
            case PlayerShearEntityEvent e -> {
                e.setDrops(List.of(new ItemStack(Material.EMERALD)));
                yield name(e.getPlayer()) + ' ' + name(e.getEntity()) + " with " + e.getItem().getType();
            }
            case PlayerSpawnLocationEvent e -> {
                e.setSpawnLocation(e.getSpawnLocation().add(0, 5, 0));
                yield e.getPlayer().getName();
            }
            case PlayerVelocityEvent e -> e.getPlayer().getName();
            case PortalCreateEvent e -> e.getReason() + " with " + e.getBlocks().stream()
                    .map(BlockState::getType).filter(Material.NETHER_PORTAL::equals).count();
            case PrepareItemCraftEvent e -> {
                ItemStack made = e.getInventory().getResult();
                if (made != null && made.getType() == Material.STICK) {
                    e.getInventory().setResult(new ItemStack(Material.DIAMOND));
                }
                yield (made == null ? "nothing" : made.getType()) + (e.isRepair() ? " repaired" : "");
            }
            case PrepareItemEnchantEvent e -> {
                e.getOffers()[0].setCost(1);
                yield e.getItem().getType() + " with " + e.getEnchantmentBonus() + " at " + e.getEnchantBlock().getType();
            }
            case PrepareGrindstoneEvent e -> {
                String made = e.getResult() == null ? "nothing" : e.getResult().getType().name();
                e.setResult(new ItemStack(Material.EMERALD));
                yield made;
            }
            case SheepDyeWoolEvent e -> name(e.getPlayer()) + ' ' + e.getColor();
            case SlimeSplitEvent e -> {
                e.setCount(2);
                yield name(e.getEntity());
            }
            case ThunderChangeEvent e -> e.toThunderState() + " by " + e.getCause();
            case VehicleCreateEvent e -> name(e.getVehicle());
            case VehicleDestroyEvent e -> name(e.getVehicle()) + " by " + name(e.getAttacker());
            case BeaconEffectEvent e -> e.getPlayer().getName() + ' ' + e.getEffect().getType().getKey().getKey() + " first " + e.isPrimary();
            case BellRingEvent e -> name(e.getEntity()) + ' ' + e.getDirection();
            case PlayerEditBookEvent e -> {
                BookMeta made = e.getNewBookMeta();
                String text = made.getPageCount() + " pages in " + e.getSlot() + ' ' + (e.isSigning() ? "signed " + made.getTitle() : "written");
                made.addPage("by an ear");
                e.setNewBookMeta(made);
                yield text;
            }
            case PlayerNameEntityEvent e -> {
                e.setName(Component.text("Named"));
                yield name(e.getEntity()) + " by " + name(e.getPlayer());
            }
            case PlayerPickBlockEvent e -> e.getBlock().getType() + " from " + e.getSourceSlot() + " to " + e.getTargetSlot();
            case PlayerPickEntityEvent e -> name(e.getEntity()) + " from " + e.getSourceSlot() + " to " + e.getTargetSlot();
            case WeatherChangeEvent e -> e.toWeatherState() + " by " + e.getCause();
            default -> "";
        };
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        if (arguments[0].equals("strike")) {
            Location at = getServer().getOnlinePlayers().iterator().next().getLocation().add(0, 0, 12);
            LightningStrike bolt = arguments[1].equals("effect") ? at.getWorld().strikeLightningEffect(at) : at.getWorld().strikeLightning(at);
            getLogger().info("Struck " + bolt.isEffect() + ' ' + bolt.isValid() + ' ' + (bolt.getCausingPlayer() == null));
            return true;
        }
        if (arguments[0].equals("who")) {
            getLogger().info("Asked by " + sender.getName() + ' ' + sender.isOp() + ' ' + (sender instanceof BlockCommandSender));
            sender.sendMessage("You are " + sender.getName());
            return true;
        }
        if (arguments[0].equals("refuse")) {
            refused.add(arguments[1]);
        } else {
            refused.remove(arguments[1]);
        }
        getLogger().info("Now to " + arguments[0] + ' ' + arguments[1]);
        return true;
    }
}
