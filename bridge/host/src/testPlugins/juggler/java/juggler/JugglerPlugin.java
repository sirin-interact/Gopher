package juggler;

import com.destroystokyo.paper.event.entity.EntityTeleportEndGatewayEvent;
import com.destroystokyo.paper.event.player.PlayerPostRespawnEvent;
import com.destroystokyo.paper.event.player.PlayerTeleportEndGatewayEvent;
import io.papermc.paper.event.entity.EntityAttemptSmashAttackEvent;
import io.papermc.paper.event.entity.EntityAttemptSpinAttackEvent;
import io.papermc.paper.event.player.AbstractRespawnEvent;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.block.Block;
import org.bukkit.block.Chest;
import org.bukkit.block.Container;
import org.bukkit.block.Lectern;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.EnderCrystal;
import org.bukkit.entity.EnderSignal;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Item;
import org.bukkit.entity.Player;
import org.bukkit.event.Cancellable;
import org.bukkit.event.Event;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.block.BlockPlaceEvent;
import org.bukkit.event.block.EntityBlockFormEvent;
import org.bukkit.event.entity.CreatureSpawnEvent;
import org.bukkit.event.entity.EntityDamageEvent;
import org.bukkit.event.entity.EntityExplodeEvent;
import org.bukkit.event.entity.EntityPlaceEvent;
import org.bukkit.event.entity.ExplosionPrimeEvent;
import org.bukkit.event.player.PlayerBucketEmptyEvent;
import org.bukkit.event.player.PlayerBucketEntityEvent;
import org.bukkit.event.player.PlayerRespawnEvent;
import org.bukkit.event.player.PlayerRiptideEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.BookMeta;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.plugin.java.JavaPlugin;

/** Says what it hears of the things that items in a hand do, and refuses some on demand. */
public final class JugglerPlugin extends JavaPlugin implements Listener {
    private static final List<Class<? extends Event>> EVENTS = List.of(PlayerBucketEntityEvent.class, PlayerBucketEmptyEvent.class,
            CreatureSpawnEvent.class, EntityAttemptSmashAttackEvent.class, EntityAttemptSpinAttackEvent.class,
            PlayerRiptideEvent.class, EntityPlaceEvent.class, ExplosionPrimeEvent.class, EntityExplodeEvent.class,
            EntityBlockFormEvent.class, EntityDamageEvent.class, PlayerTeleportEndGatewayEvent.class,
            EntityTeleportEndGatewayEvent.class, BlockPlaceEvent.class, PlayerRespawnEvent.class, PlayerPostRespawnEvent.class);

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
        boolean no = event instanceof Cancellable && refused.contains(event.getEventName());
        if (no) {
            ((Cancellable) event).setCancelled(true);
        }
        String line = (no ? "Refused " : "Heard ") + event.getEventName() + ' ' + describe(event);
        if (said.add(line)) {
            getLogger().info(line);
        }
    }

    private static String name(Entity entity) {
        return entity == null ? "nobody" : entity instanceof Player player ? player.getName() : entity.getType().name();
    }

    private static String describe(Event event) {
        return switch (event) {
            case PlayerBucketEntityEvent e -> name(e.getEntity()) + " by " + name(e.getPlayer()) + ' ' + e.getOriginalBucket().getType()
                    + " to " + e.getEntityBucket().getType();
            case PlayerBucketEmptyEvent e -> name(e.getPlayer()) + ' ' + e.getBucket();
            case CreatureSpawnEvent e -> name(e.getEntity()) + " by " + e.getSpawnReason();
            case EntityAttemptSmashAttackEvent e -> name(e.getEntity()) + " at " + name(e.getTarget()) + ' ' + e.getOriginalResult();
            case EntityAttemptSpinAttackEvent e -> name(e.getEntity()) + " at " + name(e.getTarget());
            case PlayerRiptideEvent e -> name(e.getPlayer()) + ' ' + e.getItem().getType() + ' ' + (e.getVelocity().length() > 1);
            case EntityPlaceEvent e -> name(e.getPlayer()) + ' ' + name(e.getEntity()) + " on " + e.getBlock().getType();
            case ExplosionPrimeEvent e -> name(e.getEntity()) + ' ' + e.getRadius();
            case EntityExplodeEvent e -> name(e.getEntity()) + ' ' + e.getExplosionResult() + (e.blockList().isEmpty() ? " nothing" : " blocks");
            case EntityBlockFormEvent e -> name(e.getEntity()) + ' ' + e.getNewState().getType();
            case EntityDamageEvent e -> name(e.getEntity()) + " by " + e.getCause();
            case EntityTeleportEndGatewayEvent e -> name(e.getEntity()) + ' ' + e.getGateway().getType() + ' ' + e.getTo().getBlockZ();
            case PlayerTeleportEndGatewayEvent e -> name(e.getPlayer()) + ' ' + e.getCause() + ' ' + e.getGateway().getType();
            case AbstractRespawnEvent e -> name(e.getPlayer()) + " by " + e.getRespawnReason();
            case BlockPlaceEvent e -> e.getBlock().getState(false) instanceof Container box ? "with " + fill(box) : e.getBlock().getType().name();
            default -> "";
        };
    }

    /** Puts something more into a box that is just being placed, and answers what was in it. */
    private static String fill(Container box) {
        String found = String.valueOf(box.getInventory().getItem(0));
        box.getInventory().addItem(new ItemStack(Material.EMERALD, 2));
        box.getPersistentDataContainer().set(new NamespacedKey("juggler", "mark"), PersistentDataType.INTEGER, 1);
        return found;
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        if (command.getName().equals("juggle")) {
            return arguments.length > 0 ? revive() : juggle();
        }
        if (arguments[0].equals("refuse")) {
            refused.add(arguments[1]);
        } else {
            refused.remove(arguments[1]);
        }
        getLogger().info("Now to " + arguments[0] + ' ' + arguments[1]);
        return true;
    }

    /** Kills a player and brings it back before its client can ask for that. */
    private boolean revive() {
        Player player = getServer().getOnlinePlayers().iterator().next();
        player.setHealth(0);
        player.spigot().respawn();
        return true;
    }

    private boolean juggle() {
        Location at = getServer().getOnlinePlayers().iterator().next().getLocation();
        EnderSignal eye = at.getWorld().spawn(at.clone().add(0, 2, 0), EnderSignal.class);
        eye.setDropItem(true);
        eye.setTargetLocation(at.clone().add(100, 0, 0), false);
        Location to = eye.getTargetLocation();
        getLogger().info("Juggles " + eye.getItem().getType() + ' ' + eye.getDropItem() + ' ' + eye.getDespawnTimer()
                + ' ' + Math.round(to.getX() - at.getX()) + ' ' + Math.round(to.getY() - at.getY()));
        eye.setDespawnTimer(75);
        getLogger().info("The timer is " + eye.getDespawnTimer());
        Block block = at.clone().add(0, 0, 5).getBlock();
        block.setType(Material.BEDROCK);
        EnderCrystal crystal = at.getWorld().spawn(block.getLocation().add(0.5, 1, 0.5), EnderCrystal.class);
        crystal.setShowingBottom(false);
        crystal.setBeamTarget(at);
        getLogger().info("The crystal shows " + crystal.isShowingBottom() + ' ' + at.getBlock().getLocation().equals(crystal.getBeamTarget()));
        crystal.remove();
        block.setType(Material.AIR);
        turn(block);
        vanish(block);
        return true;
    }

    /** Opens the last page of a book on a lectern, which gives a signal at once. */
    private void turn(Block block) {
        block.setType(Material.LECTERN);
        Lectern lectern = (Lectern) block.getState(false);
        ItemStack book = new ItemStack(Material.WRITABLE_BOOK);
        book.editMeta(BookMeta.class, meta -> meta.setPages("one", "two", "three"));
        lectern.getInventory().setItem(0, book);
        lectern.setPage(9);
        getLogger().info("The lectern shows page " + lectern.getPage() + " of " + block.getBlockData().getAsString());
        lectern.getInventory().clear();
        getLogger().info("Without its book it is " + block.getBlockData().getAsString());
    }

    /** Takes a full chest away and looks for what was in it. */
    private void vanish(Block block) {
        block.setType(Material.CHEST);
        Chest copy = (Chest) block.getState();
        copy.getInventory().setItem(0, new ItemStack(Material.DIAMOND, 5));
        Chest live = (Chest) block.getState(false);
        block.setType(Material.AIR, false);
        block.setType(Material.CHEST, false);
        getLogger().info("The chest that went has " + copy.getInventory().getItem(0) + " and " + live.getInventory().getItem(0)
                + ", the new one " + ((Chest) block.getState()).getInventory().getItem(0));
        block.setType(Material.AIR);
        getServer().getScheduler().runTaskLater(this, () -> {
            int fallen = 0;
            for (Item item : block.getWorld().getNearbyEntitiesByType(Item.class, block.getLocation(), 3)) {
                fallen += item.getItemStack().getAmount();
                item.remove();
            }
            getLogger().info("Items on the ground: " + fallen);
        }, 2);
    }
}
