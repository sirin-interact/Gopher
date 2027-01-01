package snoop;

import com.destroystokyo.paper.event.player.PlayerUseUnknownEntityEvent;
import io.netty.buffer.ByteBuf;
import io.netty.channel.Channel;
import io.netty.channel.ChannelDuplexHandler;
import io.netty.channel.ChannelHandlerContext;
import io.netty.channel.ChannelInboundHandlerAdapter;
import io.netty.channel.ChannelPromise;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import io.papermc.paper.command.brigadier.Commands;
import io.papermc.paper.plugin.lifecycle.event.types.LifecycleEvents;
import java.lang.reflect.Constructor;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.nio.charset.StandardCharsets;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.logging.Handler;
import java.util.logging.LogRecord;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.block.Container;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.CreatureSpawnEvent;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.event.player.PlayerKickEvent;
import org.bukkit.event.player.PlayerLoginEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.java.JavaPlugin;

/** Looks at packets and calls the official server like plugins that reach around the API. */
public final class SnoopPlugin extends JavaPlugin implements Listener {
    /** The start of these names is how the server finds out what a plugin needs. */
    private static final String INTERNALS = "net/minecraft/";
    private static final String CHANNEL = "snoop:data";

    private final Set<Channel> returned = new HashSet<>();
    private boolean grumbles;

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
        getLifecycleManager().registerEventHandler(LifecycleEvents.COMMANDS, event ->
                event.registrar().register(Commands.literal("whoami").executes(context -> {
                    ask(context.getSource());
                    return 1;
                }).build()));
        getServer().getMessenger().registerOutgoingPluginChannel(this, CHANNEL);
        getServer().getMessenger().registerIncomingPluginChannel(this, CHANNEL, (channel, player, message) -> {
            getLogger().info("Heard " + new String(message, StandardCharsets.UTF_8) + " from " + player.getName());
            player.sendPluginMessage(this, CHANNEL, message);
        });
    }

    private void proxy() throws ReflectiveOperationException {
        Object settings = Class.forName("io.papermc.paper.configuration.GlobalConfiguration").getMethod("get").invoke(null);
        Object velocity = field(field(settings, "proxies"), "velocity");
        getLogger().info("Velocity " + field(velocity, "enabled") + ", BungeeCord "
                + Class.forName("org.spigotmc.SpigotConfig").getField("bungee").getBoolean(null) + ", any "
                + Bukkit.getServerConfig().isProxyEnabled());
    }

    /** Command libraries look for methods that take exactly the class of the source. */
    private void ask(CommandSourceStack source) {
        try {
            Player player = (Player) source.getSender();
            Location far = player.getLocation().add(5, 1, 0);
            CommandSourceStack there = source.withLocation(far);
            boolean fits = source.getClass().getName().equals("net.minecraft.commands.CommandSourceStack")
                    && call(source, "getPlayerOrException") == handle(player) && source.getExecutor() == player
                    && source.getLocation().equals(player.getLocation()) && there.getLocation().equals(far)
                    && there.withExecutor(player).getSender() == player;
            Object text = Rummage.invoke("org.bukkit.craftbukkit.util.CraftChatMessage", "fromStringOrNull", "The game answers");
            Rummage.invoke(there, "sendSystemMessage", text);
            getLogger().info("The source " + (fits ? "is" : "is not") + " what it should be");
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    /** At this time there is no connection yet that plugins could use. */
    @EventHandler
    void loggedIn(PlayerLoginEvent event) throws ReflectiveOperationException {
        if (field(handle(event.getPlayer()), "connection") != null) {
            getLogger().warning(event.getPlayer().getName() + " has a connection that leads nowhere");
        }
        if (grumbles) {
            throw new IllegalStateException("grumbles");
        }
    }

    /** Some plugins show errors to players, and that may fail as well. */
    private void grumble() {
        grumbles = true;
        getLogger().info("Grumbles from now on");
        getLogger().addHandler(new Handler() {
            @Override
            public void publish(LogRecord line) {
                throw new ExceptionInInitializerError("cannot even say so");
            }

            @Override
            public void flush() { }

            @Override
            public void close() { }
        });
    }

    @EventHandler
    void joined(PlayerJoinEvent event) throws ReflectiveOperationException {
        Object id = field(handle(event.getPlayer()), "id");
        if (!id.equals(event.getPlayer().getEntityId())) {
            getLogger().warning("The official player has the number " + id);
        }
        channel(event.getPlayer()).pipeline().addBefore("packet_handler", "snoop", new Snoop());
    }

    /** As long as somebody wants this, the server shows plugins the packets of everybody from the first one on. */
    @EventHandler
    void clicked(PlayerUseUnknownEntityEvent event) {
        getLogger().info(event.getPlayer().getName() + " clicked " + event.getEntityId() + " with " + event.getHand()
                + (event.isAttack() ? " to attack" : ""));
    }

    /** Somebody who leaves and comes back at once may be kicked as a second login before the server has heard that he left. */
    @EventHandler
    void kicked(PlayerKickEvent event) throws ReflectiveOperationException {
        Channel channel = channel(event.getPlayer());
        if (!channel.isOpen() && event.getCause() == PlayerKickEvent.Cause.DUPLICATE_LOGIN) {
            returned.add(channel);
        } else if (!channel.isOpen() || channel.pipeline().get("snoop") == null) {
            getLogger().warning("The connection of " + event.getPlayer().getName() + " is gone before he is kicked");
        }
    }

    /** Many plugins take their handler back here if it is still there, so it must not go at the same time. */
    @EventHandler
    void left(PlayerQuitEvent event) throws Exception {
        Player player = event.getPlayer();
        Channel channel = channel(player);
        boolean open = channel.isOpen();
        if (!open && !returned.remove(channel) && event.getReason() == PlayerQuitEvent.QuitReason.KICKED) {
            getLogger().warning("The connection of " + player.getName() + " is gone before he has left");
        }
        for (int round = 0; round < 2; round++) {
            if (channel.isOpen() != open || (channel.pipeline().get("snoop") != null) != open) {
                getLogger().warning(player.getName() + " leaves while his handlers go: " + open + " " + channel.pipeline().names());
            }
            Thread.sleep(30);
        }
        Bukkit.getScheduler().runTaskLaterAsynchronously(this, () -> {
            try {
                if (channel(player) != channel || channel.isOpen()) {
                    getLogger().warning("The connection of " + player.getName() + " is still open");
                }
                getLogger().info("Remembers " + player.getName() + ", who is " + field(handle(player), "gameProfile"));
            } catch (Throwable e) {
                getLogger().warning("Forgot " + player.getName() + ": " + e);
            }
        }, 5);
    }

    private static final class Snoop extends ChannelDuplexHandler {
        @Override
        public void write(ChannelHandlerContext context, Object packet, ChannelPromise promise) throws Exception {
            super.write(context, packet, promise);
        }
    }

    static Object call(Object target, String name) throws ReflectiveOperationException {
        Method method = target.getClass().getMethod(name);
        return method.invoke(target);
    }

    static Object field(Object target, String name) throws ReflectiveOperationException {
        for (Class<?> type = target.getClass(); type != null; type = type.getSuperclass()) {
            for (Field field : type.getDeclaredFields()) {
                if (field.getName().equals(name)) {
                    field.setAccessible(true);
                    return field.get(target);
                }
            }
        }
        throw new NoSuchFieldException(name);
    }

    static Object handle(Player player) throws ReflectiveOperationException {
        return call(player, "getHandle");
    }

    static Channel channel(Player player) throws ReflectiveOperationException {
        return (Channel) field(field(field(handle(player), "connection"), "connection"), "channel");
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        try {
            switch (arguments[0]) {
                case "later" -> later(channel(Bukkit.getPlayerExact(arguments[1])));
                case "fail" -> fail();
                case "trip" -> trip(channel(Bukkit.getPlayerExact(arguments[1])));
                case "beasts" -> beasts();
                case "tame" -> new Tamer(this, Bukkit.getPlayerExact(arguments[1])).run();
                case "rummage" -> rummage(Bukkit.getPlayerExact(arguments[1]));
                case "retitle" -> Rummage.retitle(Bukkit.getPlayerExact(arguments[1]));
                case "treasure" -> treasure(Bukkit.getPlayerExact(arguments[1]));
                case "count" -> getLogger().info(sender.getName() + " has "
                        + ((Player) sender).getInventory().all(Material.NETHER_STAR).values().stream().mapToInt(ItemStack::getAmount).sum() + " stars");
                case "grumble" -> grumble();
                case "proxy" -> proxy();
                case "pretend" -> pretend(Bukkit.getPlayerExact(arguments[1]));
                case "detour" -> detour(Bukkit.getPlayerExact(arguments[1]));
                case "echo" -> getLogger().info("Heard the command of " + sender.getName());
                case "crowd" -> crowd(Integer.parseInt(arguments[1]));
                case "rush" -> new Rush(this).begin();
                case "audit" -> audit(channel(Bukkit.getPlayerExact(arguments[1])));
                case "tickets" -> tickets(channel(Bukkit.getPlayerExact(arguments[1])));
                case "hang" -> hang(channel(Bukkit.getPlayerExact(arguments[1])));
                default -> getLogger().warning("Knows no " + arguments[0]);
            }
        } catch (Exception e) {
            throw new IllegalStateException(e);
        }
        return true;
    }

    /** Slow ticks let much arrive between two of them. */
    private void treasure(Player player) throws ReflectiveOperationException {
        Rummage.open(player, new ItemStack(Material.NETHER_STAR));
        int[] left = {20};
        Bukkit.getScheduler().runTaskTimer(this, task -> {
            try {
                Thread.sleep(45);
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
            }
            if (--left[0] == 0) {
                task.cancel();
            }
        }, 1, 1);
    }

    /** Hands over a packet as if the client had sent it, without the context that only handlers have. */
    private void pretend(Player player) throws ReflectiveOperationException {
        Object connection = field(field(handle(player), "connection"), "connection");
        Class<?> packet = Class.forName("net.minecraft.network.protocol.Packet");
        Object command = Class.forName("net.minecraft.network.protocol.game.ServerboundChatCommandPacket")
                .getConstructor(String.class).newInstance("snoop echo");
        Method read = connection.getClass().getDeclaredMethod("channelRead0", ChannelHandlerContext.class, packet);
        read.setAccessible(true);
        channel(player).eventLoop().execute(() -> {
            try {
                read.invoke(connection, null, command);
            } catch (ReflectiveOperationException e) {
                getLogger().warning("The packet did not arrive: " + e.getCause());
            }
        });
    }

    /** Takes one packet to the server thread, where many plugins look at packets, and sends another one right behind it. */
    private void detour(Player player) throws ReflectiveOperationException {
        Object connection = field(field(handle(player), "connection"), "connection");
        Method send = connection.getClass().getMethod("send", Class.forName("net.minecraft.network.protocol.Packet"));
        channel(player).pipeline().addBefore("packet_handler", "detour", new ChannelDuplexHandler() {
            private boolean over;

            @Override
            public void write(ChannelHandlerContext context, Object packet, ChannelPromise promise) throws Exception {
                if (over || !packet.toString().contains("The first of two")) {
                    super.write(context, packet, promise);
                    return;
                }
                over = true;
                Bukkit.getScheduler().runTask(SnoopPlugin.this, () -> {
                    try {
                        send.invoke(connection, packet);
                    } catch (ReflectiveOperationException e) {
                        getLogger().warning("The packet did not leave: " + e.getCause());
                    }
                });
            }
        });
        Bukkit.getScheduler().runTaskLater(this, () -> {
            player.sendMessage("The first of two");
            player.sendMessage("The second of two");
        }, 2);
    }

    /** A plugin can install its next handler through the context it already has. */
    private void audit(Channel channel) {
        channel.eventLoop().execute(() -> {
            var pipeline = channel.pipeline();
            pipeline.replace("snoop", "snoop", new ChannelInboundHandlerAdapter());
            var context = pipeline.context("snoop");
            context.pipeline().addBefore("packet_handler", "audit", new ChannelDuplexHandler() {
                @Override
                public void write(ChannelHandlerContext ctx, Object packet, ChannelPromise promise) throws Exception {
                    if (packet.getClass().getSimpleName().equals("ClientboundSystemChatPacket")) {
                        String text = packet.toString();
                        String prefix = "packet-check-";
                        int at = text.indexOf(prefix);
                        if (at >= 0) {
                            char step = text.charAt(at + prefix.length());
                            getLogger().info("Packet check saw " + step);
                            if (step == 'C') {
                                promise.trySuccess();
                                return;
                            }
                            if (step == 'D') {
                                ctx.write(packet, ctx.newPromise());
                            }
                        }
                    }
                    super.write(ctx, packet, promise);
                }
            });
            getLogger().info("Packet check ready");
        });
    }

    /** Exercise the byte side of the encoder, including a write after the original mark. */
    private void tickets(Channel channel) {
        channel.eventLoop().execute(() -> {
            channel.pipeline().replace("snoop", "snoop", new ChannelInboundHandlerAdapter());
            channel.pipeline().addBefore("encoder", "tickets", new ChannelDuplexHandler() {
                private final byte[] prefix = "frame-check-".getBytes(StandardCharsets.UTF_8);
                private ByteBuf held;

                private int marker(ByteBuf bytes) {
                    for (int i = bytes.readerIndex(); i < bytes.writerIndex() - prefix.length; i++) {
                        int j = 0;
                        while (j < prefix.length && bytes.getByte(i + j) == prefix[j]) {
                            j++;
                        }
                        if (j == prefix.length) {
                            return i + j;
                        }
                    }
                    return -1;
                }

                @Override
                public void write(ChannelHandlerContext ctx, Object packet, ChannelPromise promise) throws Exception {
                    if (packet instanceof ByteBuf bytes && bytes.readableBytes() > 256) {
                        int at = marker(bytes);
                        if (at >= 0) {
                            switch (bytes.getByte(at)) {
                                case 'M' -> bytes.setByte(at, 'X');
                                case 'S' -> bytes.slice(at, 1).setByte(0, 'Y');
                                case 'N' -> bytes.nioBuffer(at, 1).put(0, (byte) 'W');
                                case 'D' -> ctx.write(bytes.retainedDuplicate(), ctx.newPromise());
                                case 'C' -> {
                                    bytes.release();
                                    promise.trySuccess();
                                    return;
                                }
                                case 'H' -> {
                                    held = bytes;
                                    promise.trySuccess();
                                    return;
                                }
                                case 'Z' -> {
                                    ctx.write(held, ctx.newPromise());
                                    held = null;
                                }
                            }
                        }
                    }
                    super.write(ctx, packet, promise);
                }

                @Override
                public void handlerRemoved(ChannelHandlerContext ctx) {
                    if (held != null) {
                        held.release();
                    }
                }
            });
            getLogger().info("Frame check ready");
        });
    }

    /** A handler that never returns, such as one that waits for something that waits for it. */
    private void hang(Channel channel) {
        channel.pipeline().addBefore("packet_handler", "hang", new ChannelDuplexHandler() {
            @Override
            public void write(ChannelHandlerContext context, Object packet, ChannelPromise promise) throws Exception {
                new CountDownLatch(1).await();
            }
        });
        getLogger().info("The handler hangs from now on");
    }

    /** A task for later must not keep the others waiting. */
    private void later(Channel channel) throws Exception {
        CountDownLatch over = new CountDownLatch(1);
        long begin = System.nanoTime();
        channel.eventLoop().schedule(() -> {
            getLogger().info("The later task ran after " + (System.nanoTime() - begin) / 1_000_000 + " ms");
            over.countDown();
        }, 3, TimeUnit.SECONDS);
        channel.eventLoop().submit(() -> { }).get(20, TimeUnit.SECONDS);
        getLogger().info(over.getCount() == 1 ? "Others did not wait" : "Others had to wait");
    }

    /** Adds the handler in the middle of a bundle, which begins with a packet that is nothing but the number 0. */
    private void trip(Channel channel) {
        channel.pipeline().remove("snoop");
        channel.pipeline().addBefore("encoder", "trip", new ChannelDuplexHandler() {
            @Override
            public void write(ChannelHandlerContext context, Object packet, ChannelPromise promise) throws Exception {
                if (packet instanceof ByteBuf bytes && bytes.readableBytes() == 1 && bytes.getByte(bytes.readerIndex()) == 0) {
                    context.channel().pipeline().remove(this);
                    context.channel().pipeline().addBefore("packet_handler", "snoop", new Snoop());
                }
                super.write(context, packet, promise);
            }
        });
        getLogger().info("The next bundle gets a handler in between");
    }

    /** Looks behind one entity of every type. */
    private void beasts() throws ReflectiveOperationException {
        World world = Bukkit.getWorlds().getFirst();
        int seen = 0;
        for (EntityType type : EntityType.values()) {
            if (type == EntityType.PLAYER || !type.isSpawnable()) {
                continue;
            }
            Entity entity;
            try {
                entity = world.spawnEntity(world.getSpawnLocation(), type);
            } catch (RuntimeException e) {
                continue; // others may not appear this way
            }
            entity.setCustomName("Beast");
            Object handle = call(entity, "getHandle");
            boolean same = call(handle, "getBukkitEntity") == entity && call(handle, "getId").equals(entity.getEntityId())
                    && call(handle, "getUUID").equals(entity.getUniqueId());
            String name = String.valueOf(call(call(handle, "getCustomName"), "getString"));
            if (!same || !name.equals("Beast") || call(handle, "getEntityData") == null) {
                getLogger().warning("There is something else behind " + type + ": " + handle);
            }
            if (type == EntityType.PIG) {
                masks(entity, handle);
            }
            entity.remove();
            seen++;
        }
        statue(world);
        idol(world);
        getLogger().info("Looked behind " + (seen > 100 ? "all" : seen) + " beasts");
    }

    /** A being of a class of the plugin falls like any other, because its tick goes on to that of the game. */
    private void statue(World world) throws ReflectiveOperationException {
        Location place = world.getSpawnLocation();
        place.setY(world.getHighestBlockYAt(place) + 6);
        Object level = call(world, "getHandle");
        Statue statue = (Statue) Statue.class.getConstructors()[0].newInstance(level, place.getX(), place.getY(), place.getZ());
        Rummage.invoke(level, "addFreshEntity", statue, CreatureSpawnEvent.SpawnReason.CUSTOM);
        Entity seen = (Entity) call(statue, "getBukkitEntity");
        Bukkit.getScheduler().runTaskLater(this, () -> {
            boolean fell = place.getY() - seen.getLocation().getY() > 4;
            getLogger().info("The statue " + (fell && statue.ticks > 10 ? "has come down" : "floats after " + statue.ticks + " ticks"));
            seen.remove();
        }, 40);
    }

    /** A being of a class of the plugin stays the same one in another world, and must not keep the former one in memory. */
    private void idol(World world) throws ReflectiveOperationException {
        Location place = world.getSpawnLocation();
        Object level = call(world, "getHandle");
        Object idol = Idol.class.getConstructors()[0].newInstance(level, place.getX(), place.getY(), place.getZ());
        Rummage.invoke(level, "addFreshEntity", idol, CreatureSpawnEvent.SpawnReason.CUSTOM);
        Entity seen = (Entity) call(idol, "getBukkitEntity");
        World other = Bukkit.getWorlds().get(1);
        Bukkit.getScheduler().runTaskLater(this, () -> {
            seen.teleport(other.getSpawnLocation());
            try {
                if (call(call(idol, "level"), "getWorld") != other || call(seen, "getHandle") != idol) {
                    getLogger().warning("The idol is in " + call(call(idol, "level"), "getWorld") + ", and there is " + call(seen, "getHandle"));
                }
            } catch (ReflectiveOperationException e) {
                throw new IllegalStateException(e);
            }
            seen.remove();
        }, 2);
    }

    /** A being behind the class of a plugin, which only adds to the one of the server, and one that is in no world yet. */
    private void masks(Entity pig, Object handle) throws ReflectiveOperationException {
        Constructor<?> maker = Mask.class.getConstructors()[0];
        LivingEntity mask = (LivingEntity) maker.newInstance(Bukkit.getServer(), handle);
        if (!mask.getName().equals("Mask") || mask.getHealth() != 10 || !mask.getUniqueId().equals(pig.getUniqueId())) {
            getLogger().warning("The mask is " + mask.getName() + " with " + mask.getHealth());
        }
        Object unborn = Rummage.make(handle.getClass().getName(), call(handle, "getType"), call(handle, "level"));
        LivingEntity early = (LivingEntity) maker.newInstance(Bukkit.getServer(), unborn);
        if (early.getWorld() != pig.getWorld() || early.getType() != EntityType.PIG || !early.getUniqueId().equals(call(unborn, "getUUID"))) {
            getLogger().warning("The one that is not there yet is " + early.getType() + " in " + early.getWorld());
        }
    }

    /** What a plugin puts into the official form of a chest has to be in the real one later. */
    private void rummage(Player player) throws ReflectiveOperationException {
        Block chest = player.getLocation().getBlock().getRelative(3, 0, 0);
        Rummage rummage = new Rummage(player, getLogger()::warning);
        rummage.run(chest);
        Bukkit.getScheduler().runTaskLater(this, () -> {
            try {
                rummage.look();
            } catch (ReflectiveOperationException e) {
                getLogger().warning("There is no crowd: " + e);
            }
            boolean kept = ((Container) chest.getState()).getInventory().containsAtLeast(new ItemStack(Material.GOLD_INGOT), 3);
            getLogger().info(kept ? "Rummaged through everything" : "The chest has lost the gold");
        }, 5);
    }

    private void fail() throws ReflectiveOperationException {
        Object server = call(Bukkit.getServer(), "getServer");
        Method execute = server.getClass().getMethod("execute", Runnable.class);
        Thread thread = new Thread(() -> {
            try {
                execute.invoke(server, (Runnable) () -> {
                    throw new IllegalStateException("on purpose");
                });
                execute.invoke(server, (Runnable) () -> getLogger().info("The next task runs"));
            } catch (ReflectiveOperationException e) {
                throw new IllegalStateException(e);
            }
        });
        thread.start();
    }

    /** Asks for everybody from several threads while the server does the same. */
    private void crowd(int millis) throws Exception {
        World world = Bukkit.getWorlds().getFirst();
        Object level = call(world, "getHandle");
        long end = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(millis);
        List<Thread> threads = List.of(new Thread(() -> ask(level, end)), new Thread(() -> ask(level, end)));
        threads.forEach(Thread::start);
        Bukkit.getScheduler().runTaskTimer(this, task -> {
            for (Player player : Bukkit.getOnlinePlayers()) {
                try {
                    handle(player);
                } catch (ReflectiveOperationException e) {
                    throw new IllegalStateException(e);
                }
            }
            if (System.nanoTime() > end) {
                task.cancel();
                getLogger().info("Nobody is stuck");
            }
        }, 1, 1);
    }

    private static void ask(Object level, long end) {
        while (System.nanoTime() < end) {
            try {
                call(level, "players");
            } catch (ReflectiveOperationException e) {
                throw new IllegalStateException(e);
            }
        }
    }
}
