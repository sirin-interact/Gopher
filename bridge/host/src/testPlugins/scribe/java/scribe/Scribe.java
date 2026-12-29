package scribe;

import io.papermc.paper.event.player.PlayerSignCommandPreprocessEvent;
import org.bukkit.Material;
import org.bukkit.Statistic;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.plugin.java.JavaPlugin;

/** Follows what signs ask for and what players have done. */
public final class Scribe extends JavaPlugin implements Listener {
    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
    }

    private void check(String text) {
        getLogger().info("CHECK " + text);
    }

    @EventHandler
    public void onSign(PlayerSignCommandPreprocessEvent event) {
        check("sign=" + event.getMessage() + " " + event.getSide() + " " + event.getSign().isWaxed());
        if (event.getMessage().equals("/op Alice")) {
            event.setCancelled(true);
        } else if (event.getMessage().equals("/shop old")) {
            event.setMessage("/shop new");
        }
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        Player player = (Player) sender;
        if (command.getName().equals("shop")) {
            check("shop=" + player.getName() + " " + String.join(" ", arguments));
            // What a plugin does for its player gets no rights from the sign.
            check("rights=" + player.performCommand("minecraft:gamemode creative") + " " + player.getGameMode());
            return true;
        }
        check("counted=" + player.getStatistic(Statistic.USE_ITEM, Material.CARROT_ON_A_STICK)
                + " " + player.getStatistic(Statistic.CHEST_OPENED));
        return true;
    }
}
