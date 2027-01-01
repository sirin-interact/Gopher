package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertTrue;

import gopher.gen.Layout;
import io.netty.channel.ChannelDuplexHandler;
import io.netty.channel.ChannelHandlerContext;
import io.netty.channel.ChannelInboundHandlerAdapter;
import io.netty.channel.ChannelOutboundHandlerAdapter;
import io.netty.channel.ChannelPromise;
import io.netty.channel.embedded.EmbeddedChannel;
import java.nio.ByteBuffer;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import org.junit.jupiter.api.Test;

class PacketInterestTest {
    private static void check(ByteBuffer body, boolean reads, boolean writes) {
        assertEquals(16 + Layout.PACKET_IDS / 4, body.remaining());
        assertEquals(5L, body.getLong());
        assertEquals(18L, body.getLong());
        for (boolean wanted : new boolean[] {reads, writes}) {
            for (int i = 0; i < Layout.PACKET_IDS / Long.SIZE; i++) {
                assertEquals(wanted ? -1L : 0L, body.getLong());
            }
        }
        assertFalse(body.hasRemaining());
    }

    @Test
    void unknownHandlersKeepAllPacketsInEveryDirectionTheyObserve() {
        EmbeddedChannel c = new EmbeddedChannel();
        try {
            var pipeline = c.pipeline();
            check(PacketInterest.collect(5, 18, pipeline, null, Set.of()), false, false);
            assertNull(PacketInterest.collect(5, 18, pipeline, new Object(), Set.of()));
            pipeline.addLast("writes", new ChannelDuplexHandler() {
                @Override
                public void write(ChannelHandlerContext ctx, Object msg, ChannelPromise promise) {
                    ctx.write(msg, promise);
                }
            });
            check(PacketInterest.collect(5, 18, pipeline, null, Set.of()), false, true);
            pipeline.addLast("complete", new ChannelInboundHandlerAdapter() {
                @Override
                public void channelReadComplete(ChannelHandlerContext ctx) {
                    ctx.fireChannelReadComplete();
                }
            });
            assertNull(PacketInterest.collect(5, 18, pipeline, null, Set.of()));
            pipeline.remove("writes");
            check(PacketInterest.collect(5, 18, pipeline, null, Set.of()), true, false);
            pipeline.addLast("flush", new ChannelOutboundHandlerAdapter() {
                @Override
                public void flush(ChannelHandlerContext ctx) {
                    ctx.flush();
                }
            });
            assertNull(PacketInterest.collect(5, 18, pipeline, null, Set.of()));
        } finally {
            c.finishAndReleaseAll();
        }
    }

    @Test
    void onlyTheOriginalFlowControllerIsTransparentInAutoReadMode() {
        var flow = new ChannelInboundHandlerAdapter() {
            @Override
            public void channelRead(ChannelHandlerContext ctx, Object msg) {
                ctx.fireChannelRead(msg);
            }
        };
        EmbeddedChannel c = new EmbeddedChannel(flow);
        try {
            check(PacketInterest.collect(5, 18, c.pipeline(), null, Set.of(flow)), false, false);
            check(PacketInterest.collect(5, 18, c.pipeline(), null, Set.of()), true, false);
            c.config().setAutoRead(false);
            check(PacketInterest.collect(5, 18, c.pipeline(), null, Set.of(flow)), true, false);
        } finally {
            c.finishAndReleaseAll();
        }
    }

    @Test
    void editsInvalidateBeforeHandlerCallbacksAndRefreshAfterwards() {
        EmbeddedChannel c = new EmbeddedChannel();
        try {
            List<String> seen = new ArrayList<>();
            var pipeline = WatchedPipeline.of(c.pipeline(), () -> seen.add("invalidate"), () -> seen.add("refresh"));
            pipeline.addLast("observer", new ChannelInboundHandlerAdapter() {
                @Override
                public void handlerAdded(ChannelHandlerContext ctx) {
                    seen.add("added");
                }

                @Override
                public void handlerRemoved(ChannelHandlerContext ctx) {
                    seen.add("removed");
                }
            });
            assertTrue(pipeline.names().contains("observer"));
            pipeline.remove("observer");
            assertEquals(List.of("invalidate", "added", "refresh", "invalidate", "removed", "refresh"), seen);
        } finally {
            c.finishAndReleaseAll();
        }
    }
}
