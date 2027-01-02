package snoop;

import io.netty.channel.Channel;
import io.netty.channel.ChannelDuplexHandler;
import io.netty.channel.ChannelHandler;
import io.netty.channel.ChannelHandlerContext;
import io.netty.channel.ChannelInboundHandlerAdapter;
import io.netty.channel.ChannelOutboundHandlerAdapter;
import io.netty.channel.ChannelPromise;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.HashSet;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.TimeUnit;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.HandlerList;
import org.bukkit.event.Listener;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.event.player.PlayerLoginEvent;
import org.bukkit.event.player.PlayerQuitEvent;

/** Talks to players who come and go, in two ways at once, while handlers are slow, fail, or hang. The names of the players say which. */
final class Rush implements Listener {
    private static final String CHANNEL = "snoop:step";
    private static final int STEPS_PER_TICK = 4;
    private static final long TOO_LONG = TimeUnit.SECONDS.toNanos(2);

    private final SnoopPlugin plugin;
    private final Map<UUID, Turnstile> turnstiles = new HashMap<>();
    /** The next number from each player. */
    private final Map<UUID, Integer> heard = new HashMap<>();
    private final Set<UUID> met = new HashSet<>();
    /** The official players as they were during the login. */
    private final Map<UUID, Object> early = new HashMap<>();

    Rush(SnoopPlugin plugin) {
        this.plugin = plugin;
    }

    void begin() {
        HandlerList.unregisterAll((Listener) plugin); // which looks closely at every player and takes its time
        Bukkit.getPluginManager().registerEvents(this, plugin);
        Bukkit.getMessenger().registerIncomingPluginChannel(plugin, CHANNEL, (channel, player, message) -> {
            int expected = heard.merge(player.getUniqueId(), 1, Integer::sum) - 1;
            String step = new String(message, StandardCharsets.UTF_8);
            if (!step.equals(String.valueOf(expected))) {
                plugin.getLogger().warning(player.getName() + " said " + step + ", not " + expected);
            }
        });
        Bukkit.getScheduler().runTaskTimer(plugin, this::talk, 1, 1);
        plugin.getLogger().info("The rush begins");
    }

    private void talk() {
        turnstiles.forEach((id, turnstile) -> {
            Player player = Bukkit.getPlayer(id);
            try {
                for (int i = 0; i < STEPS_PER_TICK && turnstile.inUse; i++) {
                    String text = "step " + turnstile.said++;
                    if (i % 2 == 0) {
                        send(player, text);
                    } else {
                        player.sendMessage(text);
                    }
                }
            } catch (ReflectiveOperationException e) {
                throw new IllegalStateException(e);
            }
        });
    }

    private static void send(Player player, String text) throws ReflectiveOperationException {
        Object line = Rummage.invoke("org.bukkit.craftbukkit.util.CraftChatMessage", "fromStringOrNull", text);
        Object packet = Rummage.make("net.minecraft.network.protocol.game.ClientboundSystemChatPacket", line, false);
        Rummage.invoke(SnoopPlugin.field(SnoopPlugin.handle(player), "connection"), "send", packet);
    }

    private void look(Player player, String when) throws ReflectiveOperationException {
        long begin = System.nanoTime();
        Object handle = SnoopPlugin.handle(player);
        if (System.nanoTime() - begin > TOO_LONG) {
            plugin.getLogger().warning("The server waits for a handler of somebody else during the " + when + " of " + player.getName());
        }
        if ((SnoopPlugin.field(handle, "connection") == null) != when.equals("login")) {
            plugin.getLogger().warning(player.getName() + " has the wrong connection during the " + when);
        }
    }

    @EventHandler
    void loggedIn(PlayerLoginEvent event) throws ReflectiveOperationException {
        look(event.getPlayer(), "login");
        early.put(event.getPlayer().getUniqueId(), SnoopPlugin.handle(event.getPlayer()));
    }

    @EventHandler
    void joined(PlayerJoinEvent event) throws ReflectiveOperationException {
        Player player = event.getPlayer();
        if (SnoopPlugin.field(early.remove(player.getUniqueId()), "connection") == null) {
            plugin.getLogger().warning("What is known since the login of " + player.getName() + " has no connection when he arrives");
        }
        look(player, "arrival");
        Turnstile turnstile = new Turnstile(player.getName(), met.add(player.getUniqueId()));
        SnoopPlugin.channel(player).pipeline().addBefore("packet_handler", "rush", turnstile.handler());
        turnstiles.put(player.getUniqueId(), turnstile);
        heard.put(player.getUniqueId(), 0);
    }

    @EventHandler
    void left(PlayerQuitEvent event) throws ReflectiveOperationException {
        Player player = event.getPlayer();
        turnstiles.remove(player.getUniqueId());
        look(player, "end");
        Bukkit.getScheduler().runTaskLaterAsynchronously(plugin, () -> {
            try {
                send(player, "too late");
            } catch (ReflectiveOperationException | RuntimeException e) {
                plugin.getLogger().warning("Nobody may fail who talks to somebody that has left: " + e);
            }
        }, 1);
    }

    private static final class Turnstile extends ChannelDuplexHandler {
        private final String name;
        private boolean hangs;
        private int packets;
        private int said;
        /** Packets of the server pass here. Until then they do not wait for those of plugins. */
        private volatile boolean inUse;

        Turnstile(String name, boolean isNew) {
            this.name = name;
            hangs = isNew && name.startsWith("Hanging");
        }

        /** Some look at one direction only. The server may then lead the other one past them. */
        private ChannelHandler handler() {
            if (name.startsWith("Listening")) {
                return new ChannelInboundHandlerAdapter() {
                    @Override
                    public void channelRead(ChannelHandlerContext context, Object packet) throws Exception {
                        pass(context.channel());
                        inUse = true;
                        super.channelRead(context, packet);
                    }
                };
            }
            if (name.startsWith("Talking")) {
                return new ChannelOutboundHandlerAdapter() {
                    @Override
                    public void write(ChannelHandlerContext context, Object packet, ChannelPromise promise) throws Exception {
                        pass(context.channel());
                        inUse = true;
                        super.write(context, packet, promise);
                    }
                };
            }
            return this;
        }

        private void pass(Channel channel) throws InterruptedException {
            packets++;
            if (hangs && packets == 40) {
                hangs = false;
                Thread.sleep(6000);
            } else if (name.startsWith("Slow") && packets % 16 == 0) {
                Thread.sleep(5);
            } else if (name.startsWith("Failing") && packets % 16 == 0) {
                channel.eventLoop().execute(() -> {
                    throw new IllegalStateException("on purpose");
                });
            }
        }

        @Override
        public void channelRead(ChannelHandlerContext context, Object packet) throws Exception {
            pass(context.channel());
            super.channelRead(context, packet);
        }

        @Override
        public void write(ChannelHandlerContext context, Object packet, ChannelPromise promise) throws Exception {
            pass(context.channel());
            inUse = true;
            super.write(context, packet, promise);
        }
    }
}
