package io.papermc.paper.configuration;

import org.bukkit.Bukkit;

/** Plugins recognise Paper by this class, and ask it whether a proxy checks who the players are. */
public final class GlobalConfiguration {
    private static final GlobalConfiguration ONLY = new GlobalConfiguration();

    public final Proxies proxies = new Proxies();

    private GlobalConfiguration() {}

    public static GlobalConfiguration get() {
        return ONLY;
    }

    public static final class Proxies {
        private Proxies() {}

        public boolean isProxyOnlineMode() {
            return Bukkit.getServerConfig().isProxyOnlineMode();
        }
    }
}
