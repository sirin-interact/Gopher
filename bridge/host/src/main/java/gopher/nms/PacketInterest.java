package gopher.nms;

import gopher.gen.Layout;
import io.netty.channel.ChannelDuplexHandler;
import io.netty.channel.ChannelHandler;
import io.netty.channel.ChannelHandlerContext;
import io.netty.channel.ChannelInboundHandler;
import io.netty.channel.ChannelInboundHandlerAdapter;
import io.netty.channel.ChannelOutboundHandler;
import io.netty.channel.ChannelOutboundHandlerAdapter;
import io.netty.channel.ChannelPipeline;
import io.netty.channel.ChannelPromise;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.BitSet;
import java.util.Set;

/** A conservative superset of the packets a PLAY pipeline must see. */
final class PacketInterest {
    private PacketInterest() {}

    static BitSet all() {
        BitSet ids = new BitSet(Layout.PACKET_IDS);
        ids.set(0, Layout.PACKET_IDS);
        return ids;
    }

    static ByteBuffer collect(long epoch, long pipeline, ChannelPipeline handlers, Object proxy, Set<ChannelHandler> builtIn) {
        ProtocolListeners registry = ProtocolListeners.of(proxy);
        if (proxy != null && registry == null) {
            return null;
        }
        BitSet in = new BitSet();
        BitSet out = new BitSet();
        // Only the flow controller installed by the game is transparent,
        // and only while it drains all reads automatically.
        if (!handlers.channel().config().isAutoRead()) {
            in.set(0, Layout.PACKET_IDS);
        }
        if (registry != null) {
            var filters = registry.filters();
            in.or(filters.in());
            out.or(filters.out());
        }
        // Without these of the game a packet does not reach its end.
        if (!builtIn.contains(handlers.get("decoder")) || !builtIn.contains(handlers.get("packet_handler"))) {
            in.set(0, Layout.PACKET_IDS);
        }
        if (!builtIn.contains(handlers.get("encoder"))) {
            out.set(0, Layout.PACKET_IDS);
        }
        for (var entry : handlers) {
            ChannelHandler handler = entry.getValue();
            if (builtIn.contains(handler) || registry != null && registry.handles(handler)) {
                continue;
            }
            // A plugin may change, retain or drop arbitrary packets. Do
            // not infer anything about its scope from the handler name.
            if (handler instanceof ChannelInboundHandler && reads(handler.getClass())) {
                in.set(0, Layout.PACKET_IDS);
            }
            if (handler instanceof ChannelOutboundHandler && writes(handler.getClass())) {
                out.set(0, Layout.PACKET_IDS);
            }
        }
        if (in.cardinality() == Layout.PACKET_IDS && out.cardinality() == Layout.PACKET_IDS) {
            return null;
        }
        ByteBuffer result = ByteBuffer.allocate(16 + Layout.PACKET_IDS / 4).order(ByteOrder.LITTLE_ENDIAN);
        result.putLong(epoch).putLong(pipeline);
        put(result, in);
        put(result, out);
        return result.flip();
    }

    private static boolean reads(Class<?> handler) {
        try {
            return handler.getMethod("channelRead", ChannelHandlerContext.class, Object.class).getDeclaringClass()
                    != ChannelInboundHandlerAdapter.class
                    || handler.getMethod("channelReadComplete", ChannelHandlerContext.class).getDeclaringClass()
                    != ChannelInboundHandlerAdapter.class;
        } catch (ReflectiveOperationException | RuntimeException | LinkageError unknown) {
            return true;
        }
    }

    private static boolean writes(Class<?> handler) {
        try {
            return !passThrough(handler.getMethod("write", ChannelHandlerContext.class, Object.class, ChannelPromise.class).getDeclaringClass())
                    || !passThrough(handler.getMethod("flush", ChannelHandlerContext.class).getDeclaringClass());
        } catch (ReflectiveOperationException | RuntimeException | LinkageError unknown) {
            return true;
        }
    }

    private static boolean passThrough(Class<?> owner) {
        return owner == ChannelOutboundHandlerAdapter.class || owner == ChannelDuplexHandler.class;
    }

    private static void put(ByteBuffer buffer, BitSet bits) {
        int start = buffer.position();
        buffer.put(bits.toByteArray());
        buffer.position(start + Layout.PACKET_IDS / Byte.SIZE);
    }
}
