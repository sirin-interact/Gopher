package porter;

import com.destroystokyo.paper.event.player.PlayerElytraBoostEvent;
import java.util.ArrayList;
import java.util.List;
import org.bukkit.Color;
import org.bukkit.FireworkEffect;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.block.Hopper;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Fireball;
import org.bukkit.entity.Firework;
import org.bukkit.entity.Player;
import org.bukkit.entity.TNTPrimed;
import org.bukkit.entity.minecart.ExplosiveMinecart;
import org.bukkit.entity.minecart.HopperMinecart;
import org.bukkit.entity.minecart.StorageMinecart;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.EntityPlaceEvent;
import org.bukkit.event.entity.ExplosionPrimeEvent;
import org.bukkit.event.entity.FireworkExplodeEvent;
import org.bukkit.event.entity.ProjectileLaunchEvent;
import org.bukkit.event.inventory.InventoryMoveItemEvent;
import org.bukkit.event.inventory.InventoryOpenEvent;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.event.vehicle.VehicleCreateEvent;
import org.bukkit.event.vehicle.VehicleDestroyEvent;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.FireworkMeta;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.util.Vector;

/** Uses vehicles that carry things, rockets and fireballs, and tells what it hears of them. */
public final class PorterPlugin extends JavaPlugin implements Listener {
    private boolean guards;

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
    }

    private void saw(Object... words) {
        List<String> line = new ArrayList<>();
        for (Object word : words) {
            line.add(word instanceof Entity entity ? entity instanceof Player player ? player.getName() : entity.getType().name()
                    : String.valueOf(word));
        }
        getLogger().info("Saw " + String.join(" ", line));
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        Player player = getServer().getPlayer(arguments[1]);
        Location at = player.getLocation().add(3, 0, 0);
        switch (arguments[0]) {
            case "load" -> {
                StorageMinecart cart = at.getWorld().spawn(at, StorageMinecart.class,
                        fresh -> fresh.getInventory().setItem(13, new ItemStack(Material.EMERALD, 5)));
                Inventory inventory = cart.getInventory();
                inventory.setItem(0, new ItemStack(Material.EMERALD, 2));
                saw("load", inventory.getType(), inventory.getSize(), inventory.getItem(13).getAmount(),
                        inventory.getHolder() == cart, cart.getInventory().equals(inventory), cart instanceof InventoryHolder);
                cart.setMaxSpeed(0.7);
                saw("still", cart.getInventory().getItem(13).getAmount(), inventory.getItem(13).getAmount());
                player.openInventory(inventory);
            }
            case "hopper" -> {
                HopperMinecart cart = at.getWorld().spawn(at, HopperMinecart.class);
                cart.setEnabled(false);
                saw("hopper", cart.getInventory().getType(), cart.getInventory().getSize(), cart.isEnabled());
                cart.remove();
            }
            case "rocket" -> {
                Firework rocket = at.getWorld().spawn(at, Firework.class);
                FireworkMeta meta = rocket.getFireworkMeta();
                meta.addEffect(FireworkEffect.builder().withColor(Color.RED).with(FireworkEffect.Type.STAR).withTrail().build());
                meta.setPower(2);
                rocket.setFireworkMeta(meta);
                saw("rocket", rocket.getFireworkMeta().getEffects().size(), rocket.getFireworkMeta().getPower(),
                        rocket.getTicksToDetonate() >= 30);
                rocket.detonate();
            }
            case "ball" -> {
                Fireball ball = player.launchProjectile(Fireball.class, new Vector(0, 0, 0.1));
                saw("ball", ball.getYield(), ball.isIncendiary());
                ball.setYield(0);
                ball.setIsIncendiary(false);
                saw("ball", ball.getYield(), ball.isIncendiary(), ball.getShooter() == player);
                ball.setDirection(new Vector(5, 0, 0));
                saw("way", ball.getVelocity().getX() > 0.05, Math.round(ball.getDirection().getX() * 100));
                ball.remove();
                TNTPrimed tnt = at.getWorld().spawn(at, TNTPrimed.class);
                tnt.setYield(2.5f);
                tnt.setIsIncendiary(true);
                tnt.setFuseTicks(1);
                saw("tnt", tnt.getYield(), tnt.isIncendiary());
            }
            case "bomb" -> {
                ExplosiveMinecart cart = at.getWorld().spawn(at, ExplosiveMinecart.class);
                cart.setFuseTicks(2);
                saw("bomb", cart.getFuseTicks());
            }
            case "wings" -> player.getInventory().setChestplate(new ItemStack(Material.ELYTRA));
            case "guard" -> {
                guards = !guards;
                saw("guard", guards);
            }
            default -> throw new IllegalArgumentException(arguments[0]);
        }
        return true;
    }

    @EventHandler
    public void onCreate(VehicleCreateEvent event) {
        saw("create", event.getVehicle(), "in", event.getVehicle().getWorld().getName());
    }

    @EventHandler
    public void onDestroy(VehicleDestroyEvent event) {
        saw("destroy", event.getVehicle(), event.getAttacker());
        event.setCancelled(guards);
    }

    @EventHandler
    public void onPlace(EntityPlaceEvent event) {
        saw("place", event.getEntity(), event.getPlayer(), event.getBlock().getType(), event.getBlockFace(), event.getHand());
    }

    @EventHandler
    public void onBurst(FireworkExplodeEvent event) {
        saw("burst", event.getEntity());
    }

    @EventHandler
    public void onLaunch(ProjectileLaunchEvent event) {
        saw("launch", event.getEntity(), event.getEntity().getShooter(), "in", event.getEntity().getWorld().getName());
    }

    @EventHandler
    public void onBoost(PlayerElytraBoostEvent event) {
        saw("boost", event.getPlayer(), event.getItemStack().getType(), event.getHand(), event.getFirework().getBoostedEntity());
        event.setShouldConsume(false);
    }

    @EventHandler
    public void onPrime(ExplosionPrimeEvent event) {
        saw("prime", event.getEntity(), event.getRadius() >= 2.5f, event.getFire());
        event.setRadius(0);
    }

    @EventHandler
    public void onMove(InventoryMoveItemEvent event) {
        saw("move", event.getItem().getType(), name(event.getSource()), name(event.getDestination()), name(event.getInitiator()));
    }

    @EventHandler
    public void onOpen(InventoryOpenEvent event) {
        if (event.getInventory().getType() != InventoryType.CRAFTING) {
            saw("open", name(event.getInventory()), event.getView().getTopInventory().getHolder() instanceof Entity);
        }
    }

    private static Object name(Inventory inventory) {
        return inventory.getHolder() instanceof Hopper ? "BLOCK" : inventory.getHolder();
    }
}
