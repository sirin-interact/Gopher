package rude;

import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.plugin.java.JavaPlugin;

/** Does everything a plugin must not do: hold the server up, end its process, and stay when the server stops. */
public final class RudePlugin extends JavaPlugin {
    @Override
    public void onEnable() {
        new Thread(RudePlugin::sleepForever, "rude worker").start();
        Runtime.getRuntime().addShutdownHook(new Thread(RudePlugin::sleepForever, "rude hook"));
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        if (command.getName().equals("collapse")) {
            Runtime.getRuntime().halt(3);
        }
        while (true) {
            Thread.onSpinWait();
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
        throw new IllegalStateException("RudePlugin fails on purpose");
    }

    /** Nobody uses this class before the end. */
    static final class Late { }
}
