package easel;

import io.papermc.paper.event.player.PlayerMapFilledEvent;
import java.awt.Color;
import java.awt.image.BufferedImage;
import java.util.ArrayList;
import java.util.List;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.block.BlockFace;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.ItemFrame;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.server.MapInitializeEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.MapMeta;
import org.bukkit.map.MapCanvas;
import org.bukkit.map.MapCursor;
import org.bukkit.map.MapRenderer;
import org.bukkit.map.MapView;
import org.bukkit.map.MinecraftFont;
import org.bukkit.plugin.java.JavaPlugin;

/** Shows pictures on maps in the ways that plugins do it. */
public final class EaselPlugin extends JavaPlugin implements Listener {
    private static final int SIDE = 128;

    private final List<Integer> pictures = new ArrayList<>();
    private int shift;

    @Override
    public void onEnable() {
        pictures.addAll(getConfig().getIntegerList("pictures"));
        getServer().getPluginManager().registerEvents(this, this);
    }

    @EventHandler
    public void began(MapInitializeEvent event) {
        MapView map = event.getMap();
        getLogger().info("MapInitializeEvent " + map.getId() + " " + map.getScale() + " " + map.isVirtual() + " " + map.getRenderers().size());
        if (pictures.contains(map.getId())) {
            hang(map);
        }
    }

    @EventHandler
    public void filled(PlayerMapFilledEvent event) {
        getLogger().info("PlayerMapFilledEvent " + event.getPlayer().getName() + " " + event.getOriginalItem().getType() + " "
                + ((MapMeta) event.getCreatedMap().getItemMeta()).getMapId());
    }

    /** One picture for everybody, drawn once as most plugins do. */
    private static final class Picture extends MapRenderer {
        private boolean done;

        @Override
        public void render(MapView map, MapCanvas canvas, Player player) {
            if (done) {
                return;
            }
            done = true;
            BufferedImage image = new BufferedImage(SIDE, SIDE, BufferedImage.TYPE_INT_ARGB);
            for (int y = 0; y < SIDE; y++) {
                for (int x = 0; x < SIDE; x++) {
                    image.setRGB(x, y, (x < SIDE / 2 ? Color.RED : Color.BLUE).getRGB());
                }
            }
            canvas.drawImage(0, 0, image);
            canvas.drawText(10, 10, MinecraftFont.Font, "Map " + map.getId());
            canvas.getCursors().addCursor(new MapCursor((byte) 10, (byte) -10, (byte) 4, MapCursor.Type.RED_X, true, "here"));
        }
    }

    /** Another picture for every player, which changes. */
    private static final class Mirror extends MapRenderer {
        Mirror() {
            super(true);
        }

        @Override
        public void render(MapView map, MapCanvas canvas, Player player) {
            byte color = (byte) (4 * (player.getName().charAt(0) - 'A' + 1));
            for (int x = 0; x < SIDE; x++) {
                canvas.setPixel(x, 0, color);
            }
            canvas.setPixel(5, 5, (byte) (4 + player.getTicksLived() / 20 % 2 * 4));
        }
    }

    private static void hang(MapView map) {
        map.getRenderers().forEach(map::removeRenderer);
        map.addRenderer(new Picture());
    }

    private static ItemStack itemOf(MapView map) {
        ItemStack item = new ItemStack(Material.FILLED_MAP);
        MapMeta meta = (MapMeta) item.getItemMeta();
        meta.setMapView(map);
        item.setItemMeta(meta);
        return item;
    }

    private ItemStack picture(World world) {
        MapView map = Bukkit.createMap(world);
        pictures.add(map.getId());
        getConfig().set("pictures", pictures);
        saveConfig();
        hang(map);
        return itemOf(map);
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] args) {
        Player player = (Player) sender;
        MapMeta held = player.getInventory().getItemInMainHand().getItemMeta() instanceof MapMeta meta ? meta : null;
        switch (args[0]) {
            case "picture" -> player.getInventory().setItemInMainHand(picture(player.getWorld()));
            case "mirror" -> {
                MapView map = Bukkit.createMap(player.getWorld());
                map.addRenderer(new Mirror());
                for (Player someone : Bukkit.getOnlinePlayers()) {
                    someone.getInventory().setItemInMainHand(itemOf(map));
                }
            }
            case "overlay" -> held.getMapView().addRenderer(new MapRenderer() {
                @Override
                public void render(MapView map, MapCanvas canvas, Player someone) {
                    shift = (shift + 1) % SIDE;
                    for (int x = 0; x < SIDE; x++) {
                        canvas.setPixel(x, 1, (byte) (x == shift ? 34 : -1));
                    }
                }
            });
            case "send" -> player.sendMap(held.getMapView());
            case "look" -> {
                MapView map = Bukkit.getMap(Integer.parseInt(args[1]));
                sender.sendMessage(map == null ? "no map" : "map " + map.getId() + " " + map.getScale() + " " + map.getCenterX() + " " + map.getCenterZ()
                        + " " + map.getWorld().getName() + " " + map.isTrackingPosition() + " " + map.isUnlimitedTracking() + " " + map.isLocked());
            }
            case "set" -> {
                MapView map = held.getMapView();
                map.setScale(MapView.Scale.CLOSE);
                map.setCenterX(100);
                map.setCenterZ(-100);
                map.setLocked(true);
                map.setTrackingPosition(true);
                map.setUnlimitedTracking(true);
            }
            case "wall" -> wall(player, Integer.parseInt(args[1]), Integer.parseInt(args[2]));
            default -> {
                return false;
            }
        }
        sender.sendMessage("done " + args[0]);
        return true;
    }

    /** Hangs pictures on a wall in front of the player. */
    private void wall(Player player, int width, int height) {
        Location corner = player.getLocation().getBlock().getLocation().add(-width / 2, 0, -4);
        for (int x = 0; x < width; x++) {
            for (int y = 0; y < height; y++) {
                Location at = corner.clone().add(x, y, 0);
                at.clone().add(0, 0, -1).getBlock().setType(Material.STONE);
                at.getBlock().setType(Material.AIR);
                ItemFrame frame = player.getWorld().spawn(at, ItemFrame.class, f -> f.setFacingDirection(BlockFace.SOUTH, true));
                frame.setItem(picture(player.getWorld()), false);
            }
        }
    }
}
