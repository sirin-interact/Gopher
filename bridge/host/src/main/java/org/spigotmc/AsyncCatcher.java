package org.spigotmc;

import org.bukkit.Bukkit;

/** Plugins complain here about work on the wrong thread, and some switch it off. */
public final class AsyncCatcher {
    public static boolean enabled = true;

    private AsyncCatcher() {}

    public static void catchOp(String what) {
        if (enabled && !Bukkit.isPrimaryThread()) {
            throw new IllegalStateException("only the server thread may do this: " + what);
        }
    }
}
