package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertSame;

import io.netty.channel.ChannelHandler;
import io.netty.channel.ChannelInboundHandler;
import io.netty.channel.ChannelOutboundHandler;
import io.netty.channel.ChannelOutboundHandlerAdapter;
import io.netty.channel.ChannelPipeline;
import io.netty.channel.embedded.EmbeddedChannel;
import java.lang.reflect.Proxy;
import java.util.ArrayList;
import java.util.List;
import org.junit.jupiter.api.Test;

class WatchedPipelineTest {
    private static ChannelHandler plugin(Class<? extends ChannelHandler> role) {
        ClassLoader loader = new ClassLoader(WatchedPipelineTest.class.getClassLoader()) {};
        return (ChannelHandler) Proxy.newProxyInstance(loader, new Class<?>[] {role}, (self, method, args) -> null);
    }

    @Test
    void selectsObjectDecodingOnlyForObserversOnTheObjectSide() {
        EmbeddedChannel channel = new EmbeddedChannel();
        try {
            ChannelPipeline direct = channel.pipeline();
            var none = new WatchedPipeline.Interest(false, false);
            var bytes = new WatchedPipeline.Interest(true, false);
            var objects = new WatchedPipeline.Interest(true, true);
            List<WatchedPipeline.Interest> states = new ArrayList<>();
            ChannelPipeline watched = WatchedPipeline.of(direct, () -> states.add(WatchedPipeline.inspect(direct)));
            assertSame(watched, watched.addLast("encoder", new ChannelOutboundHandlerAdapter()));
            watched.addLast("reader", plugin(ChannelInboundHandler.class));
            watched.addBefore("encoder", "bytes", plugin(ChannelOutboundHandler.class));
            watched.addAfter("encoder", "objects", plugin(ChannelOutboundHandler.class));
            watched.replace("encoder", "outbound_config", new ChannelOutboundHandlerAdapter());
            watched.remove("objects");
            watched.remove("bytes");
            watched.remove("reader");
            watched.names();
            assertEquals(List.of(none, bytes, bytes, objects, objects, bytes, bytes, none), states);
        } finally {
            channel.finishAndReleaseAll();
        }
    }
}
