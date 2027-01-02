package gauge;

import com.destroystokyo.paper.event.server.ServerTickEndEvent;
import com.destroystokyo.paper.event.server.ServerTickStartEvent;
import java.lang.management.ManagementFactory;
import java.time.Duration;
import javax.management.MBeanServer;
import javax.management.ObjectName;
import org.bukkit.GameRule;
import org.bukkit.World;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.player.PlayerMoveEvent;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.scheduler.BukkitRunnable;

/** Watches how the server keeps up, and slows it down. */
public final class Gauge extends JavaPlugin implements Listener {
    private int begun;
    private int ended;
    private int crooked;
    private double millis;
    private int inEvents;

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
    }

    @EventHandler
    public void on(ServerTickStartEvent event) {
        begun = event.getTickNumber();
        crooked += begun == getServer().getCurrentTick() ? 0 : 1;
    }

    @EventHandler
    public void on(ServerTickEndEvent event) {
        ended++;
        crooked += event.getTickNumber() == begun ? 0 : 1;
        double whole = event.getTickDuration() + event.getTimeRemaining() / 1e6;
        crooked += event.getTickDuration() > 0 && whole < 51 ? 0 : 1;
        millis += event.getTickDuration();
    }

    @EventHandler
    public void on(PlayerMoveEvent event) {
        burn(inEvents);
    }

    private static void burn(int millis) {
        for (long end = System.nanoTime() + millis * 1_000_000L; System.nanoTime() < end;) {
            Thread.onSpinWait();
        }
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] args) {
        switch (args[0]) {
            case "ticks" -> {
                getLogger().info("ticks " + (ended > 20) + " crooked " + crooked + " average " + (millis / ended > 0 && millis / ended < 50)
                        + " tps " + (getServer().getTPS()[0] > 15) + " times " + (getServer().getAverageTickTime() < 50));
                ended = 0;
                millis = 0;
            }
            case "machine" -> machine();
            case "world" -> {
                World world = getServer().getWorlds().getFirst();
                getLogger().info("world " + world.getTileEntityCount() + " " + world.getTickableTileEntityCount()
                        + " " + world.getGameRuleDefault(GameRule.RANDOM_TICK_SPEED)
                        + " " + world.getGameRuleDefault(GameRule.KEEP_INVENTORY) + " " + world.getGameRuleDefault(GameRule.MOB_GRIEFING));
            }
            case "slow" -> {
                int millis = Integer.parseInt(args[1]);
                inEvents = Integer.parseInt(args[2]);
                new BukkitRunnable() {
                    @Override
                    public void run() {
                        burn(millis);
                    }
                }.runTaskTimer(this, 0, 1);
            }
            default -> {
                return false;
            }
        }
        return true;
    }

    /** Whether the numbers of Java count more than its own process. */
    private void machine() {
        try {
            com.sun.management.OperatingSystemMXBean system =
                    (com.sun.management.OperatingSystemMXBean) ManagementFactory.getOperatingSystemMXBean();
            long own = ProcessHandle.current().info().totalCpuDuration().orElse(Duration.ZERO).toNanos();
            long all = system.getProcessCpuTime();
            MBeanServer beans = ManagementFactory.getPlatformMBeanServer();
            long asked = (long) beans.getAttribute(new ObjectName("java.lang:type=OperatingSystem"), "ProcessCpuTime");
            long heap = Runtime.getRuntime().totalMemory();
            long memory = ManagementFactory.getMemoryMXBean().getHeapMemoryUsage().getCommitted();
            system.getProcessCpuLoad();
            burn(400);
            double load = system.getProcessCpuLoad();
            getLogger().info("machine cpu " + (all > own + 100_000_000 && asked >= all) + " memory " + (memory > heap + (32 << 20))
                    + " load " + (load > 0 && load < 1));
        } catch (Exception e) {
            throw new IllegalStateException(e);
        }
    }
}
