package lurker;

import io.netty.buffer.ByteBuf;
import io.netty.channel.Channel;
import io.netty.channel.ChannelDuplexHandler;
import io.netty.channel.ChannelHandlerContext;
import io.netty.channel.ChannelInboundHandlerAdapter;
import io.netty.channel.ChannelPipeline;
import io.netty.channel.ChannelPromise;
import java.lang.reflect.Field;
import java.lang.reflect.InvocationHandler;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Proxy;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Random;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.title.Title;
import org.bukkit.Bukkit;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.scheduler.BukkitRunnable;

/** Joins connections in ways that tell nobody, and counts on the order of what it sends itself. */
public final class LurkerPlugin extends JavaPlugin implements Listener {
    private static final String INTERNALS = "net/minecraft/";
    private static final String EVENTS = "com.comphenix.protocol.events.";

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
    }

    /** Needs no packets itself, but the connection has a handler of a plugin from now on. */
    @EventHandler
    void joined(PlayerJoinEvent event) throws ReflectiveOperationException {
        channel(event.getPlayer()).pipeline().addBefore("packet_handler", "idle", new ChannelInboundHandlerAdapter() {});
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        try {
            Player player = Bukkit.getPlayerExact(arguments[1]);
            Channel channel = channel(player);
            switch (arguments[0]) {
                case "late" -> late(player, channel);
                case "quiet" -> quiet(player, channel);
                case "reach" -> reach(player, channel);
                case "field" -> field(player, channel);
                case "cut" -> channel.pipeline().remove("packet_handler");
                case "inner" -> inner(player);
                case "answer", "reply" -> answer(player, arguments[0]);
                case "async" -> async(player);
                case "storm" -> new Storm(player, channel).runTaskTimer(this, 1, 1);
                default -> throw new IllegalArgumentException(arguments[0]);
            }
            getLogger().info("Lurks " + arguments[0]);
        } catch (Exception e) {
            throw new IllegalStateException(e);
        }
        return true;
    }

    /** Most plugins add their handlers on the thread of the connection, which may have to do other things first. */
    private void late(Player player, Channel channel) {
        channel.eventLoop().execute(() -> {
            try {
                Thread.sleep(200);
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
            }
            channel.pipeline().addBefore("packet_handler", "late", new Seer("late"));
        });
        send(player, "late", "ABC");
    }

    /** Whoever does not flush gets his packet sent with the next one of the server. */
    private void quiet(Player player, Channel channel) throws Exception {
        for (String step : List.of("A", "C", "E")) {
            channel.write(chat("lurk-quiet-" + step));
            channel.eventLoop().submit(() -> {}).get();
            Thread.sleep(5);
            send(player, "quiet", step.equals("A") ? "B" : step.equals("C") ? "D" : "F");
        }
    }

    /** Plugins that find the methods by name, and the libraries of plugins, get the pipeline that nobody watches. */
    private void reach(Player player, Channel channel) throws ReflectiveOperationException {
        Object pipeline = ChannelHandlerContext.class.getMethod("pipeline").invoke(channel.pipeline().context("idle"));
        ((ChannelPipeline) pipeline).addBefore("packet_handler", "reach", new Seer("reach"));
        later(() -> send(player, "reach", "AB"));
    }

    private void field(Player player, Channel channel) throws ReflectiveOperationException {
        InvocationHandler spy = (self, method, arguments) -> {
            if (method.getName().startsWith("write")) {
                saw("field", arguments[0]);
            }
            try {
                return method.invoke(channel, arguments);
            } catch (InvocationTargetException e) {
                throw e.getCause();
            }
        };
        Object connection = connection(player);
        find(connection, "channel").set(connection, Proxy.newProxyInstance(Channel.class.getClassLoader(), new Class<?>[] {Channel.class}, spy));
        later(() -> send(player, "field", "AB"));
    }

    /** A listener that adds another one for the packet right behind the one that it gets. */
    private void inner(Player player) throws ReflectiveOperationException {
        boolean[] over = {false};
        listen("SYSTEM_CHAT", true, packet -> {
            if (saw("inner", packet).equals("lurk-inner-A") && !over[0]) {
                over[0] = true;
                listen("SET_TITLE_TEXT", true, next -> saw("inner", next));
            }
        });
        later(() -> {
            send(player, "inner", "A");
            title(player, "lurk-inner-B");
        });
    }

    /** A listener that sends something of its own before the packet that it gets, and something behind it. */
    private void answer(Player player, String what) throws ReflectiveOperationException {
        Object connection = connection(player);
        Object listener = listen("SYSTEM_CHAT", what.equals("reply"), packet -> {
            if (saw(what, packet).equals("lurk-" + what + "-B")) {
                send(connection, chat("lurk-" + what + "-A"));
            }
        });
        later(() -> {
            send(player, what, "B");
            title(player, "lurk-" + what + "-C");
            send(player, what, "D");
            title(player, "lurk-" + what + "-E");
            later(() -> forget(listener));
        });
    }

    private void async(Player player) throws ReflectiveOperationException {
        Object asynchronous = Class.forName("com.comphenix.protocol.ProtocolManager").getMethod("getAsynchronousManager").invoke(manager());
        Object handler = Class.forName("com.comphenix.protocol.AsynchronousManager")
                .getMethod("registerAsyncHandler", Class.forName(EVENTS + "PacketListener"))
                .invoke(asynchronous, listener("SET_SUBTITLE_TEXT", true, packet -> saw("async", packet)));
        handler.getClass().getMethod("start").invoke(handler);
        for (char step : "ABC".toCharArray()) {
            player.showTitle(Title.title(Component.text("-"), Component.text("lurk-async-" + step)));
        }
    }

    /** Sends numbered packets in all ways while others come and go that want to see them. */
    private final class Storm extends BukkitRunnable {
        private static final int TICKS = 210;
        private final Player player;
        private final Channel channel;
        private final Object connection;
        private final Random random = new Random(1);
        private final List<Integer> chats = new ArrayList<>();
        private final List<Integer> due = new ArrayList<>();
        private final Set<Integer> chatsSeen = ConcurrentHashMap.newKeySet();
        private final Set<Integer> titlesSeen = ConcurrentHashMap.newKeySet();
        private int tick;
        private int number;
        private int changes;
        private Runnable end;

        Storm(Player player, Channel channel) throws ReflectiveOperationException {
            this.player = player;
            this.channel = channel;
            connection = connection(player);
            listen("SYSTEM_CHAT", false, packet -> note(packet, chatsSeen));
        }

        private void note(Object packet, Set<Integer> seen) {
            Matcher marker = Pattern.compile("lurk-storm-(\\d+)")
                    .matcher(packet instanceof ByteBuf bytes ? bytes.toString(StandardCharsets.UTF_8) : packet.toString());
            if (marker.find()) {
                seen.add(Integer.valueOf(marker.group(1)));
            }
        }

        private Runnable somebody() throws ReflectiveOperationException {
            changes++;
            String name = "storm" + changes;
            ChannelDuplexHandler handler = new ChannelDuplexHandler() {
                @Override
                public void write(ChannelHandlerContext context, Object packet, ChannelPromise promise) throws Exception {
                    note(packet, titlesSeen);
                    super.write(context, packet, promise);
                }
            };
            switch (random.nextInt(3)) {
                case 0 -> channel.pipeline().addBefore("packet_handler", name, handler);
                case 1 -> channel.eventLoop().execute(() -> channel.pipeline().addBefore("packet_handler", name, handler));
                default -> {
                    Object listener = listen("SET_TITLE_TEXT", true, packet -> note(packet, titlesSeen));
                    return () -> forget(listener);
                }
            }
            return () -> channel.pipeline().remove(name);
        }

        @Override
        public void run() {
            try {
                int phase = tick % 30;
                if (phase == 29 && end != null) {
                    end.run();
                    end = null;
                }
                int begin = phase == 5 ? random.nextInt(6) : -1;
                for (int i = 0; i < 6 && tick < TICKS; i++) {
                    if (i == begin) {
                        end = somebody();
                    }
                    String text = "lurk-storm-" + number;
                    switch (random.nextInt(6)) {
                        case 0 -> {
                            player.sendMessage(text);
                            chats.add(number);
                        }
                        case 1 -> {
                            send(connection, chat(text));
                            chats.add(number);
                        }
                        case 2 -> {
                            channel.write(chat(text));
                            chats.add(number);
                        }
                        default -> {
                            title(player, text);
                            if (end != null && phase < 20) {
                                due.add(number);
                            }
                        }
                    }
                    number++;
                }
                if (tick++ == TICKS + 20) {
                    cancel();
                    chats.removeAll(chatsSeen);
                    due.removeAll(titlesSeen);
                    getLogger().info("Sent " + number + ", missed chats " + chats + " and titles " + due);
                }
            } catch (ReflectiveOperationException e) {
                throw new IllegalStateException(e);
            }
        }
    }

    private interface Packets {
        void see(Object packet) throws ReflectiveOperationException;
    }

    private Object listen(String kind, boolean anyThread, Packets packets) throws ReflectiveOperationException {
        Object listener = listener(kind, anyThread, packets);
        manage("addPacketListener", listener);
        return listener;
    }

    private void forget(Object listener) {
        try {
            manage("removePacketListener", listener);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    private static void manage(String method, Object listener) throws ReflectiveOperationException {
        Class.forName("com.comphenix.protocol.ProtocolManager").getMethod(method, Class.forName(EVENTS + "PacketListener"))
                .invoke(manager(), listener);
    }

    private static Object manager() throws ReflectiveOperationException {
        return Class.forName("com.comphenix.protocol.ProtocolLibrary").getMethod("getProtocolManager").invoke(null);
    }

    private Object listener(String kind, boolean anyThread, Packets packets) throws ReflectiveOperationException {
        Class<?> whitelist = Class.forName(EVENTS + "ListeningWhitelist");
        Object type = Class.forName("com.comphenix.protocol.PacketType$Play$Server").getField(kind).get(null);
        Object builder = whitelist.getMethod("newBuilder").invoke(null);
        builder.getClass().getMethod("types", Collection.class).invoke(builder, List.of(type));
        if (anyThread) {
            builder.getClass().getMethod("options", Collection.class)
                    .invoke(builder, List.of(Class.forName(EVENTS + "ListenerOptions").getField("ASYNC").get(null)));
        }
        Object wanted = builder.getClass().getMethod("build").invoke(builder);
        Class<?> listener = Class.forName(EVENTS + "PacketListener");
        InvocationHandler answers = (self, method, arguments) -> switch (method.getName()) {
            case "getPlugin" -> (Plugin) this;
            case "getSendingWhitelist" -> wanted;
            case "getReceivingWhitelist" -> whitelist.getField("EMPTY_WHITELIST").get(null);
            case "hashCode" -> System.identityHashCode(self);
            case "equals" -> self == arguments[0];
            case "toString" -> "Lurker";
            case "onPacketSending" -> {
                Object container = arguments[0].getClass().getMethod("getPacket").invoke(arguments[0]);
                packets.see(container.getClass().getMethod("getHandle").invoke(container));
                yield null;
            }
            default -> null;
        };
        return Proxy.newProxyInstance(listener.getClassLoader(), new Class<?>[] {listener}, answers);
    }

    private void later(Runnable work) {
        Bukkit.getScheduler().runTaskLater(this, work, 10);
    }

    private static void send(Player player, String what, String steps) {
        steps.chars().forEach(step -> player.sendMessage("lurk-" + what + "-" + (char) step));
    }

    private static void title(Player player, String text) {
        player.showTitle(Title.title(Component.text(text), Component.empty()));
    }

    private static void send(Object connection, Object packet) throws ReflectiveOperationException {
        connection.getClass().getMethod("send", Class.forName("net.minecraft.network.protocol.Packet")).invoke(connection, packet);
    }

    private static Object connection(Player player) throws ReflectiveOperationException {
        return get(get(handle(player), "connection"), "connection");
    }

    private static Object chat(String text) throws ReflectiveOperationException {
        Class<?> component = Class.forName("net.minecraft.network.chat.Component");
        return Class.forName("net.minecraft.network.protocol.game.ClientboundSystemChatPacket").getConstructor(component, boolean.class)
                .newInstance(component.getMethod("literal", String.class).invoke(null, text), false);
    }

    private String saw(String what, Object packet) {
        Matcher marker = Pattern.compile("lurk-" + what + "-[A-Z]")
                .matcher(packet instanceof ByteBuf bytes ? bytes.toString(StandardCharsets.UTF_8) : packet.toString());
        if (!marker.find()) {
            return "";
        }
        getLogger().info("Saw " + marker.group());
        return marker.group();
    }

    private final class Seer extends ChannelDuplexHandler {
        private final String what;

        Seer(String what) {
            this.what = what;
        }

        @Override
        public void write(ChannelHandlerContext context, Object packet, ChannelPromise promise) throws Exception {
            saw(what, packet);
            super.write(context, packet, promise);
        }
    }

    private static Field find(Object target, String name) throws ReflectiveOperationException {
        for (Class<?> type = target.getClass(); type != null; type = type.getSuperclass()) {
            for (Field field : type.getDeclaredFields()) {
                if (field.getName().equals(name)) {
                    field.setAccessible(true);
                    return field;
                }
            }
        }
        throw new NoSuchFieldException(name);
    }

    private static Object get(Object target, String name) throws ReflectiveOperationException {
        return find(target, name).get(target);
    }

    private static Object handle(Player player) throws ReflectiveOperationException {
        return player.getClass().getMethod("getHandle").invoke(player);
    }

    private static Channel channel(Player player) throws ReflectiveOperationException {
        return (Channel) get(connection(player), "channel");
    }
}
