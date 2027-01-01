package rules;

import io.papermc.paper.event.player.AsyncChatEvent;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.UUID;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;
import java.util.concurrent.atomic.AtomicReference;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.block.BlockBreakEvent;
import org.bukkit.event.block.BlockPlaceEvent;
import org.bukkit.event.player.AsyncPlayerPreLoginEvent;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.event.player.PlayerLoginEvent;
import org.bukkit.event.player.PlayerMoveEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.event.player.PlayerTeleportEvent;
import org.bukkit.event.world.ChunkLoadEvent;
import org.bukkit.event.world.ChunkUnloadEvent;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.java.JavaPlugin;

/** Reports what it finds in situations that surprise plugins. A script leads it through them. */
@SuppressWarnings({"deprecation", "removal"})
public final class RulesPlugin extends JavaPlugin implements Listener {
    private static final int FAR = 50;

    private final List<String> entered = Collections.synchronizedList(new ArrayList<>());
    private final List<String> priorities = new ArrayList<>();
    private final List<String> chunks = new ArrayList<>();
    private final List<Integer> steps = new ArrayList<>();
    private final StringBuffer tasks = new StringBuffer();
    private String situation = "";
    private int depth;
    private Player player;
    private Cow cow;
    private UUID cowId;
    private Block held;

    private void report(String name, Object value) {
        getLogger().info("CHECK " + name + "=" + value);
    }

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
        getServer().getPluginManager().registerEvents(new Second(), this);
    }

    private static String thread() {
        return Thread.currentThread().getName() + " " + Bukkit.isPrimaryThread();
    }

    // ---- what the script asks for ----

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] words) {
        World world = Bukkit.getWorlds().get(0);
        switch (words[0]) {
            case "next" -> situation = words[1];
            case "entered" -> report("entered", entered);
            case "priorities" -> report("priorities", priorities);
            case "moves" -> report("moves", steps);
            case "tasks" -> schedule();
            case "ran" -> report("ran", tasks);
            case "threads" -> threads();
            case "look" -> report("look", world.getBlockAt(
                    Integer.parseInt(words[1]), Integer.parseInt(words[2]), Integer.parseInt(words[3])).getType());
            case "chunk" -> {
                report("unloaded later", !world.isChunkLoaded(FAR, FAR) + " " + chunks);
                report("held block", held.getType() + " " + world.isChunkLoaded(FAR, FAR));
            }
            case "keep" -> {
                player = Bukkit.getPlayerExact(words[1]);
                player.setHealth(13);
                cow = world.spawn(player.getLocation(), Cow.class);
                cowId = cow.getUniqueId();
            }
            case "kept" -> kept();
            case "again" -> again();
            case "deep" -> {
                depth = 0;
                situation = "deep";
                player.teleport(player.getLocation().add(1, 0, 0));
                situation = "";
                report("nested", depth);
            }
            default -> throw new IllegalArgumentException(words[0]);
        }
        return true;
    }

    private void schedule() {
        var scheduler = Bukkit.getScheduler();
        scheduler.runTaskLater(this, () -> tasks.append('A'), 2);
        scheduler.runTaskLater(this, () -> tasks.append('B'), 1);
        scheduler.runTaskLater(this, () -> tasks.append('C'), 1);
        scheduler.runTaskLater(this, () -> tasks.append('D'), 2);
        scheduler.runTask(this, () -> tasks.append('E'));
        scheduler.runTask(this, () -> report("sync task", thread()));
    }

    private void threads() {
        Bukkit.getScheduler().runTaskAsynchronously(this, () -> {
            report("async task", Bukkit.isPrimaryThread());
            try {
                report("sync from async", Bukkit.getScheduler().callSyncMethod(this, RulesPlugin::thread).get());
            } catch (InterruptedException | ExecutionException e) {
                report("sync from async", e);
            }
            try {
                Bukkit.getPluginManager().callEvent(new ChunkUnloadEvent(Bukkit.getWorlds().get(0).getChunkAt(0, 0)));
                report("sync event from async", "allowed");
            } catch (IllegalStateException e) {
                report("sync event from async", "refused");
            }
        });
    }

    /** Both have left the core. Their last state stays readable, and nothing can be done to them. */
    private void kept() {
        Location place = player.getLocation();
        player.setHealth(1);
        player.setFoodLevel(1);
        player.sendMessage("CHECK nobody hears this");
        report("kept player", player.getName() + " online " + player.isOnline() + " valid " + player.isValid()
                + " health " + player.getHealth() + " food " + player.getFoodLevel() + " y " + place.getBlockY()
                + " teleported " + player.teleport(place));
    }

    private void again() {
        Player fresh = Bukkit.getPlayerExact(player.getName());
        report("new player", (fresh != player) + " online " + fresh.isOnline() + " old online " + player.isOnline());
        Entity found = Bukkit.getEntity(cowId);
        cow.setCustomName("nobody");
        report("new cow", (found != cow) + " valid " + found.isValid() + " old valid " + cow.isValid() + " same id "
                + (found.getEntityId() == cow.getEntityId()) + " name " + found.getCustomName());
        player = fresh;
    }

    // ---- what happens inside handlers ----

    @EventHandler
    public void onBreak(BlockBreakEvent event) throws InterruptedException {
        priorities.add("normal");
        Block block = event.getBlock();
        World world = block.getWorld();
        switch (situation) {
            case "threads" -> {
                AtomicReference<String> found = new AtomicReference<>("nothing");
                Thread worker = new Thread(() -> found.set(block.getType() + " " + event.getPlayer().getName()
                        + " " + Bukkit.isPrimaryThread()));
                worker.start();
                worker.join(5000);
                report("joined thread", found.get());
            }
            case "waiting" -> {
                Future<String> later = Bukkit.getScheduler().callSyncMethod(this, () -> "done");
                try {
                    report("waiting for the own thread", later.get(100, TimeUnit.MILLISECONDS));
                } catch (TimeoutException | ExecutionException e) {
                    report("waiting for the own thread", e.getClass().getSimpleName());
                }
            }
            case "replace" -> block.setType(Material.GOLD_BLOCK);
            case "load" -> {
                chunks.clear();
                boolean before = world.isChunkLoaded(FAR, FAR);
                world.getChunkAt(FAR, FAR).load();
                report("load in handler", before + " " + chunks + " " + world.isChunkLoaded(FAR, FAR));
                held = world.getBlockAt(FAR << 4, 63, FAR << 4);
            }
            case "unload" -> {
                chunks.clear();
                report("unload in handler", world.unloadChunk(FAR, FAR) + " " + chunks);
            }
            case "mutate" -> {
                int right = 0;
                for (int i = 0; i < 1000; i++) {
                    Block other = world.getBlockAt(i % 32, 70 + i / 1024, i / 32);
                    other.setType(Material.STONE);
                    right += other.getType() == Material.STONE ? 1 : 0;
                }
                report("mutated", right);
            }
            case "disable" -> {
                Plugin other = Bukkit.getPluginManager().getPlugin("PlainPlugin");
                world.addPluginChunkTicket(0, 0, other);
                Bukkit.getServer().allowPausing(other, false);
                int held = world.getPluginChunkTickets().size();
                Bukkit.getPluginManager().disablePlugin(other);
                report("tickets", held + " " + world.getPluginChunkTickets().size());
                report("disabled", other.isEnabled() + " " + Bukkit.getScheduler().getPendingTasks().stream()
                        .filter(task -> task.getOwner() == other).count());
            }
            case "slow" -> Thread.sleep(60);
            default -> report("before the effect", block.getType());
        }
        situation = "";
    }

    @EventHandler(priority = EventPriority.MONITOR)
    public void onBroken(BlockBreakEvent event) {
        priorities.add("monitor");
    }

    @EventHandler(priority = EventPriority.LOWEST)
    public void onBreaking(BlockBreakEvent event) {
        priorities.clear();
        priorities.add("lowest");
    }

    /** Registered after the main class, so its handler of the same priority runs later. */
    private final class Second implements Listener {
        @EventHandler
        public void onBreak(BlockBreakEvent event) {
            priorities.add("second");
        }
    }

    @EventHandler
    public void onPlace(BlockPlaceEvent event) {
        report("placed", event.getBlockReplacedState().getType() + " " + event.getBlock().getType() + " "
                + event.getBlock().getWorld().getBlockAt(event.getBlock().getLocation()).getType());
    }

    @EventHandler
    public void onTeleport(PlayerTeleportEvent event) {
        if (!situation.equals("deep")) {
            return;
        }
        depth++;
        try {
            event.getPlayer().teleport(event.getTo().clone().add(1, 0, 0));
        } catch (IllegalStateException e) {
            report("too deep", depth);
        }
    }

    @EventHandler
    public void onMove(PlayerMoveEvent event) {
        steps.add(event.getTo().getBlockX());
    }

    @EventHandler
    public void onLoad(ChunkLoadEvent event) {
        if (event.getChunk().getX() == FAR) {
            chunks.add("load");
        }
    }

    @EventHandler
    public void onUnload(ChunkUnloadEvent event) {
        if (event.getChunk().getX() == FAR) {
            chunks.add("unload");
        }
    }

    // ---- coming and going ----

    @EventHandler
    public void onPreLogin(AsyncPlayerPreLoginEvent event) {
        entered.add("prelogin " + Bukkit.isPrimaryThread());
    }

    @EventHandler
    public void onLogin(PlayerLoginEvent event) {
        entered.add("login " + Bukkit.isPrimaryThread() + " " + event.getPlayer().isOnline());
    }

    @EventHandler
    public void onJoin(PlayerJoinEvent event) {
        entered.add("join " + Bukkit.isPrimaryThread() + " " + event.getPlayer().isOnline());
    }

    @EventHandler
    public void onQuit(PlayerQuitEvent event) {
        report("quitting", event.getPlayer().isOnline() + " "
                + event.getPlayer().getWorld().getPlayers().contains(event.getPlayer()));
    }

    @EventHandler
    public void onChat(AsyncChatEvent event) {
        report("chat", event.isAsynchronous() + " " + Bukkit.isPrimaryThread());
    }
}
