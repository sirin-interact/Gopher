package witness;

import org.bukkit.Material;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Arrow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.entity.Zombie;
import org.bukkit.event.Event;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.CreatureSpawnEvent;
import org.bukkit.event.entity.EntityDamageByEntityEvent;
import org.bukkit.event.entity.EntityDeathEvent;
import org.bukkit.event.entity.EntityShootBowEvent;
import org.bukkit.event.entity.EntityTargetEvent;
import org.bukkit.event.entity.PlayerDeathEvent;
import org.bukkit.event.entity.ProjectileHitEvent;
import org.bukkit.event.entity.ProjectileLaunchEvent;
import org.bukkit.event.player.PlayerInteractEntityEvent;
import org.bukkit.event.vehicle.VehicleEnterEvent;
import org.bukkit.event.vehicle.VehicleExitEvent;
import org.bukkit.event.vehicle.VehicleMoveEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.java.JavaPlugin;

/** Tells the log about everything that happens in a fight, and takes part in it on demand. */
public final class WitnessPlugin extends JavaPlugin implements Listener {
    private boolean peace;
    private double strength;
    private int ways;

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
    }

    private void saw(String text) {
        getLogger().info("Saw " + text);
    }

    private static String name(Entity entity) {
        return entity instanceof Player player ? player.getName() : entity == null ? "nobody" : entity.getType().name();
    }

    @EventHandler
    void hit(EntityDamageByEntityEvent event) {
        saw(name(event.getDamager()) + " hit " + name(event.getEntity()) + " by " + event.getCause() + (event.getFinalDamage() > 0 ? " hard" : ""));
        event.setCancelled(peace);
        if (strength > 0) {
            event.setDamage(strength);
        }
    }

    @EventHandler
    void died(EntityDeathEvent event) {
        if (event instanceof PlayerDeathEvent death) {
            saw("the player " + death.getEntity().getName() + " die");
            return;
        }
        saw(name(event.getEntity()) + " die of " + name(event.getEntity().getKiller()));
        event.getDrops().clear();
        event.getDrops().add(new ItemStack(Material.EMERALD, 2));
        if (event.getEntity().getKiller() != null) {
            event.setDroppedExp(3);
        }
    }

    @EventHandler
    void spawned(CreatureSpawnEvent event) {
        saw(name(event.getEntity()) + " appear by " + event.getSpawnReason());
    }

    @EventHandler
    void targeted(EntityTargetEvent event) {
        saw(name(event.getEntity()) + " target " + name(event.getTarget()) + " by " + event.getReason());
        event.setCancelled(peace);
    }

    @EventHandler
    void shot(EntityShootBowEvent event) {
        saw(name(event.getEntity()) + " shoot " + event.getBow().getType() + " with " + event.getForce());
    }

    @EventHandler
    void launched(ProjectileLaunchEvent event) {
        saw(name(event.getEntity()) + " leave " + (event.getEntity().getShooter() instanceof Entity by ? name(by) : "nobody"));
    }

    @EventHandler
    void landed(ProjectileHitEvent event) {
        saw(name(event.getEntity()) + " land in " + (event.getHitBlock() == null ? name(event.getHitEntity()) : event.getHitBlock().getType()));
    }

    @EventHandler
    void met(PlayerInteractEntityEvent event) {
        saw(event.getPlayer().getName() + " use " + name(event.getRightClicked()));
    }

    @EventHandler
    void entered(VehicleEnterEvent event) {
        saw(name(event.getEntered()) + " enter " + name(event.getVehicle()));
    }

    @EventHandler
    void left(VehicleExitEvent event) {
        saw(name(event.getExited()) + " leave " + name(event.getVehicle()));
    }

    @EventHandler
    void moved(VehicleMoveEvent event) {
        if (ways++ == 0) {
            saw(name(event.getVehicle()) + " move");
        }
    }

    /** Listens to an event that another plugin has made. */
    private void watch(String plugin, String event) {
        ClassLoader loader = getServer().getPluginManager().getPlugin(plugin).getClass().getClassLoader();
        try {
            getServer().getPluginManager().registerEvent(Class.forName(event, true, loader).asSubclass(Event.class), this,
                    EventPriority.NORMAL, (listener, seen) -> saw("the event " + seen.getEventName()), this);
        } catch (ClassNotFoundException e) {
            throw new IllegalArgumentException(e);
        }
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        Player player = getServer().getPlayerExact(arguments[1]);
        switch (arguments[0]) {
            case "peace" -> peace = true;
            case "war" -> peace = false;
            case "strength" -> strength = Double.parseDouble(arguments[1]);
            case "sic" -> {
                for (Zombie zombie : player.getWorld().getEntitiesByClass(Zombie.class)) {
                    zombie.setTarget(player);
                    saw(name(zombie) + " hunt " + name(zombie.getTarget()));
                }
            }
            case "shoot" -> {
                Arrow arrow = player.launchProjectile(Arrow.class);
                saw(name(arrow) + " belong to " + name((LivingEntity) arrow.getShooter()));
            }
            case "watch" -> watch(arguments[1], arguments[2]);
            default -> {
                return false;
            }
        }
        saw("the end of " + arguments[0]);
        return true;
    }
}
