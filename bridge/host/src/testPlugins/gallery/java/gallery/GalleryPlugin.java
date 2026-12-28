package gallery;

import io.papermc.paper.event.player.PlayerItemFrameChangeEvent;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.StringJoiner;
import org.bukkit.Art;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.Rotation;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.ArmorStand;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Hanging;
import org.bukkit.entity.ItemFrame;
import org.bukkit.entity.LeashHitch;
import org.bukkit.entity.Painting;
import org.bukkit.entity.Player;
import org.bukkit.event.Cancellable;
import org.bukkit.event.Event;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.EntityDamageByEntityEvent;
import org.bukkit.event.entity.EntityPlaceEvent;
import org.bukkit.event.entity.EntityUnleashEvent;
import org.bukkit.event.entity.PlayerLeashEntityEvent;
import org.bukkit.event.hanging.HangingBreakByEntityEvent;
import org.bukkit.event.hanging.HangingBreakEvent;
import org.bukkit.event.hanging.HangingPlaceEvent;
import org.bukkit.event.player.PlayerArmorStandManipulateEvent;
import org.bukkit.event.player.PlayerInteractAtEntityEvent;
import org.bukkit.event.player.PlayerInteractEntityEvent;
import org.bukkit.event.player.PlayerUnleashEntityEvent;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.util.EulerAngle;

/** Does with frames, paintings, armor stands and leads what shops, holograms and protections do. */
public final class GalleryPlugin extends JavaPlugin implements Listener {
    /** Simple names of the events that nobody may go through with. */
    private final Set<String> forbidden = new HashSet<>();

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
    }

    private void heard(Event event, Object... about) {
        StringJoiner line = new StringJoiner(" ");
        line.add(event.getEventName());
        for (Object part : about) {
            line.add(part instanceof ItemStack stack ? stack.getType().toString()
                    : part instanceof Entity entity ? entity.getType().toString() : String.valueOf(part));
        }
        if (event instanceof Cancellable cancellable && forbidden.contains(event.getEventName())) {
            cancellable.setCancelled(true);
            line.add("forbidden");
        }
        getLogger().info(line.toString());
    }

    @EventHandler
    void hung(HangingPlaceEvent event) {
        heard(event, event.getEntity(), event.getBlock().getType(), event.getBlockFace(), event.getHand());
    }

    @EventHandler
    void unhung(HangingBreakEvent event) {
        Entity by = event instanceof HangingBreakByEntityEvent known ? known.getRemover() : null;
        heard(event, event.getEntity(), event.getCause(), by == null ? "nobody" : by);
    }

    @EventHandler
    void placed(EntityPlaceEvent event) {
        heard(event, event.getEntity(), event.getBlock().getType(), event.getBlockFace());
    }

    @EventHandler
    void framed(PlayerItemFrameChangeEvent event) {
        heard(event, event.getAction(), event.getItemStack());
    }

    @EventHandler
    void dressed(PlayerArmorStandManipulateEvent event) {
        heard(event, event.getPlayerItem(), event.getArmorStandItem(), event.getSlot());
    }

    @EventHandler
    void touchedAt(PlayerInteractAtEntityEvent event) {
        heard(event, event.getRightClicked(), event.getClickedPosition().getY() > 1 ? "high" : "low");
    }

    @EventHandler
    void touched(PlayerInteractEntityEvent event) {
        heard(event, event.getRightClicked());
    }

    @EventHandler
    void leashed(PlayerLeashEntityEvent event) {
        heard(event, event.getEntity(), event.getLeashHolder());
    }

    @EventHandler
    void unleashed(EntityUnleashEvent event) {
        heard(event, event.getEntity(), event.getReason(),
                event instanceof PlayerUnleashEntityEvent known ? known.getPlayer().getName() : "nobody");
    }

    @EventHandler
    void hurt(EntityDamageByEntityEvent event) {
        heard(event, event.getEntity(), event.isCancelled() ? "unseen" : "seen");
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        World world = Bukkit.getWorlds().getFirst();
        switch (arguments[0]) {
            case "forbid" -> forbidden.add(arguments[1]);
            case "allow" -> forbidden.clear();
            case "hang" -> hang(sender, at(world, arguments));
            case "stand" -> stand(sender, at(world, arguments));
            case "leash" -> leash(sender, at(world, arguments));
            case "count" -> sender.sendMessage("frames " + count(world, ItemFrame.class) + " paintings "
                    + count(world, Painting.class) + " stands " + count(world, ArmorStand.class) + " knots "
                    + count(world, LeashHitch.class));
            case "look" -> look(sender, at(world, arguments));
            default -> {
                return false;
            }
        }
        sender.sendMessage("done " + arguments[0]);
        return true;
    }

    private static Location at(World world, String[] arguments) {
        return new Location(world, Integer.parseInt(arguments[1]), Integer.parseInt(arguments[2]), Integer.parseInt(arguments[3]));
    }

    private static int count(World world, Class<? extends Entity> kind) {
        return world.getEntitiesByClass(kind).size();
    }

    private static void check(boolean holds, String what) {
        if (!holds) {
            throw new IllegalStateException(what);
        }
    }

    /** The block in front of the wall in the north, which goes on in the east. */
    private void hang(CommandSender sender, Location at) {
        World world = at.getWorld();
        ItemFrame frame = world.spawn(at, ItemFrame.class);
        check(frame.getFacing() == BlockFace.SOUTH, "it looks " + frame.getFacing());
        check(frame.getAttachedFace() == BlockFace.NORTH, "it hangs " + frame.getAttachedFace());
        frame.setItem(new ItemStack(Material.DIAMOND, 5));
        frame.setRotation(Rotation.CLOCKWISE);
        frame.setItemDropChance(0.5f);
        frame.setVisible(false);
        frame.setFixed(true);
        check(frame.getItem().getType() == Material.DIAMOND && frame.getItem().getAmount() == 1, "it has " + frame.getItem());
        check(frame.getRotation() == Rotation.CLOCKWISE, "it is turned " + frame.getRotation());
        check(frame.isFixed() && !frame.isVisible() && frame.getItemDropChance() == 0.5f, "what it is like");
        check(frame.getLocation().getBlock().equals(at.getBlock()), "it is at " + frame.getLocation());

        ItemFrame free = world.spawn(at.clone().add(1, 0, 0), ItemFrame.class, made -> {
            made.setFacingDirection(BlockFace.SOUTH, true);
            made.setItem(new ItemStack(Material.STICK), false);
        });
        check(free.isValid() && free.getItem().getType() == Material.STICK, "one that is prepared");
        check(!free.setFacingDirection(BlockFace.EAST, false), "it hangs on air");
        check(free.getFacing() == BlockFace.SOUTH, "it has turned");

        Painting painting = world.spawn(at.clone().add(3, 4, 0), Painting.class);
        check(painting.setArt(Art.KEBAB, true), "no other painting");
        check(painting.getArt() == Art.KEBAB, "the painting shows " + painting.getArt());
        check(!painting.setArt(Art.POINTER) && painting.getArt() == Art.KEBAB, "a painting without room");
        Collection<Entity> near = world.getNearbyEntities(at.clone().add(1, 0.5, 0.1), 0.4, 0.4, 0.4);
        check(near.contains(free), "nobody finds it");
        for (Hanging hanging : List.of(frame, free, painting)) {
            hanging.setPersistent(true);
        }
    }

    private void stand(CommandSender sender, Location at) {
        World world = at.getWorld();
        ArmorStand hologram = world.spawn(at.clone().add(0.5, 1, 0.5), ArmorStand.class, made -> {
            made.setVisible(false);
            made.setMarker(true);
            made.setGravity(false);
            made.setCustomName("Welcome");
            made.setCustomNameVisible(true);
            made.setSmall(true);
        });
        check(hologram.isMarker() && !hologram.isVisible() && hologram.isSmall() && !hologram.hasGravity(), "the hologram");
        check(hologram.getHeight() == 0, "a marker is " + hologram.getHeight() + " high");
        ArmorStand stand = world.spawn(at.clone().add(2.5, 0, 0.5), ArmorStand.class);
        stand.setArms(true);
        stand.setBasePlate(false);
        stand.getEquipment().setHelmet(new ItemStack(Material.DIAMOND_HELMET));
        stand.setItem(EquipmentSlot.HAND, new ItemStack(Material.DIAMOND_SWORD));
        stand.setHeadPose(new EulerAngle(Math.toRadians(10), 0, Math.toRadians(-20)));
        stand.addEquipmentLock(EquipmentSlot.HEAD, ArmorStand.LockType.REMOVING_OR_CHANGING);
        check(stand.hasEquipmentLock(EquipmentSlot.HEAD, ArmorStand.LockType.REMOVING_OR_CHANGING)
                && !stand.hasEquipmentLock(EquipmentSlot.HEAD, ArmorStand.LockType.ADDING), "the lock");
        check(Math.abs(Math.toDegrees(stand.getHeadPose().getX()) - 10) < 0.01, "the head is at " + stand.getHeadPose().getX());
        check(Math.abs(Math.toDegrees(stand.getLeftArmPose().getX()) + 10) < 0.01, "an arm hangs at " + stand.getLeftArmPose().getX());
        check(stand.hasArms() && !stand.hasBasePlate(), "its arms and plate");
        stand.setCanTick(false);
        check(!stand.canTick() && stand.getHelmet().getType() == Material.DIAMOND_HELMET, "it keeps its helmet");
        stand.setCanTick(true);
    }

    private void leash(CommandSender sender, Location at) {
        World world = at.getWorld();
        Block post = at.getBlock();
        post.setType(Material.OAK_FENCE);
        Cow cow = world.spawn(at.clone().add(2.5, 0, 0.5), Cow.class);
        cow.setAI(false);
        LeashHitch hitch = world.spawn(at, LeashHitch.class);
        check(cow.setLeashHolder(hitch) && cow.isLeashed() && cow.getLeashHolder().equals(hitch), "the cow is not on the fence");
        check(cow.setLeashHolder(null) && !cow.isLeashed(), "the cow is not free");
        if (sender instanceof Player player) {
            check(cow.setLeashHolder(player) && cow.getLeashHolder().equals(player), "the player does not hold it");
        }
    }

    /** What is left after the world was saved and read again. */
    private void look(CommandSender sender, Location at) {
        List<String> lines = new ArrayList<>();
        for (Entity entity : at.getWorld().getNearbyEntities(at, 8, 8, 8)) {
            if (entity instanceof ItemFrame frame) {
                lines.add("frame " + frame.getItem().getType() + " " + frame.getRotation() + " " + frame.getFacing()
                        + " " + frame.isFixed() + " " + frame.isVisible());
            } else if (entity instanceof Painting painting) {
                lines.add("painting " + painting.getArt().getKey().getKey() + " " + painting.getFacing());
            } else if (entity instanceof ArmorStand stand) {
                lines.add("stand " + stand.getCustomName() + " " + stand.isMarker() + " " + stand.getHelmet().getType()
                        + " " + Math.round(Math.toDegrees(stand.getHeadPose().getZ())));
            } else if (entity instanceof Cow cow) {
                lines.add("cow " + (cow.isLeashed() ? cow.getLeashHolder().getType() : "free"));
            }
        }
        lines.stream().sorted().forEach(sender::sendMessage);
    }
}
