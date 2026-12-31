package gopher.nms;

import io.netty.channel.Channel;
import io.netty.channel.ChannelHandlerContext;
import io.netty.channel.ChannelPipeline;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.Map;
import net.kyori.adventure.key.Key;

/** Behind Paper's ChannelInitializeListenerHolder, with which plugins learn about new connections. */
public final class ChannelListeners {
    private static final String LISTENER = "io.papermc.paper.network.ChannelInitializeListener";
    private static final Map<Key, Object> LISTENERS = Collections.synchronizedMap(new LinkedHashMap<>());

    private ChannelListeners() {}

    /** Netty contexts expose the underlying pipeline. A plugin changing it must notify the same watcher as channel.pipeline(). */
    public static ChannelPipeline pipeline(ChannelHandlerContext context) {
        ChannelPipeline actual = context.pipeline();
        if (actual.channel() instanceof PlayerChannel player && actual == player.direct()) {
            return player.pipeline();
        }
        return actual;
    }

    public static void add(Key key, Object listener) {
        LISTENERS.put(key, listener);
    }

    public static Object remove(Key key) {
        return LISTENERS.remove(key);
    }

    public static boolean has(Key key) {
        return LISTENERS.containsKey(key);
    }

    public static Map<Key, Object> all() {
        synchronized (LISTENERS) {
            return Map.copyOf(LISTENERS);
        }
    }

    static boolean exist() {
        return !LISTENERS.isEmpty();
    }

    static void afterInit(Channel channel) {
        Object[] listeners;
        synchronized (LISTENERS) {
            listeners = LISTENERS.values().toArray();
        }
        try {
            for (Object listener : listeners) {
                Method method = Class.forName(LISTENER, false, ChannelListeners.class.getClassLoader())
                        .getMethod("afterInitChannel", Channel.class);
                method.invoke(listener, channel);
            }
        } catch (InvocationTargetException e) {
            throw Official.rethrow(e.getCause());
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }
}
