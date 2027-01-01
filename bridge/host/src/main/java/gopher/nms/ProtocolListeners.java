package gopher.nms;

import gopher.gen.Layout;
import java.lang.reflect.Proxy;
import java.util.BitSet;
import java.util.Collection;
import java.util.HashMap;
import java.util.HashSet;
import java.util.Map;

/**
 * Notifications from an instrumented ProtocolLib registry. A missing hook,
 * an edit in progress, or an unrecognised packet type always means "all".
 * No ProtocolLib types are needed on the host class path.
 */
public final class ProtocolListeners {
    private static final String MANAGER = "com.comphenix.protocol.injector.PacketFilterManager";
    private static final String ASYNC = "com.comphenix.protocol.async.AsyncFilterManager";
    private static final String CHANNEL = "com.comphenix.protocol.injector.netty.channel.";
    private static volatile ProtocolListeners current;
    private static volatile Connections connections;
    private static int editing;
    private static Object primary;
    private static Object background;

    private final Object manager;
    private final Object async;
    private volatile Filters filters;

    private ProtocolListeners(Object manager, Object async) {
        this.manager = manager;
        this.async = async;
    }

    static void listen(Connections server) {
        connections = server;
    }

    public static void ready(Object registry) {
        changing();
        synchronized (ProtocolListeners.class) {
            switch (registry.getClass().getName()) {
                case MANAGER -> primary = registry;
                case ASYNC -> background = registry;
            }
        }
        changed(registry);
    }

    /** Invalidate before the registry itself changes, including nested edits. */
    public static synchronized void changing() {
        current = null;
        if (editing++ == 0 && connections != null) {
            connections.invalidateSubscriptions();
        }
    }

    public static void changed(Object registry) {
        synchronized (ProtocolListeners.class) {
            if (--editing != 0 || primary == null || background == null || registry != primary && registry != background) {
                return;
            }
            current = new ProtocolListeners(primary, background);
        }
        Connections server = connections;
        if (server != null) {
            server.refreshSubscriptions();
        }
    }

    static ProtocolListeners of(Object proxy) {
        ProtocolListeners registry = current;
        return registry != null && registry.knows(proxy, "NettyChannelProxy") ? registry : null;
    }

    private boolean knows(Object object, String name) {
        return object != null && object.getClass().getClassLoader() == manager.getClass().getClassLoader()
                && object.getClass().getName().equals(CHANNEL + name);
    }

    boolean handles(Object handler) {
        return knows(handler, "InboundProtocolReader") || knows(handler, "InboundPacketInterceptor") || knows(handler, "WirePacketEncoder");
    }

    record Filters(BitSet in, BitSet out) {}

    Filters filters() {
        Filters known = filters;
        if (known == null) {
            // Compute outside any registry lock. Concurrent workers can do
            // the same lookup, but never apply it to a later generation.
            known = new Filters(ids("Receiving", "SERVERBOUND_TEMPLATE"),
                    ids("Sending", "CLIENTBOUND_TEMPLATE"));
            filters = known;
        }
        return known;
    }

    private BitSet ids(String query, String direction) {
        BitSet wanted = new BitSet(Layout.PACKET_IDS);
        try {
            Map<Object, Integer> numbers = null;
            if (manager.getClass().getMethod("getAsynchronousManager").invoke(manager) != async) {
                return PacketInterest.all();
            }
            var types = new HashSet<Object>((Collection<?>) manager.getClass().getMethod("get" + query + "FilterTypes").invoke(manager));
            types.addAll((Collection<?>) async.getClass().getMethod("get" + query + "Types").invoke(async));
            for (Object type : types) {
                Object protocol = type.getClass().getMethod("getProtocol").invoke(type);
                if (!((Enum<?>) protocol).name().equals("PLAY")) {
                    continue;
                }
                Class<?> packet = (Class<?>) type.getClass().getMethod("getPacketClass").invoke(type);
                Class<?> base = Official.type("network.protocol.Packet");
                if (packet == null || base.getClassLoader() != packet.getClassLoader() || !base.isAssignableFrom(packet)
                        || !packet.getName().startsWith("net.minecraft.network.protocol.")) {
                    return PacketInterest.all();
                }
                if (numbers == null) {
                    numbers = numbers(direction);
                }
                // The plugin's numeric ID can belong to a different game
                // version. Resolve the class against this server's PLAY table.
                Object key = Official.call(Official.allocate(packet), "type");
                Integer id = numbers.get(key);
                if (id == null || id < 0 || id >= Layout.PACKET_IDS) {
                    return PacketInterest.all();
                }
                wanted.set(id);
            }
            return wanted;
        } catch (ReflectiveOperationException | RuntimeException | LinkageError unavailable) {
            return PacketInterest.all();
        }
    }

    private static Map<Object, Integer> numbers(String direction) {
        Map<Object, Integer> result = new HashMap<>();
        Class<?> visitor = Official.type("network.ProtocolInfo$Details$PacketVisitor");
        Object template = Official.constant(Official.type("network.protocol.game.GameProtocols"), direction);
        Object details = Official.call(template, "details");
        Official.call(details, "listPackets", Proxy.newProxyInstance(visitor.getClassLoader(), new Class<?>[] {visitor},
                (self, method, args) -> {
                    if (method.getName().equals("accept")) {
                        result.put(args[0], (Integer) args[1]);
                    }
                    return null;
                }));
        return result;
    }
}
