package surveyor;

import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.plugin.java.JavaPlugin;

/** Asks blocks for what only they know. The command names a class of this package and a place. */
public final class SurveyorPlugin extends JavaPlugin {
    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] words) {
        try {
            Part part = (Part) Class.forName("surveyor." + words[0]).getDeclaredConstructor().newInstance();
            part.plugin = this;
            part.player = (Player) sender;
            part.world = part.player.getWorld();
            part.survey(Integer.parseInt(words[1]), Integer.parseInt(words[2]), Integer.parseInt(words[3]));
            return true;
        } catch (ReflectiveOperationException e) {
            throw new IllegalArgumentException(e);
        }
    }
}
