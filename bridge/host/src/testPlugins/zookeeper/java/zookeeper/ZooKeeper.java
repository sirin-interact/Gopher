package zookeeper;

import java.util.List;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.plugin.java.JavaPlugin;

/** Calls methods of beings that plugins seldom need, and looks whether the game does what they promise. Each file beside Part is a part. */
public final class ZooKeeper extends JavaPlugin {
    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] args) {
        try {
            Part part = Class.forName("zookeeper." + args[0]).asSubclass(Part.class).getDeclaredConstructor().newInstance();
            part.zoo = this;
            part.look();
        } catch (ReflectiveOperationException | RuntimeException e) {
            getSLF4JLogger().error("cannot look at {}", List.of(args), e);
        }
        return true;
    }
}
