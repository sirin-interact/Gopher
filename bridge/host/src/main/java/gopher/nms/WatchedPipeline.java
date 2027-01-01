package gopher.nms;

import io.netty.channel.ChannelHandler;
import io.netty.channel.ChannelOutboundHandler;
import io.netty.channel.ChannelPipeline;
import java.lang.reflect.InvocationHandler;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Proxy;

/** Reports when handlers come and go. Netty's own class does not let anybody override that. */
final class WatchedPipeline implements InvocationHandler {
    record Interest(boolean touched, boolean objects) {}

    /**
     * Inspect one ordered snapshot. Outbound traffic runs from tail to head.
     * Only outbound handlers on the tail side of the encoder see objects.
     */
    static Interest inspect(ChannelPipeline pipeline) {
        boolean touched = false;
        boolean afterEncoder = false;
        for (var entry : pipeline) {
            ChannelHandler handler = entry.getValue();
            if (isForeign(handler)) {
                touched = true;
                if (afterEncoder && handler instanceof ChannelOutboundHandler) {
                    return new Interest(true, true);
                }
            }
            String name = entry.getKey();
            afterEncoder |= name.equals("encoder") || name.equals("outbound_config");
        }
        return new Interest(touched, false);
    }

    private final ChannelPipeline pipeline;
    private final Runnable changing;
    private final Runnable changed;

    private WatchedPipeline(ChannelPipeline pipeline, Runnable changing, Runnable changed) {
        this.pipeline = pipeline;
        this.changing = changing;
        this.changed = changed;
    }

    static ChannelPipeline of(ChannelPipeline pipeline, Runnable changed) {
        return of(pipeline, () -> {}, changed);
    }

    static ChannelPipeline of(ChannelPipeline pipeline, Runnable changing, Runnable changed) {
        return (ChannelPipeline) Proxy.newProxyInstance(WatchedPipeline.class.getClassLoader(),
                new Class<?>[] {ChannelPipeline.class}, new WatchedPipeline(pipeline, changing, changed));
    }

    /** Whether a handler comes from a plugin. Those of the game and of Netty are defined by our own loader. */
    static boolean isForeign(ChannelHandler handler) {
        return handler.getClass().getClassLoader() != WatchedPipeline.class.getClassLoader();
    }

    @Override
    public Object invoke(Object self, Method method, Object[] arguments) throws Throwable {
        String name = method.getName();
        boolean edit = name.startsWith("add") || name.startsWith("remove") || name.startsWith("replace");
        if (edit) {
            changing.run();
        }
        Object result;
        try {
            result = method.invoke(pipeline, arguments);
        } catch (InvocationTargetException e) {
            Throwable cause = e.getCause();
            // A bulk add may have installed some handlers before Netty rejected the next one.
            if (edit) {
                try {
                    changed.run();
                } catch (Throwable failure) {
                    if (failure != cause) {
                        cause.addSuppressed(failure);
                    }
                }
            }
            throw cause;
        }
        if (edit) {
            changed.run();
        }
        return result == pipeline ? self : result;
    }
}
