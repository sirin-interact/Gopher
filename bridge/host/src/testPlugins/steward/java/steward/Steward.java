package steward;

import java.util.ArrayList;
import java.util.List;
import java.util.Random;
import org.bukkit.Bukkit;
import org.bukkit.World;
import org.bukkit.block.Chest;
import org.bukkit.block.Container;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.inventory.InventoryCloseEvent;
import org.bukkit.event.world.ChunkLoadEvent;
import org.bukkit.event.world.ChunkUnloadEvent;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.java.JavaPlugin;

/** Keeps the inventories of containers for good, moves things between them and opens them, whether their chunks are loaded or not. */
public final class Steward extends JavaPlugin implements Listener {
    private final List<Container> states = new ArrayList<>();
    private final List<Inventory> held = new ArrayList<>();
    private final Random dice = new Random();
    private boolean works;
    private boolean busy;
    private int far;

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
        getServer().getScheduler().runTaskTimer(this, () -> sometimes(15), 1, 1);
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        if (command.getName().equals("reach")) {
            List<Inventory> barrels = held.stream().filter(inventory -> inventory.getSize() == 27).toList();
            ((Player) sender).openInventory(barrels.get(dice.nextInt(barrels.size())));
            return true;
        }
        switch (arguments[0]) {
            case "hold" -> {
                World world = Bukkit.getWorlds().getFirst();
                for (int i = 1; i < arguments.length; i += 3) {
                    Container container = (Container) world.getBlockAt(Integer.parseInt(arguments[i]), Integer.parseInt(arguments[i + 1]),
                            Integer.parseInt(arguments[i + 2])).getState(false);
                    states.add(container);
                    held.add(container.getInventory());
                    if (container instanceof Chest half) {
                        states.add(half);
                        held.add(half.getBlockInventory());
                    }
                }
                getLogger().info("The steward holds " + held.stream().mapToInt(Inventory::getSize).sum() + " slots");
            }
            case "act" -> {
                far = 0;
                for (int i = Integer.parseInt(arguments[1]); i > 0; i--) {
                    act();
                }
                getLogger().info("The steward did " + arguments[1] + " deeds, " + far + " of them with chunks that were not loaded");
            }
            case "work" -> works = true;
            case "rest" -> {
                works = false;
                getLogger().info("The steward rests");
            }
            default -> throw new IllegalArgumentException(arguments[0]);
        }
        return true;
    }

    @EventHandler
    public void onLoad(ChunkLoadEvent event) {
        sometimes(4);
    }

    @EventHandler
    public void onUnload(ChunkUnloadEvent event) {
        sometimes(4);
    }

    @EventHandler
    public void onClose(InventoryCloseEvent event) {
        sometimes(4);
    }

    private void sometimes(int of) {
        if (!works || busy || dice.nextInt(of) > 0) {
            return;
        }
        busy = true; // or a chunk that comes because of a deed would bring another one in between
        try {
            act();
        } finally {
            busy = false;
        }
    }

    private void act() {
        int from = dice.nextInt(held.size());
        int to = dice.nextInt(held.size());
        if (!loaded(from) || !loaded(to)) {
            far++;
        }
        if (dice.nextInt(6) == 0) {
            states.get(from).update(true);
            return;
        }
        int a = dice.nextInt(held.get(from).getSize());
        int b = dice.nextInt(held.get(to).getSize());
        ItemStack one = held.get(from).getItem(a);
        ItemStack other = held.get(to).getItem(b);
        held.get(from).setItem(a, other);
        held.get(to).setItem(b, one);
    }

    private boolean loaded(int i) {
        return states.get(i).getWorld().isChunkLoaded(states.get(i).getX() >> 4, states.get(i).getZ() >> 4);
    }
}
