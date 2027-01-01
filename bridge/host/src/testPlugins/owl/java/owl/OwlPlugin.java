package owl;

import com.destroystokyo.paper.event.block.BlockDestroyEvent;
import com.destroystokyo.paper.event.entity.EntityAddToWorldEvent;
import com.destroystokyo.paper.event.entity.EntityRemoveFromWorldEvent;
import com.destroystokyo.paper.event.entity.PreCreatureSpawnEvent;
import com.destroystokyo.paper.event.entity.PreSpawnerSpawnEvent;
import com.destroystokyo.paper.event.entity.ProjectileCollideEvent;
import com.destroystokyo.paper.event.entity.ThrownEggHatchEvent;
import com.destroystokyo.paper.event.server.ServerTickEndEvent;
import com.destroystokyo.paper.event.server.ServerTickStartEvent;
import com.destroystokyo.paper.event.server.WhitelistToggleEvent;
import io.papermc.paper.event.block.BeaconActivatedEvent;
import io.papermc.paper.event.block.BeaconDeactivatedEvent;
import io.papermc.paper.event.block.BlockBreakBlockEvent;
import io.papermc.paper.event.block.BlockBreakProgressUpdateEvent;
import io.papermc.paper.event.block.BlockFailedDispenseEvent;
import io.papermc.paper.event.block.BlockPreDispenseEvent;
import io.papermc.paper.event.block.CompostItemEvent;
import io.papermc.paper.event.block.TargetHitEvent;
import io.papermc.paper.event.entity.EntityCompostItemEvent;
import io.papermc.paper.event.entity.EntityInsideBlockEvent;
import io.papermc.paper.event.entity.EntityMoveEvent;
import io.papermc.paper.event.server.WhitelistStateUpdateEvent;
import io.papermc.paper.event.world.WorldDifficultyChangeEvent;
import io.papermc.paper.event.world.WorldGameRuleChangeEvent;
import io.papermc.paper.event.world.border.WorldBorderBoundsChangeEvent;
import io.papermc.paper.event.world.border.WorldBorderBoundsChangeFinishEvent;
import io.papermc.paper.event.world.border.WorldBorderCenterChangeEvent;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import net.kyori.adventure.text.Component;
import org.bukkit.Instrument;
import org.bukkit.Material;
import org.bukkit.Note;
import org.bukkit.Sound;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.block.data.Levelled;
import org.bukkit.block.data.type.Farmland;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Item;
import org.bukkit.entity.Player;
import org.bukkit.entity.Snowball;
import org.bukkit.event.Cancellable;
import org.bukkit.event.Event;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.block.BlockCanBuildEvent;
import org.bukkit.event.block.BlockDamageAbortEvent;
import org.bukkit.event.block.BlockDispenseArmorEvent;
import org.bukkit.event.block.BlockDispenseEvent;
import org.bukkit.event.block.BlockDropItemEvent;
import org.bukkit.event.block.BlockMultiPlaceEvent;
import org.bukkit.event.block.BlockPlaceEvent;
import org.bukkit.event.block.BrewingStartEvent;
import org.bukkit.event.block.FluidLevelChangeEvent;
import org.bukkit.event.block.MoistureChangeEvent;
import org.bukkit.event.block.NotePlayEvent;
import org.bukkit.event.block.SpongeAbsorbEvent;
import org.bukkit.event.block.TNTPrimeEvent;
import org.bukkit.event.entity.EntityAirChangeEvent;
import org.bukkit.event.entity.EntityDamageByEntityEvent;
import org.bukkit.event.entity.EntityDeathEvent;
import org.bukkit.event.entity.EntityDropItemEvent;
import org.bukkit.event.entity.EntityEvent;
import org.bukkit.event.entity.EntityPortalEnterEvent;
import org.bukkit.event.entity.EntityPortalExitEvent;
import org.bukkit.event.entity.EntityPoseChangeEvent;
import org.bukkit.event.entity.EntityRemoveEvent;
import org.bukkit.event.entity.EntityShootBowEvent;
import org.bukkit.event.entity.PlayerDeathEvent;
import org.bukkit.event.entity.PotionSplashEvent;
import org.bukkit.event.entity.VillagerAcquireTradeEvent;
import org.bukkit.event.entity.VillagerCareerChangeEvent;
import org.bukkit.event.entity.VillagerReplenishTradeEvent;
import org.bukkit.event.inventory.InventoryMoveItemEvent;
import org.bukkit.event.vehicle.VehicleBlockCollisionEvent;
import org.bukkit.event.vehicle.VehicleEntityCollisionEvent;
import org.bukkit.event.vehicle.VehicleUpdateEvent;
import org.bukkit.event.world.LootGenerateEvent;
import org.bukkit.event.world.SpawnChangeEvent;
import org.bukkit.event.world.TimeSkipEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.MerchantRecipe;
import org.bukkit.plugin.java.JavaPlugin;

/** Says once what it hears of each event, refuses some on demand and changes others. */
public final class OwlPlugin extends JavaPlugin implements Listener {
    private static final List<Class<? extends Event>> EVENTS = List.of(
            BeaconActivatedEvent.class, BeaconDeactivatedEvent.class, BlockBreakBlockEvent.class, BlockCanBuildEvent.class,
            BlockBreakProgressUpdateEvent.class, BlockDamageAbortEvent.class, BlockDestroyEvent.class, BlockDispenseEvent.class, BlockDropItemEvent.class,
            BlockFailedDispenseEvent.class, BlockPlaceEvent.class, BlockPreDispenseEvent.class, BrewingStartEvent.class,
            CompostItemEvent.class, EntityDamageByEntityEvent.class, EntityDeathEvent.class, FluidLevelChangeEvent.class,
            InventoryMoveItemEvent.class, MoistureChangeEvent.class, NotePlayEvent.class, SpongeAbsorbEvent.class,
            TNTPrimeEvent.class, com.destroystokyo.paper.event.block.TNTPrimeEvent.class, TargetHitEvent.class,
            EntityAddToWorldEvent.class, EntityRemoveEvent.class, EntityRemoveFromWorldEvent.class, EntityDropItemEvent.class,
            VillagerAcquireTradeEvent.class, VillagerReplenishTradeEvent.class, VillagerCareerChangeEvent.class,
            EntityPortalEnterEvent.class, EntityPortalExitEvent.class, PreCreatureSpawnEvent.class, VehicleBlockCollisionEvent.class,
            VehicleEntityCollisionEvent.class, VehicleUpdateEvent.class, EntityAirChangeEvent.class, EntityMoveEvent.class,
            EntityInsideBlockEvent.class, EntityPoseChangeEvent.class, ThrownEggHatchEvent.class, ProjectileCollideEvent.class,
            PotionSplashEvent.class, EntityShootBowEvent.class, ServerTickStartEvent.class, ServerTickEndEvent.class,
            TimeSkipEvent.class, SpawnChangeEvent.class, LootGenerateEvent.class, WhitelistToggleEvent.class,
            WhitelistStateUpdateEvent.class, WorldDifficultyChangeEvent.class, WorldGameRuleChangeEvent.class,
            WorldBorderBoundsChangeEvent.class, WorldBorderBoundsChangeFinishEvent.class, WorldBorderCenterChangeEvent.class);

    private static final String BREAK = "io.papermc.paper.event.entity.EntityBreakEvent";

    private final Set<String> said = new HashSet<>();
    private final Set<String> refused = new HashSet<>();
    private final Set<String> changed = new HashSet<>();

    @Override
    public void onEnable() {
        List<Class<? extends Event>> events = new ArrayList<>(EVENTS);
        try {
            events.add(Class.forName(BREAK).asSubclass(Event.class));
        } catch (ClassNotFoundException e) {
            getLogger().info("This version cannot break cushions");
        }
        for (Class<? extends Event> event : events) {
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

    private boolean changes(String event) {
        return changed.contains(event);
    }

    private static String name(Entity entity) {
        return entity == null ? "nobody" : entity instanceof Player player ? player.getName()
                : entity instanceof Item item ? item.getItemStack().getType().name() : entity.getType().name();
    }

    private static String names(List<? extends Entity> entities) {
        return entities.stream().map(OwlPlugin::name).sorted().toList().toString();
    }

    private String describe(Event event) {
        return switch (event) {
            case BeaconActivatedEvent e -> "at " + e.getBeacon().getType();
            case BlockBreakBlockEvent e -> e.getBlock().getType() + " by " + e.getSource().getType() + " with " + e.getDrops().size();
            case BlockCanBuildEvent e -> {
                String text = name(e.getPlayer()) + ' ' + e.getMaterial() + ' ' + e.isBuildable();
                if (changes("BlockCanBuildEvent")) {
                    e.setBuildable(!e.isBuildable());
                }
                yield text;
            }
            case BlockBreakProgressUpdateEvent e -> e.getEntity().getName() + ' ' + e.getBlock().getType() + ' ' + e.getProgress();
            case BlockDamageAbortEvent e -> e.getPlayer().getName() + ' ' + e.getBlock().getType() + " with " + e.getItemInHand().getType();
            case BlockDestroyEvent e -> {
                String text = e.getBlock().getType() + " to " + e.getNewState().getMaterial() + " drops " + e.willDrop();
                if (changes("BlockDestroyEvent")) {
                    e.setWillDrop(false);
                    e.setExpToDrop(9);
                }
                yield text;
            }
            case BlockDispenseArmorEvent e -> e.getItem().getType() + " on " + name(e.getTargetEntity());
            case BlockDispenseEvent e -> e.getItem().getType().name();
            case BlockDropItemEvent e -> {
                String text = e.getPlayer().getName() + ' ' + e.getBlockState().getType() + " now " + e.getBlock().getType() + ' ' + names(e.getItems());
                if (changes("BlockDropItemEvent")) {
                    e.getItems().removeIf(item -> item.getItemStack().getType() == Material.TORCH);
                    e.getItems().forEach(item -> item.setItemStack(new ItemStack(Material.EMERALD, 3)));
                }
                yield text;
            }
            case BlockFailedDispenseEvent e -> e.getBlock().getType() + " " + e.shouldPlayEffect();
            case BlockMultiPlaceEvent e -> e.getBlockPlaced().getType() + " over " + e.getReplacedBlockStates().stream()
                    .map(BlockState::getType).toList() + ' ' + e.getReplacedBlockStates().stream().map(BlockState::getBlock).distinct().count();
            case BlockPlaceEvent e -> e.getBlockPlaced().getType().name();
            case BlockPreDispenseEvent e -> e.getItemStack().getType() + " from " + e.getSlot();
            case BrewingStartEvent e -> {
                int usual = e.getBrewingTime();
                e.setBrewingTime(10);
                yield e.getSource().getType() + " for " + usual;
            }
            case EntityCompostItemEvent e -> {
                e.setWillRaiseLevel(true);
                yield e.getItem().getType() + " by " + name(e.getEntity());
            }
            case CompostItemEvent e -> e.getItem().getType().name();
            case EntityDamageByEntityEvent e -> name(e.getEntity()) + " by " + name(e.getDamager()) + ' ' + (e.isCritical() ? "critical" : "plain");
            case PlayerDeathEvent e -> dies(e);
            case EntityDeathEvent e -> {
                String text = name(e.getEntity()) + " by " + name(e.getDamageSource().getCausingEntity()) + " with "
                        + name(e.getDamageSource().getDirectEntity()) + ' ' + e.getDeathSound().getKey().getKey();
                e.setReviveHealth(Math.min(4, e.getReviveHealth()));
                yield text;
            }
            case FluidLevelChangeEvent e -> e.getBlock().getType() + " to " + (e.getNewData() instanceof Levelled water ? water.getLevel() : "nothing");
            case InventoryMoveItemEvent e -> {
                String text = e.getItem().getType().name();
                if (changes("InventoryMoveItemEvent")) {
                    e.setItem(new ItemStack(Material.DIAMOND));
                }
                yield text;
            }
            case MoistureChangeEvent e -> "to " + ((Farmland) e.getNewState().getBlockData()).getMoisture();
            case NotePlayEvent e -> {
                String text = e.getInstrument() + " " + e.getNote().getId();
                e.setInstrument(Instrument.BELL);
                e.setNote(new Note(12));
                yield text;
            }
            case SpongeAbsorbEvent e -> {
                BlockState first = e.getBlocks().getFirst();
                String text = e.getBlocks().size() + " blocks of " + first.getBlock().getType() + " to " + first.getType();
                e.getBlocks().removeIf(state -> state.getX() > e.getBlock().getX());
                yield text;
            }
            case TNTPrimeEvent e -> e.getCause() + " by " + name(e.getPrimingEntity()) + " at " + place(e.getPrimingBlock());
            case com.destroystokyo.paper.event.block.TNTPrimeEvent e -> "of Paper " + e.getReason() + " by " + name(e.getPrimerEntity());
            case TargetHitEvent e -> {
                String text = name(e.getEntity()) + " on " + e.getHitBlock().getType() + ' ' + (e.getSignalStrength() > 0);
                e.setSignalStrength(11);
                yield text;
            }
            case EntityAddToWorldEvent e -> name(e.getEntity()) + " in " + e.getWorld().getName() + ' ' + e.getEntity().isValid();
            case EntityRemoveEvent e -> name(e.getEntity()) + " by " + e.getCause();
            case EntityRemoveFromWorldEvent e -> name(e.getEntity()) + " from " + e.getWorld().getName();
            case VillagerAcquireTradeEvent e -> {
                String text = name(e.getEntity()) + ' ' + e.getRecipe().getResult().getType();
                MerchantRecipe other = new MerchantRecipe(new ItemStack(Material.EMERALD), 77);
                other.addIngredient(new ItemStack(Material.DIRT));
                e.setRecipe(other);
                yield text;
            }
            case VillagerReplenishTradeEvent e -> name(e.getEntity()) + ' ' + e.getRecipe().getUses();
            case VillagerCareerChangeEvent e -> e.getProfession().getKey().getKey() + ' ' + e.getReason();
            case EntityDropItemEvent e -> name(e.getEntity()) + ' ' + name(e.getItemDrop());
            case EntityPortalEnterEvent e -> name(e.getEntity()) + ' ' + e.getPortalType() + ' ' + e.getLocation().getBlock().getType();
            case EntityPortalExitEvent e -> name(e.getEntity()) + " from " + e.getFrom().getWorld().getName() + " to " + e.getTo().getWorld().getName();
            case PreSpawnerSpawnEvent e -> e.getType() + " from " + e.getSpawnerLocation().getBlock().getType();
            case PreCreatureSpawnEvent e -> e.getReason().name();
            case VehicleBlockCollisionEvent e -> name(e.getVehicle()) + " into " + e.getBlock().getType() + ' ' + (e.getVelocity().getX() > 0);
            case VehicleEntityCollisionEvent e -> name(e.getVehicle()) + " into " + name(e.getEntity());
            case VehicleUpdateEvent e -> name(e.getVehicle());
            case EntityAirChangeEvent e -> name(e.getEntity()) + (e.getAmount() < 300 ? " gets less" : " has enough");
            case EntityMoveEvent e -> name(e.getEntity()) + (e.getTo().getY() < e.getFrom().getY() ? " down" : "");
            case EntityInsideBlockEvent e -> name(e.getEntity()) + " in " + e.getBlock().getType();
            case EntityPoseChangeEvent e -> name(e.getEntity()) + ' ' + e.getPose();
            case ThrownEggHatchEvent e -> {
                e.setHatching(true);
                e.setNumHatches((byte) 1);
                e.setHatchingType(EntityType.RABBIT);
                yield e.getEgg().getType().name();
            }
            case ProjectileCollideEvent e -> name(e.getEntity()) + " into " + name(e.getCollidedWith());
            case PotionSplashEvent e -> "at " + place(e.getHitBlock()) + ' ' + e.getHitBlockFace();
            case EntityShootBowEvent e -> {
                String text = name(e.getEntity()) + ' ' + name(e.getProjectile());
                if (changes("EntityShootBowEvent")) {
                    e.setProjectile(e.getEntity().launchProjectile(Snowball.class));
                }
                yield text;
            }
            case ServerTickStartEvent e -> Math.abs(e.getTickNumber() - getServer().getCurrentTick()) < 2 ? "now" : "late";
            case ServerTickEndEvent e -> e.getTickDuration() > 0 && e.getTimeRemaining() < 50_000_000 ? "in time" : "at an odd time";
            case TimeSkipEvent e -> {
                long ticks = e.getSkipAmount();
                if (changes("TimeSkipEvent")) {
                    e.setSkipAmount(ticks + 5);
                }
                yield reason(e) + ' ' + (ticks > 0 ? "ahead" : "back");
            }
            case SpawnChangeEvent e -> "from " + e.getPreviousLocation().getBlockY();
            case LootGenerateEvent e -> {
                String text = e.getLootTable().getKey() + " for " + name(e.getEntity()) + " in " + e.getInventoryHolder().getInventory().getType()
                        + ' ' + (e.getLootContext().getLocation().getWorld() == e.getWorld()) + ' ' + e.isPlugin();
                e.setLoot(List.of(new ItemStack(Material.EMERALD, 7)));
                yield text;
            }
            case WhitelistToggleEvent e -> String.valueOf(e.isEnabled());
            case WhitelistStateUpdateEvent e -> e.getPlayerProfile().getName() + ' ' + e.getStatus();
            case WorldDifficultyChangeEvent e -> e.getDifficulty() + " by " + (e.getCommandSource() == null ? "a plugin"
                    : e.getCommandSource().getSender().getName());
            case WorldGameRuleChangeEvent e -> {
                String text = e.getGameRule().getKey().getKey() + ' ' + e.getValue() + " by "
                        + (e.getCommandSender() == null ? "a plugin" : e.getCommandSender().getName());
                if (changes("WorldGameRuleChangeEvent")) {
                    e.setValue("7");
                }
                yield text;
            }
            case WorldBorderBoundsChangeEvent e -> {
                String text = e.getType() + " from " + (long) e.getOldSize() + " to " + e.getNewSize() + " in " + e.getDurationTicks();
                if (e.getNewSize() == 60) {
                    e.setNewSize(70);
                }
                yield text;
            }
            case WorldBorderBoundsChangeFinishEvent e -> e.getOldSize() + " to " + e.getNewSize();
            case WorldBorderCenterChangeEvent e -> e.getNewCenter().getBlockX() + " after " + e.getOldCenter().getBlockX();
            case EntityEvent e when e.getEventName().startsWith("EntityBreak") -> name(e.getEntity()) + " by " + breaker(e);
            default -> "";
        };
    }

    private static String breaker(EntityEvent event) {
        try {
            Object cause = event.getClass().getMethod("getCause").invoke(event);
            return event.getEventName().contains("By") ? cause + " " + name((Entity) event.getClass().getMethod("getRemover").invoke(event))
                    : cause.toString();
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    /** The type of the reason has moved in newer versions. */
    private static String reason(TimeSkipEvent event) {
        try {
            return event.getClass().getMethod("getSkipReason").invoke(event).toString();
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    private static String place(Block block) {
        return block == null ? "nothing" : block.getType().name();
    }

    /** Diamonds stay, and there is more in the next life than there was in this one. */
    private String dies(PlayerDeathEvent e) {
        String text = e.getPlayer().getName() + " with " + e.getDroppedExp() + " shown " + e.getShowDeathMessages() + ' '
                + e.getDeathSound().getKey().getKey() + " health " + e.getReviveHealth();
        List<ItemStack> kept = new ArrayList<>(e.getDrops().stream().filter(item -> item.getType() == Material.DIAMOND).toList());
        e.getDrops().removeAll(kept);
        kept.add(new ItemStack(Material.STICK, 2));
        e.getItemsToKeep().addAll(kept);
        e.setNewLevel(7);
        e.setNewExp(3);
        e.setNewTotalExp(100);
        e.setShouldDropExperience(false);
        e.deathMessage(Component.text("An owl has seen it"));
        e.deathScreenMessageOverride(Component.text("Hoot"));
        e.setDeathSound(Sound.ENTITY_PARROT_AMBIENT);
        e.setReviveHealth(5);
        return text;
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        switch (arguments[0]) {
            case "refuse" -> refused.add(arguments[1]);
            case "change" -> changed.add(arguments[1]);
            default -> {
                refused.remove(arguments[1]);
                changed.remove(arguments[1]);
            }
        }
        getLogger().info("Now to " + arguments[0] + ' ' + arguments[1]);
        return true;
    }
}
