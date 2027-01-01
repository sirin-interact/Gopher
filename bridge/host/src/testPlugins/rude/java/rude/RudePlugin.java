package rude;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.ExecutionException;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.event.Event;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.EntityPickupItemEvent;
import org.bukkit.event.entity.ItemSpawnEvent;
import org.bukkit.event.entity.PlayerDeathEvent;
import org.bukkit.event.inventory.InventoryClickEvent;
import org.bukkit.event.inventory.InventoryCloseEvent;
import org.bukkit.event.player.PlayerDropItemEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.java.JavaPlugin;

/** Does everything a plugin must not do: hold the server up, end its process, and stay when the server stops. */
public final class RudePlugin extends JavaPlugin implements Listener {
    private static final List<byte[]> HOARD = new ArrayList<>();
    private static final int PIECE = 1 << 20;

    private static volatile boolean leaving;
    private volatile String way = "";
    private volatile String moment = "";

    @Override
    public void onEnable() {
        new Thread(RudePlugin::sleepForever, "rude worker").start();
        Runtime.getRuntime().addShutdownHook(new Thread(() -> {
            if (!leaving) {
                sleepForever();
            }
        }, "rude hook"));
        getServer().getPluginManager().registerEvents(this, this);
        Path early = getDataFolder().toPath().resolve("enable");
        if (Files.exists(early)) {
            try {
                ruin(Files.readString(early).trim());
            } catch (IOException e) {
                throw new IllegalStateException(e);
            }
        }
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        switch (command.getName()) {
            case "collapse" -> Runtime.getRuntime().halt(3);
            case "hang" -> ruin("spin");
            case "vault" -> ((Player) sender).openInventory(new Vault(this).content);
            case "ruin" -> {
                if (arguments.length == 1) {
                    ruin(arguments[0]);
                } else if (arguments[1].equals("Thread")) {
                    new Thread(() -> ruin(arguments[0]), "rude thread").start();
                } else {
                    way = arguments[0];
                    moment = arguments[1];
                }
                getLogger().info("The ruin is prepared");
            }
            default -> throw new IllegalArgumentException(command.getName());
        }
        return true;
    }

    /** A place for things that only this plugin knows. It gives them back as soon as the player closes it. */
    private static final class Vault implements InventoryHolder {
        final Inventory content;

        Vault(RudePlugin plugin) {
            content = plugin.getServer().createInventory(this, 27);
        }

        @Override
        public Inventory getInventory() {
            return content;
        }
    }

    private void at(Event event) {
        if (event.getClass().getSimpleName().equals(moment)) {
            ruin(way);
        }
    }

    @EventHandler
    public void on(InventoryClickEvent event) {
        at(event);
    }

    @EventHandler
    public void on(PlayerDropItemEvent event) {
        at(event);
    }

    @EventHandler
    public void on(EntityPickupItemEvent event) {
        at(event);
    }

    @EventHandler
    public void on(ItemSpawnEvent event) {
        at(event);
    }

    @EventHandler
    public void on(PlayerDeathEvent event) {
        at(event);
    }

    @EventHandler
    public void on(PlayerQuitEvent event) {
        at(event);
    }

    @EventHandler
    public void on(InventoryCloseEvent event) {
        at(event);
        if (event.getInventory().getHolder() instanceof Vault vault) {
            for (ItemStack item : vault.content.getContents()) {
                if (item != null) {
                    event.getPlayer().getInventory().addItem(item).values().forEach(rest ->
                            event.getPlayer().getWorld().dropItem(event.getPlayer().getLocation(), rest));
                }
            }
            vault.content.clear();
        }
    }

    private void ruin(String how) {
        switch (how) {
            case "halt" -> Runtime.getRuntime().halt(3);
            case "exit" -> {
                leaving = true;
                System.exit(4);
            }
            case "memory" -> {
                while (true) {
                    HOARD.add(new byte[PIECE]);
                }
            }
            case "leak" -> {
                while (true) {
                    try {
                        HOARD.add(new byte[PIECE]);
                    } catch (OutOfMemoryError full) {
                        Thread.yield();
                    }
                }
            }
            case "stack" -> ruin(how);
            case "native" -> crash();
            case "sleep" -> sleepForever();
            case "deadlock" -> {
                try {
                    getServer().getScheduler().callSyncMethod(this, () -> true).get();
                } catch (InterruptedException | ExecutionException e) {
                    throw new IllegalStateException(e);
                }
            }
            case "spin" -> {
                while (true) {
                    Thread.onSpinWait();
                }
            }
            default -> throw new IllegalArgumentException(how);
        }
    }

    private static void crash() {
        try {
            var field = Class.forName("sun.misc.Unsafe").getDeclaredField("theUnsafe");
            field.setAccessible(true);
            Object unsafe = field.get(null);
            unsafe.getClass().getMethod("putAddress", long.class, long.class).invoke(unsafe, 0L, 1L);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    private static void sleepForever() {
        while (true) {
            try {
                Thread.sleep(Long.MAX_VALUE);
            } catch (InterruptedException ignored) {
                continue;
            }
        }
    }

    @Override
    public void onDisable() {
        if (moment.equals("disable")) {
            ruin(way);
        }
        throw new IllegalStateException("RudePlugin fails on purpose");
    }

    /** Nobody uses this class before the end. */
    static final class Late { }
}
