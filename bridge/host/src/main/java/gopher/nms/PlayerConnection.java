package gopher.nms;

import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.type;

import com.google.common.collect.ImmutableMultimap;
import gopher.gen.Layout;
import gopher.live.Live;
import io.netty.buffer.ByteBuf;
import io.netty.channel.ChannelHandler;
import io.netty.channel.ChannelInboundHandlerAdapter;
import io.netty.channel.ChannelOutboundHandlerAdapter;
import io.netty.channel.ChannelPipeline;
import java.lang.invoke.MethodHandle;
import java.net.InetSocketAddress;
import java.net.SocketAddress;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collections;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.logging.Level;
import org.bukkit.Bukkit;

/**
 * One connection as plugins see it: a channel with the pipeline of the official server and its Connection at the end. It
 * follows the phases by the packets that pass. Everything but the constructor runs on the network thread of the connection.
 */
final class PlayerConnection implements PlayerChannel.Wire {
    private static final Class<?> CONNECTION = type("network.Connection");
    private static final MethodHandle CHANNEL = Official.getter(CONNECTION, "channel");
    private static final Class<?> UNCONFIGURED_INBOUND = type("network.UnconfiguredPipelineHandler$Inbound");
    private static final Class<?> UNCONFIGURED_OUTBOUND = type("network.UnconfiguredPipelineHandler$Outbound");
    private static final Class<?> DELIMITER = type("network.protocol.game.ClientboundBundleDelimiterPacket");
    private static final Class<?> BUNDLE = type("network.protocol.game.ClientboundBundlePacket");
    private static final Class<?> INTENTION = type("network.protocol.handshake.ClientIntentionPacket");
    private static final Class<?> HELLO = type("network.protocol.login.ServerboundHelloPacket");
    private static final Object PROFILE = constant(type("network.codec.ByteBufCodecs"), "GAME_PROFILE");
    /** What a plugin has sent this long ago has arrived. */
    private static final long TRIP = 50_000_000L;

    final int id;
    final PlayerChannel channel;
    final Object connection;
    final PacketLine line;
    private final Connections connections;
    private final AtomicInteger edits = new AtomicInteger();

    private Protocols.Phase inbound;
    private Protocols.Phase outbound;
    private ChunkDictionary.Offer offered;
    private long nextFrame;
    /** Only handlers installed by this connection can be transparent. */
    private final Set<ChannelHandler> builtIn = Collections.newSetFromMap(new IdentityHashMap<>());
    private boolean diverted;
    /** Packets of the core come through here. Until then it has some that those of plugins must not overtake. */
    private boolean passing;
    private boolean answered;
    private boolean wantsObjects;
    /** How the packets of the present bundle go on. Plugins may come and go in the middle of one. */
    private boolean asObjects;
    private boolean inBundle;
    private boolean complained;
    private boolean admitted;
    private List<Object> bundle;
    private UUID player;
    private long injected = System.nanoTime() - TRIP;
    /** The channel in the Connection and the handlers behind what the core was told, or null when it shows everything. */
    private Object[] told;
    private boolean flushing;

    PlayerConnection(Connections connections, int id, SocketAddress remote) {
        this.connections = connections;
        this.id = id;
        nextFrame = Long.MIN_VALUE | Integer.toUnsignedLong(id) << 31;
        channel = new PlayerChannel(connections.gate(), connections.gate().localAddress(), remote, this);
        line = new PacketLine(channel);
        connection = create(CONNECTION, constant(type("network.protocol.PacketFlow"), "SERVERBOUND"));
        Official.set(connection, "protocolVersion", Official.callStatic(type("SharedConstants"), "getProtocolVersion"));
    }

    /** Builds the pipeline like the official server. The core cuts and joins the frames, so two handlers have no work. */
    void initialise() {
        ChannelPipeline pipeline = channel.direct();
        pipeline.addLast("timeout", new ChannelInboundHandlerAdapter());
        Official.callStatic(CONNECTION, "configureSerialization", pipeline,
                constant(type("network.protocol.PacketFlow"), "SERVERBOUND"), false, null);
        pipeline.replace("splitter", "splitter", new ChannelInboundHandlerAdapter());
        pipeline.replace("prepender", "prepender", new ChannelOutboundHandlerAdapter());
        Official.call(connection, "configurePacketHandler", pipeline);
        inbound = connections.protocols().handshake;
        Official.call(connection, "setListenerForServerboundHandshake", listener(inbound));
        for (var entry : pipeline) {
            ChannelHandler handler = entry.getValue();
            if (!WatchedPipeline.isForeign(handler) && (handler.getClass().getName().equals("io.netty.handler.flow.FlowControlHandler")
                    || handler.getClass().getName().startsWith("net.minecraft.network."))) {
                builtIn.add(handler);
            }
        }
        channel.onPipelineChange(() -> {
            edits.incrementAndGet();
            connections.subscriptions().invalidate(id);
        }, () -> {
            edits.decrementAndGet();
            pipelineChanged();
        });
    }

    private Object listener(Protocols.Phase phase) {
        Object listener = phase.newListener();
        connections.prepareListener(listener, connection, player);
        return listener;
    }

    /** Plugins may see the connection from its first packet, or join in later. */
    void answer(boolean everybody) {
        answered = true;
        diverted = refreshInterest() || everybody;
        passing = diverted;
        int flags = Layout.ANSWER_CHUNKS | Layout.ANSWER_FRAMES | (diverted ? Layout.ANSWER_DIVERT : 0);
        connections.send(Layout.PACKET_ANSWER, id, new byte[] {(byte) flags});
    }

    /** From now on the packets of the client pass here. */
    void watch() {
        if (!channel.eventLoop().inEventLoop()) {
            channel.eventLoop().execute(this::watch);
        } else if (answered && !diverted) {
            diverted = true;
            connections.send(Layout.PACKET_DIVERT, id, new byte[0]);
            subscriptions();
        }
    }

    private void pipelineChanged() {
        if (!channel.eventLoop().inEventLoop()) {
            channel.eventLoop().execute(this::pipelineChanged);
            return;
        }
        if (refreshInterest() && answered && !diverted) {
            watch();
        } else {
            subscriptions();
        }
    }

    private boolean refreshInterest() {
        WatchedPipeline.Interest interest = WatchedPipeline.inspect(channel.direct());
        wantsObjects = interest.objects();
        return interest.touched() || isProxied();
    }

    /** Some plugins put a channel of their own into the Connection to see what it sends. */
    private boolean isProxied() {
        return proxy() != null;
    }

    private Object proxy() {
        try {
            Object current = CHANNEL.invoke(connection);
            return current == channel ? null : current;
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }

    /** Only the worker publishes a snapshot. Read its versions before
     * inspecting the handlers so a concurrent edit invalidates this one too. */
    void subscriptions() {
        if (!diverted || player == null || !channel.isOpen() || outbound != connections.protocols().play
                || inbound != connections.protocols().play) {
            return;
        }
        var versions = connections.subscriptions();
        long epoch = versions.epoch();
        long pipeline = versions.pipeline(id);
        if (edits.get() != 0) {
            return;
        }
        Object[] now = attached();
        ByteBuffer interest = PacketInterest.collect(epoch, pipeline, channel.direct(), proxy(), builtIn);
        told = interest == null ? null : now;
        if (interest != null) {
            connections.send(Layout.PACKET_INTEREST, id, interest);
        }
    }

    private Object[] attached() {
        List<Object> all = new ArrayList<>();
        all.add(proxy());
        for (var entry : channel.direct()) {
            all.add(entry.getValue());
        }
        return all.toArray();
    }

    /** Reflection and the classes of libraries reach the Connection and its handlers without telling anybody. */
    void review() {
        if (told == null || !channel.isOpen()) {
            return;
        }
        Object[] now = attached();
        boolean same = now.length == told.length;
        for (int i = 0; same && i < now.length; i++) {
            same = now[i] == told[i];
        }
        if (!same) {
            told = null;
            connections.subscriptions().invalidate(id);
            pipelineChanged();
        }
    }

    /** Only the worker counts offers, including packets that a handler drops. */
    ChunkDictionary.Offer frame(byte[] bytes) {
        return new ChunkDictionary.Offer(bytes, ++nextFrame);
    }

    void clientPacket(ByteBuf packet) {
        channel.direct().fireChannelRead(packet);
        channel.direct().fireChannelReadComplete();
    }

    /** Only plugins at the end of the pipeline get the packet as an object, because reading it takes time. */
    void serverPacket(ByteBuf packet, ChunkDictionary.Offer offer) {
        if (!passing) {
            channel.flush();
            passing = true;
        }
        if (outbound == null) {
            packet.release();
            return;
        }
        if (offer != null) {
            // A listener can move the packet to the server thread. Install
            // and retire its ticket in the same FIFO as the actual outputs.
            if (line.isEmpty()) {
                offered = offer;
            } else {
                line.add(() -> offered = offer);
            }
        }
        if (!inBundle) {
            asObjects = wantsObjects || isProxied();
        }
        Connections.Boundary boundary = connections.boundary(outbound, packet);
        inBundle ^= boundary == Connections.Boundary.DELIMITER;
        if (!asObjects) {
            channel.write(packet, channel.voidPromise());
            if (boundary == Connections.Boundary.LEAVE_PLAY) {
                outbound(connections.protocols().configuration);
            }
            return;
        }
        Object decoded;
        int start = packet.readerIndex();
        try {
            decoded = outbound.decode(packet);
        } catch (Throwable e) {
            complain("A packet cannot be shown to plugins", e);
            channel.write(packet.readerIndex(start), channel.voidPromise());
            return;
        }
        packet.release();
        gather(decoded);
    }

    /** On a real server a bundle is one packet until the last moment. */
    private void gather(Object packet) {
        if (DELIMITER.isInstance(packet)) {
            List<Object> complete = bundle;
            bundle = complete == null ? new ArrayList<>() : null;
            if (complete != null) {
                send(create(BUNDLE, complete));
            }
        } else if (bundle != null) {
            bundle.add(packet);
        } else {
            send(packet);
        }
    }

    private void send(Object packet) {
        try {
            Protocols.send(connection, packet);
            if (outbound == connections.protocols().play && Protocols.isTerminal(packet)) {
                outbound(connections.protocols().configuration);
            }
        } catch (Throwable e) {
            complain("A packet of the server did not pass the plugins", e);
        }
    }

    private void complain(String what, Throwable e) {
        if (!complained) {
            complained = true;
            connections.logger().log(Level.WARNING, what + ". Later ones like it are not reported", e);
        }
    }

    /** The core lets the player in under this profile instead of asking him for an account. */
    void admit(Object profile) {
        if (!channel.eventLoop().inEventLoop()) {
            channel.eventLoop().execute(() -> admit(profile));
            return;
        }
        if (inbound != connections.protocols().login || admitted) {
            throw new IllegalStateException("the login of this player is over");
        }
        ByteBuf body = channel.alloc().buffer();
        try {
            Official.call(PROFILE, "encode", body, profile);
            if (Official.get(connection, "address") instanceof InetSocketAddress now && now.getAddress() != null
                    && !now.equals(channel.remoteAddress())) {
                body.writeCharSequence(now.getAddress().getHostAddress().replaceAll("%.*", ""), StandardCharsets.UTF_8);
            }
            connections.send(Layout.PACKET_ADMIT, id, body);
        } finally {
            body.release();
        }
        admitted = true;
        received(create(HELLO, Official.call(profile, "name"), Official.call(profile, "id")));
    }

    /** Plugins that know a player better than the client does say so in these fields. A server that checks accounts ignores them. */
    private Object spoofed(Object hello) {
        UUID id = (UUID) Official.get(connection, "spoofedUUID");
        if (id == null || Bukkit.getOnlineMode()) {
            return null;
        }
        ImmutableMultimap.Builder<String, Object> properties = ImmutableMultimap.builder();
        if (Official.get(connection, "spoofedProfile") instanceof Object[] all) {
            for (Object property : all) {
                properties.put((String) Official.call(property, "name"), property);
            }
        }
        return Hollow.newProfile(id, (String) Official.call(hello, "name"), properties.build());
    }

    /** What the client sent has reached the end of the pipeline. */
    void received(Object packet) {
        Protocols.Phase phase = inbound;
        if (Menus.takes(player, packet)) {
            return;
        }
        if (!admitted && HELLO.isInstance(packet) && spoofed(packet) instanceof Object profile) {
            admit(profile);
            return;
        }
        ByteBuf bytes = channel.alloc().heapBuffer();
        try {
            phase.encode(bytes, packet);
            connections.send(Layout.PACKET_IN, id, bytes);
            Clicks.look(this, packet);
            if (Protocols.isTerminal(packet)) {
                follow(phase, packet);
            }
        } catch (Throwable e) {
            throw Official.rethrow(e);
        } finally {
            bytes.release();
        }
    }

    private void follow(Protocols.Phase phase, Object packet) {
        Protocols protocols = connections.protocols();
        if (INTENTION.isInstance(packet)) {
            boolean asks = Official.call(packet, "intention").toString().equals("STATUS");
            enter(asks ? protocols.status : protocols.login, true);
        } else if (phase == protocols.login) {
            enter(protocols.configuration, true);
        } else if (phase == protocols.configuration) {
            enter(protocols.play, true);
        } else if (phase == protocols.play) {
            enter(protocols.configuration, false);
        }
    }

    private void enter(Protocols.Phase phase, boolean bothWays) {
        if (bothWays) {
            outbound(phase);
        }
        inbound = phase;
        Official.call(connection, "setupInboundProtocol", phase.serverbound(), listener(phase));
        if (phase == connections.protocols().play) {
            remember("decoder");
            remember("bundler");
        }
    }

    /** Phase changes replace the game's codecs. An extra handler added
     * later is never trusted just because its class belongs to the game. */
    private void remember(String name) {
        ChannelHandler handler = channel.direct().get(name);
        if (handler != null && !WatchedPipeline.isForeign(handler) && handler.getClass().getName().startsWith("net.minecraft.network.")) {
            builtIn.add(handler);
        }
    }

    /** The official encoder changes its phase by the packets it sees, but most pass here as bytes. */
    private void outbound(Protocols.Phase phase) {
        outbound = phase;
        channel.flush();
        if (channel.direct().get("encoder") != null) {
            channel.direct().replace("encoder", "outbound_config", (ChannelHandler) create(UNCONFIGURED_OUTBOUND));
        }
        if (channel.direct().get("unbundler") != null) {
            channel.direct().remove("unbundler");
        }
        Official.call(connection, "setupOutboundProtocol", phase.clientbound());
        if (phase == connections.protocols().play) {
            remember("encoder");
            remember("unbundler");
        }
    }

    /** The login is over. When it did not pass here, the pipeline still waits for the first packet. */
    void playing(UUID player) {
        this.player = player;
        Protocols.Phase play = connections.protocols().play;
        if (inbound != play) {
            channel.direct().replace("decoder", "inbound_config", (ChannelHandler) create(UNCONFIGURED_INBOUND));
            enter(play, true);
        }
        subscriptions();
    }

    @Override
    public void packet(ByteBuf packet) {
        int method = passing ? Layout.PACKET_OUT : Layout.PACKET_INJECT;
        injected = passing ? injected : System.nanoTime();
        if (line.isEmpty()) {
            output(method, packet);
            return;
        }
        packet.retain();
        line.add(() -> {
            try {
                output(method, packet);
            } finally {
                packet.release();
            }
        });
    }

    /** When nobody needs the packets of the core, none of them comes along to flush what a plugin has written. */
    @Override
    public void written() {
        if (told == null || flushing || connections.flushes(this)) {
            return;
        }
        flushing = true;
        channel.eventLoop().execute(() -> {
            flushing = false;
            channel.unsafe().flush();
        });
    }

    private void output(int method, ByteBuf packet) {
        if (method == Layout.PACKET_OUT && offered != null && offered.matches(packet)) {
            connections.send(Layout.PACKET_ECHO, id, offered.echo());
        } else {
            connections.send(method, id, packet);
        }
    }

    /**
     * Packets of plugins and calls of the API take different ways to the core. When a packet has just left, this runs something in the
     * next tick, behind it. On any thread.
     */
    void afterPackets(Runnable work) {
        channel.eventLoop().execute(() -> {
            if (System.nanoTime() - injected < TRIP) {
                Live.nextTick(work);
            }
        });
    }

    /** Tells the core that everything before it has passed. */
    void mark(byte[] mark) {
        channel.flush();
        line.add(() -> {
            // A retained packet sent after this point is ordinary data.
            offered = null;
            connections.send(Layout.PACKET_MARK, id, mark);
        });
    }

    void closeFromCore() {
        line.add(channel::close);
    }

    @Override
    public void closed() {
        line.release();
        offered = null;
        connections.forget(this);
        if (!channel.isRegistered()) {
            gone();
        }
    }

    /** The core tells nobody that the player has left before it knows this. */
    @Override
    public void gone() {
        connections.send(Layout.PACKET_CLOSE, id, new byte[0]);
    }

    UUID player() {
        return player;
    }

    /** The thread that runs the pipeline, or null when a plugin has kept the channel from getting one. On any thread. */
    PacketWorker worker() {
        try {
            return channel.eventLoop() instanceof PacketWorker thread ? thread : null;
        } catch (IllegalStateException e) {
            return null;
        }
    }
}
