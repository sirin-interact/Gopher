package gopher.nms;

import io.netty.channel.ChannelHandler;
import io.netty.channel.ChannelPipeline;
import java.lang.reflect.InvocationHandler;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Proxy;
import java.util.List;

/** Reports when handlers come and go. Netty's own class does not let anybody override that. */
final class WatchedPipeline implements InvocationHandler {
    private static final List<String> CHANGES = List.of("add", "remove", "replace");

    private final ChannelPipeline pipeline;
    private final Runnable changed;

    private WatchedPipeline(ChannelPipeline pipeline, Runnable changed) {
        this.pipeline = pipeline;
        this.changed = changed;
    }

    static ChannelPipeline of(ChannelPipeline pipeline, Runnable changed) {
        return (ChannelPipeline) Proxy.newProxyInstance(WatchedPipeline.class.getClassLoader(),
                new Class<?>[] {ChannelPipeline.class}, new WatchedPipeline(pipeline, changed));
    }

    /** Whether a handler comes from a plugin. Those of the game and of Netty are defined by our own loader. */
    static boolean isForeign(ChannelHandler handler) {
        return handler.getClass().getClassLoader() != WatchedPipeline.class.getClassLoader();
    }

    @Override
    public Object invoke(Object self, Method method, Object[] arguments) throws Throwable {
        Object result;
        try {
            result = method.invoke(pipeline, arguments);
        } catch (InvocationTargetException e) {
            throw e.getCause();
        }
        if (CHANGES.stream().anyMatch(method.getName()::startsWith)) {
            changed.run();
        }
        return result == pipeline ? self : result;
    }
}
