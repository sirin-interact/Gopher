package patient;

import org.bukkit.Bukkit;
import org.bukkit.Chunk;
import org.bukkit.Location;
import org.bukkit.World;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.plugin.java.JavaPlugin;

/** Wants chunks at once that nobody has made yet. */
public final class PatientPlugin extends JavaPlugin {
    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        World world = Bukkit.getWorlds().getFirst();
        int x = Integer.parseInt(arguments[0]);
        int count = Integer.parseInt(arguments[1]);
        for (int z = 0; z < count; z++) {
            Chunk chunk = world.getChunkAt(x, z, true);
            if (!chunk.isLoaded() || chunk.getX() != x || chunk.getZ() != z) {
                throw new IllegalStateException("chunk " + x + " " + z + " is not there");
            }
        }
        if (arguments.length > 2) {
            Player player = Bukkit.getPlayerExact(arguments[2]);
            Location to = new Location(world, x * 16 + 8.5, 250, 8.5);
            if (!player.teleport(to) || player.getLocation().distance(to) > 0.01) {
                throw new IllegalStateException("the player is not there");
            }
        }
        getLogger().info("Fetched " + count + " chunks");
        return true;
    }
}
