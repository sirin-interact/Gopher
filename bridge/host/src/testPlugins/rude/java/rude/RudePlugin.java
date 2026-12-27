package rude;

import org.bukkit.plugin.java.JavaPlugin;

/** Does everything a plugin must not do when the server stops. */
public final class RudePlugin extends JavaPlugin {
    @Override
    public void onEnable() {
        new Thread(RudePlugin::sleepForever, "rude worker").start();
        Runtime.getRuntime().addShutdownHook(new Thread(RudePlugin::sleepForever, "rude hook"));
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
}
