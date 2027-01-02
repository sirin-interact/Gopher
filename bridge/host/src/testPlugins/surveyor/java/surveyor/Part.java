package surveyor;

import java.util.function.BooleanSupplier;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.entity.Player;
import org.bukkit.scheduler.BukkitRunnable;

/** Something that the plugin looks into, and what it needs for that. */
abstract class Part {
    private static final int PATIENCE = 200;
    SurveyorPlugin plugin;
    World world;
    Player player;

    abstract void survey(int x, int y, int z);

    final void say(String what, Object... values) {
        StringBuilder text = new StringBuilder("CHECK " + what + '=');
        for (Object value : values) {
            text.append(value).append(' ');
        }
        plugin.getLogger().info(text.append("done").toString());
    }

    /** Waits for something and goes on then, also when it never comes. */
    final void when(BooleanSupplier come, Runnable next) {
        new BukkitRunnable() {
            private int waited;

            @Override
            public void run() {
                if (come.getAsBoolean() || ++waited > PATIENCE) {
                    cancel();
                    next.run();
                }
            }
        }.runTaskTimer(plugin, 1, 1);
    }

    final Block put(int x, int y, int z, String block) {
        Block at = world.getBlockAt(x, y, z);
        at.setBlockData(plugin.getServer().createBlockData(block), false);
        return at;
    }
}
