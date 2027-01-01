package gopher.nms;

import io.netty.buffer.ByteBuf;
import io.netty.channel.AbstractChannel;
import io.netty.channel.Channel;
import io.netty.channel.ChannelConfig;
import io.netty.channel.ChannelMetadata;
import io.netty.channel.ChannelOutboundBuffer;
import io.netty.channel.ChannelPipeline;
import io.netty.channel.ChannelPromise;
import io.netty.channel.DefaultChannelConfig;
import io.netty.channel.EventLoop;
import java.net.SocketAddress;

/** The channel of one player. The core holds the socket, and what is written here goes to the core. */
final class PlayerChannel extends AbstractChannel {
    private static final ChannelMetadata METADATA = new ChannelMetadata(false);

    /** Where packets and the end of the connection go. */
    interface Wire {
        void packet(ByteBuf packet);

        /** Something waits for the next flush. */
        default void written() {}

        void closed();

        /** All handlers have gone after that. */
        void gone();
    }

    private final ChannelConfig config = new DefaultChannelConfig(this) {
        @Override
        public ChannelConfig setAutoRead(boolean enabled) {
            if (isAutoRead() == enabled) {
                return this;
            }
            onChanging.run();
            try {
                return super.setAutoRead(enabled);
            } finally {
                onChange.run();
            }
        }
    };
    private final SocketAddress local;
    private final SocketAddress remote;
    private final Wire wire;
    private final ChannelPipeline watched = WatchedPipeline.of(super.pipeline(),
            () -> this.onChanging.run(), () -> this.onChange.run());
    private volatile Runnable onChanging = () -> {};
    private volatile Runnable onChange = () -> {};
    private volatile boolean open = true;

    PlayerChannel(Channel parent, SocketAddress local, SocketAddress remote, Wire wire) {
        super(parent);
        this.local = local;
        this.remote = remote;
        this.wire = wire;
    }

    Wire wire() {
        return wire;
    }

    /** Runs after every change of the pipeline. */
    void onPipelineChange(Runnable action) {
        onPipelineChange(() -> {}, action);
    }

    void onPipelineChange(Runnable before, Runnable after) {
        onChanging = before;
        onChange = after;
    }

    @Override
    public ChannelPipeline pipeline() {
        return watched;
    }

    /** The pipeline without the detour that notices changes. */
    ChannelPipeline direct() {
        return super.pipeline();
    }

    @Override
    protected Object filterOutboundMessage(Object message) {
        wire.written();
        return message;
    }

    @Override
    protected void doWrite(ChannelOutboundBuffer out) {
        for (Object message = out.current(); message != null; message = out.current()) {
            if (message instanceof ByteBuf packet) {
                if (packet.isReadable()) {
                    wire.packet(packet);
                }
                out.remove();
            } else {
                out.remove(new UnsupportedOperationException("the core takes bytes, not " + message.getClass().getName()));
            }
        }
    }

    @Override
    protected void doClose() {
        open = false;
        wire.closed();
    }

    /** The pipeline is taken apart right behind this. */
    @Override
    protected void doDeregister() {
        if (!open) {
            eventLoop().execute(wire::gone);
        }
    }

    @Override
    protected AbstractUnsafe newUnsafe() {
        return new AbstractUnsafe() {
            @Override
            public void connect(SocketAddress to, SocketAddress from, ChannelPromise promise) {
                promise.setFailure(new UnsupportedOperationException("the player is connected already"));
            }
        };
    }

    @Override
    protected boolean isCompatible(EventLoop loop) {
        return loop instanceof PacketWorker;
    }

    @Override
    protected SocketAddress localAddress0() {
        return local;
    }

    @Override
    protected SocketAddress remoteAddress0() {
        return remote;
    }

    @Override
    protected void doBind(SocketAddress address) {
        throw new UnsupportedOperationException("the connection of a player cannot be bound");
    }

    @Override
    protected void doDisconnect() {
        doClose();
    }

    @Override
    protected void doBeginRead() {}

    @Override
    public ChannelConfig config() {
        return config;
    }

    @Override
    public boolean isOpen() {
        return open;
    }

    @Override
    public boolean isActive() {
        return open;
    }

    @Override
    public ChannelMetadata metadata() {
        return METADATA;
    }
}
