package io.papermc.paper.configuration;

import org.bukkit.Bukkit;

/** Plugins recognise Paper by this class, and ask it which proxy tells who the players are. */
public final class GlobalConfiguration {
    private static final GlobalConfiguration ONLY = new GlobalConfiguration();

    public final Proxies proxies = new Proxies();

    private GlobalConfiguration() {}

    public static GlobalConfiguration get() {
        return ONLY;
    }

    /** Called when the settings of the server are known. */
    public static void adopt(boolean velocity, boolean bungee) {
        ONLY.proxies.velocity.enabled = velocity;
        ONLY.proxies.velocity.onlineMode = velocity && ONLY.proxies.isProxyOnlineMode();
        ONLY.proxies.bungeeCord.enabled = bungee && !velocity;
        ONLY.proxies.bungeeCord.onlineMode = bungee && !velocity && ONLY.proxies.isProxyOnlineMode();
    }

    public static final class Proxies {
        public final Velocity velocity = new Velocity();
        public final BungeeCord bungeeCord = new BungeeCord();

        private Proxies() {}

        public boolean isProxyOnlineMode() {
            return Bukkit.getServerConfig().isProxyOnlineMode();
        }

        public static final class Velocity {
            public boolean enabled;
            public boolean onlineMode;

            private Velocity() {}
        }

        public static final class BungeeCord {
            public boolean enabled;
            public boolean onlineMode;

            private BungeeCord() {}
        }
    }
}
