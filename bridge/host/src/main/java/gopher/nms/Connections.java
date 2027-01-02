package gopher.nms;

import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.type;

import gopher.gen.Layout;
import gopher.link.PacketPort;
import gopher.live.Live;
import gopher.live.schedule.Turn;
import io.netty.bootstrap.ServerBootstrap;
import io.netty.buffer.ByteBuf;
import io.netty.buffer.ByteBufAllocator;
import io.netty.buffer.ByteBufUtil;
import io.netty.buffer.Unpooled;
import io.netty.channel.Channel;
import io.netty.channel.ChannelFuture;
import io.netty.channel.ChannelHandlerContext;
import io.netty.channel.ChannelInitializer;
import io.netty.channel.EventLoop;
import io.netty.util.concurrent.EventExecutor;
import java.io.IOException;
import java.lang.foreign.MemorySegment;
import java.net.InetSocketAddress;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collections;
import java.util.IdentityHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.Consumer;
import java.util.logging.Level;
import java.util.logging.Logger;

/** All connections of the server, as far as plugins can touch them. */
public final class Connections {
    private static final long READER_PATIENCE = 5_000_000_000L;
    private static final long ARRIVAL_PATIENCE = 500_000_000L;
    private static final long REVIEW = 50;

    private final Protocols protocols;
    private final Hollow hollow;
    private final Logger logger;
    private final Map<Integer, PlayerConnection> open = new ConcurrentHashMap<>();
    private final Map<Object, PlayerConnection> official = Collections.synchronizedMap(new IdentityHashMap<>());
    private final Map<UUID, PlayerConnection> players = new ConcurrentHashMap<>();
    /** Those of players who have joined, until their thread knows it as well. */
    private final Map<UUID, PlayerConnection> arriving = new ConcurrentHashMap<>();
    /** Those whose channel has not come to its thread yet. */
    private final Map<Channel, PlayerConnection> waiting = new ConcurrentHashMap<>();
    /** The connection that gets a packet of the server on this thread at the moment. */
    private final ThreadLocal<PlayerConnection> sending = new ThreadLocal<>();
    /** The connections of this thread that got something to write since their last flush. */
    private final ThreadLocal<Set<PlayerConnection>> unflushed = ThreadLocal.withInitial(LinkedHashSet::new);
    /** The number of the packet after which the client leaves the play phase. */
    private final int leavePlay;
    /** The number of the packet around packets that belong together. */
    private final int delimiter;
    private PacketPort[] ports;
    private Lane[] lanes;
    private PacketLoop[] readers;
    private PacketCrew crew;
    private ChannelFuture gate;

    Connections(Protocols protocols, Hollow hollow, Logger logger) {
        this.protocols = protocols;
        this.hollow = hollow;
        this.logger = logger;
        leavePlay = numberOf(constant(type("network.protocol.game.ClientboundStartConfigurationPacket"), "INSTANCE"));
        delimiter = numberOf(delimiter(protocols));
    }

    /** Opens what looks like the port of the server. From now on nobody can join without an answer from here. */
    ChannelFuture listen(PacketPort[] ports, InetSocketAddress address) {
        this.ports = ports;
        readers = new PacketLoop[ports.length];
        lanes = new Lane[ports.length];
        for (int i = 0; i < ports.length; i++) {
            lanes[i] = new Lane();
            readers[i] = new PacketLoop(ports[i], lanes[i], logger);
        }
        crew = new PacketCrew(readers, logger);
        gate = new ServerBootstrap().group(readers[0], crew).channelFactory(GateChannel::new)
                .childHandler(new Initializer()).bind(address).syncUninterruptibly();
        for (int i = 0; i < ports.length; i++) {
            lanes[i].worker = crew.worker(i);
        }
        ProtocolListeners.listen(this);
        for (PacketLoop reader : readers) {
            reader.open();
        }
        crew.forEach(worker -> worker.scheduleWithFixedDelay(() -> review((PacketWorker) worker), REVIEW, REVIEW, TimeUnit.MILLISECONDS));
        return gate;
    }

    PacketPort subscriptions() {
        // Epochs and pipeline versions live in the common superblock.
        return ports[0];
    }

    void invalidateSubscriptions() {
        subscriptions().invalidateAll();
    }

    void refreshSubscriptions() {
        if (!open.isEmpty()) {
            for (Lane lane : lanes) {
                lane.refresh();
            }
        }
    }

    private void review(PacketWorker worker) {
        for (PlayerConnection target : open.values()) {
            if (target.worker() == worker) {
                target.review();
            }
        }
    }

    void finishPackets() {
        try {
            if (!crew.drain(1, TimeUnit.SECONDS)) {
                logger.warning("Could not finish all packet listeners before disabling plugins");
            }
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
    }

    private final class Initializer extends ChannelInitializer<Channel> {
        @Override
        protected void initChannel(Channel channel) {
            waiting.remove(channel).initialise();
            ChannelListeners.afterInit(channel);
        }
    }

    GateChannel gate() {
        return (GateChannel) gate.channel();
    }

    Protocols protocols() {
        return protocols;
    }

    Logger logger() {
        return logger;
    }

    void prepareListener(Object listener, Object connection, UUID player) {
        hollow.prepareListener(listener, connection, player);
    }

    /** There is only one packet of this kind, and the official code shows it around every bundle. */
    private static Object delimiter(Protocols protocols) {
        List<Object> packets = new ArrayList<>();
        Consumer<Object> all = packets::add;
        Object empty = create(type("network.protocol.game.ClientboundBundlePacket"), List.of());
        Official.call(Official.call(protocols.play.clientbound(), "bundlerInfo"), "unbundlePacket", empty, all);
        return packets.getFirst();
    }

    private int numberOf(Object packet) {
        ByteBuf bytes = Unpooled.buffer();
        try {
            Official.call(protocols.play.clientboundCodec(), "encode", bytes, packet);
            return firstVarInt(bytes);
        } finally {
            bytes.release();
        }
    }

    enum Boundary { NONE, DELIMITER, LEAVE_PLAY }

    Boundary boundary(Protocols.Phase phase, ByteBuf packet) {
        if (phase != protocols.play) {
            return Boundary.NONE;
        }
        int id = firstVarInt(packet);
        return id == delimiter ? Boundary.DELIMITER : id == leavePlay ? Boundary.LEAVE_PLAY : Boundary.NONE;
    }

    private static int firstVarInt(ByteBuf bytes) {
        int value = 0;
        int at = bytes.readerIndex();
        for (int shift = 0; shift < 35 && at < bytes.writerIndex(); shift += 7) {
            byte part = bytes.getByte(at++);
            value |= (part & 0x7F) << shift;
            if (part >= 0) {
                break;
            }
        }
        return value;
    }

    /** Fragments and chunk definitions never cross a lane boundary. */
    private final class Lane implements PacketLoop.Sorter {
        private final ChunkDictionary chunks = new ChunkDictionary();
        private ByteBuf pieces;
        private PacketWorker worker;
        private final AtomicBoolean refreshing = new AtomicBoolean();

        /** Registration often comes in bursts. One pending scan per lane
         * suffices because the old epoch already forces full delivery. */
        void refresh() {
            if (!refreshing.compareAndSet(false, true)) {
                return;
            }
            try {
                worker.execute(() -> {
                    refreshing.set(false);
                    for (PlayerConnection target : open.values()) {
                        if (target.worker() == worker) {
                            target.subscriptions();
                        }
                    }
                });
            } catch (RejectedExecutionException closed) {
                // Disabling plugins can remove listeners after shutdown.
                refreshing.set(false);
            }
        }

        @Override
        public void record(int method, int connection, ByteBuffer body, boolean more) {
            if (method != Layout.PACKET_DEFINE && crew.worker(connection) != worker) {
                throw new IllegalStateException("packet on the wrong lane");
            }
            if (pieces != null && (method == Layout.PACKET_DEFINE || method == Layout.PACKET_CHUNK)) {
                throw new IllegalStateException("chunk interrupted a packet");
            }
            if (method == Layout.PACKET_DEFINE) {
                chunks.define(connection, body, more);
                return;
            }
            if (method == Layout.PACKET_CHUNK) {
                if (more) {
                    throw new IllegalStateException("fragmented chunk reference");
                }
                ChunkDictionary.Offer offer = chunks.resolve(body);
                PlayerConnection target = open.get(connection);
                if (target != null && target.worker() == worker) {
                    worker.take(() -> write(target, offer.view(ByteBufAllocator.DEFAULT), offer));
                }
                return;
            }
            if (pieces != null || more) {
                if (pieces == null) {
                    pieces = ByteBufAllocator.DEFAULT.heapBuffer(body.remaining());
                }
                pieces.writeBytes(body);
                if (more) {
                    return;
                }
            }
            ByteBuf whole = pieces;
            pieces = null;
            try {
                // The ring is borrowed until this call returns. Copy control records
                // straight to their final representation before handing them over.
                if (whole != null && method != Layout.PACKET_IN && method != Layout.PACKET_OUT) {
                    body = whole.nioBuffer();
                }
                if (method == Layout.PACKET_OPEN) {
                    String address = StandardCharsets.UTF_8.decode(body).toString();
                    // The gate belongs to the first loop. The core waits for
                    // its answer before it sends traffic on this lane.
                    atGate(() -> accept(connection, address));
                    return;
                }
                PlayerConnection target = open.get(connection);
                if (target == null || target.worker() == null) {
                    if (method == Layout.PACKET_CLOSE) {
                        // An acceptance may still be waiting on the gate after
                        // the core has given up waiting for its answer.
                        atGate(() -> closePending(connection));
                    }
                    return;
                }
                if (target.worker() != worker) {
                    throw new IllegalStateException("packet worker changed");
                }
                switch (method) {
                    case Layout.PACKET_MARK -> {
                        byte[] mark = new byte[body.remaining()];
                        body.get(mark);
                        worker.take(() -> target.mark(mark));
                    }
                    case Layout.PACKET_PLAYING -> {
                        UUID player = new UUID(body.getLong(), body.getLong());
                        arriving.put(player, target);
                        worker.take(() -> playing(target, player));
                    }
                    case Layout.PACKET_CLOSE -> worker.take(target::closeFromCore);
                    case Layout.PACKET_FRAME -> {
                        byte[] bytes = new byte[body.remaining()];
                        body.get(bytes);
                        worker.take(() -> {
                            ChunkDictionary.Offer offer = target.frame(bytes);
                            write(target, offer.view(ByteBufAllocator.DEFAULT), offer);
                        });
                    }
                    case Layout.PACKET_IN, Layout.PACKET_OUT -> {
                        if (whole == null) {
                            whole = ByteBufAllocator.DEFAULT.heapBuffer(body.remaining());
                            whole.writeBytes(body);
                        }
                        ByteBuf packet = whole;
                        worker.take(method == Layout.PACKET_IN
                                ? () -> target.clientPacket(packet) : () -> write(target, packet, null));
                        whole = null; // the worker now owns the buffer
                    }
                    default -> throw new IllegalStateException("unknown record " + method + " of the core");
                }
            } finally {
                if (whole != null) {
                    whole.release();
                }
            }
        }

        /** The threads of the players begin with what has been read for them, and flush at its end. */
        @Override
        public void handOver() {
            worker.handOver(Connections.this::flush);
        }

        @Override
        public boolean settle() {
            return Live.settle();
        }
    }

    private void atGate(Runnable action) {
        if (readers[0].inEventLoop()) {
            action.run();
        } else {
            readers[0].execute(action);
        }
    }

    private void closePending(int id) {
        PlayerConnection target = open.get(id);
        if (target != null) {
            PacketWorker worker = target.worker();
            if (worker == null) {
                forget(target);
                target.gone();
            } else {
                worker.execute(target::closeFromCore);
            }
        }
    }

    private void write(PlayerConnection target, ByteBuf packet, ChunkDictionary.Offer offer) {
        unflushed.get().add(target);
        sending.set(target);
        try {
            target.serverPacket(packet, offer);
        } finally {
            sending.set(null);
        }
    }

    /** Whether this thread flushes the connection when it has passed on what the core has sent. */
    boolean flushes(PlayerConnection connection) {
        return unflushed.get().contains(connection);
    }

    private void flush() {
        Set<PlayerConnection> written = unflushed.get();
        for (PlayerConnection connection : written) {
            connection.channel.flush();
        }
        written.clear();
    }

    private void playing(PlayerConnection target, UUID player) {
        try {
            if (target.channel.isOpen()) {
                target.playing(player);
                // The thread of an older connection may be late, after the player has come back.
                players.merge(player, target, (known, now) -> now.id - known.id > 0 ? now : known);
            }
        } finally {
            arriving.remove(player, target);
        }
    }

    void afterPackets(UUID player, Runnable work) {
        PlayerConnection connection = players.get(player);
        if (connection != null) {
            connection.afterPackets(work);
        }
    }

    /** Where the packets of a player wait when a plugin takes the one that it has just got to the server thread. */
    Turn turn() {
        PlayerConnection connection = sending.get();
        return connection == null ? null : connection.line.reserve();
    }

    private void accept(int id, String address) {
        int colon = address.lastIndexOf(':');
        String host = address.substring(0, colon).replaceAll("[\\[\\]]|%.*", "");
        PlayerConnection connection = new PlayerConnection(this, id,
                new InetSocketAddress(host, Integer.parseInt(address.substring(colon + 1))));
        open.put(id, connection);
        official.put(connection.connection, connection);
        waiting.put(connection.channel, connection);
        try {
            gate().accept(connection.channel);
        } catch (RuntimeException e) {
            logger.log(Level.WARNING, "A plugin failed to accept a connection", e);
        }
        EventLoop thread = readers[0];
        try {
            thread = connection.channel.eventLoop();
        } catch (IllegalStateException e) {
            waiting.remove(connection.channel); // a plugin has kept the channel from its thread
        }
        // The thread of the connection now builds its pipeline. Plugins often add their handlers in a task of their own
        // then, so the answer is given in a task that is made behind that.
        EventLoop own = thread;
        Runnable answer = () -> connection.answer(
                hollow.gateIsTouched(gate()) || ChannelListeners.exist() || Clicks.areWanted());
        own.execute(() -> own.execute(answer));
    }

    void send(int method, int connection, byte[] body) {
        send(method, connection, MemorySegment.ofArray(body));
    }

    void send(int method, int connection, ByteBuf body) {
        if (body.hasArray()) {
            int start = body.arrayOffset() + body.readerIndex();
            send(method, connection, MemorySegment.ofArray(body.array()).asSlice(start, body.readableBytes()));
        } else if (body.nioBufferCount() == 1) {
            send(method, connection, body.nioBuffer());
        } else {
            send(method, connection, ByteBufUtil.getBytes(body));
        }
    }

    void send(int method, int connection, ByteBuffer body) {
        send(method, connection, MemorySegment.ofBuffer(body));
    }

    private void send(int method, int connection, MemorySegment body) {
        try {
            PacketWorker worker = crew.worker(connection);
            if (!worker.inEventLoop()) {
                // Direct calls of Connection and rejected children can
                // run off the event loop. Borrowed buffers end here.
                byte[] copy = body.toArray(java.lang.foreign.ValueLayout.JAVA_BYTE);
                worker.execute(() -> send(method, connection, copy));
                return;
            }
            ports[worker.number()].send(method, connection, body);
        } catch (IOException e) {
            throw new IllegalStateException("the core does not answer any more", e);
        }
    }

    /** Plugins may still ask for the connection while they hear that its player has left. */
    void forget(PlayerConnection connection) {
        open.remove(connection.id, connection);
        official.remove(connection.connection, connection);
        waiting.remove(connection.channel);
        if (connection.player() != null && Live.players().byUuid(connection.player()) == null) {
            players.remove(connection.player(), connection);
        }
    }

    /** The player is not in the game any more. */
    void left(UUID player) {
        PlayerConnection connection = players.get(player);
        if (connection != null && !connection.channel.isOpen()) {
            players.remove(player, connection);
        }
    }

    /** Replaces the method with which a Connection hands over what the client sent. Plugins also call it, and without a context. */
    public static void received(Object connection, ChannelHandlerContext context, Object packet) {
        if (context == null) {
            PlayerConnection own = Internals.hollow().connections().find(connection);
            if (own != null) {
                own.received(packet);
            }
        } else if (context.channel() instanceof PlayerChannel channel
                && channel.wire() instanceof PlayerConnection own && own.connection == connection) {
            own.received(packet);
        }
    }

    /** The one that a plugin means when it has the official object. */
    PlayerConnection of(Object connection) {
        PlayerConnection found = find(connection);
        if (found == null) {
            throw new IllegalStateException("this player is not connected any more");
        }
        return found;
    }

    private PlayerConnection find(Object connection) {
        return official.get(connection);
    }

    void watch(UUID player) {
        PlayerConnection connection = players.get(player);
        if (connection != null) {
            connection.watch();
        }
    }

    /** The present Connection of a player, or null when the core has none for him. */
    Object connectionOf(UUID player) {
        boolean waits = !onNetworkThread();
        if (waits) {
            long begin = System.nanoTime();
            for (PacketLoop reader : readers) {
                reader.catchUp(reader.sent(), READER_PATIENCE - (System.nanoTime() - begin));
            }
        }
        PlayerConnection connection = arriving.get(player);
        if (connection == null) {
            connection = players.get(player);
        } else if (waits) {
            awaitArrival(connection);
        }
        return connection == null ? null : connection.connection;
    }

    /**
     * Waits until the pipeline is that of a player in the game. When a plugin holds up the thread, the connection has to do as it is,
     * because the server thread waits here.
     */
    private static void awaitArrival(PlayerConnection connection) {
        PacketWorker thread = connection.worker();
        if (thread == null) {
            return;
        }
        try {
            thread.submit(() -> {}).get(ARRIVAL_PATIENCE, TimeUnit.NANOSECONDS);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        } catch (ExecutionException | TimeoutException e) {
            return;
        }
    }

    private boolean onNetworkThread() {
        for (PacketLoop reader : readers) {
            if (reader.inEventLoop()) {
                return true;
            }
        }
        for (EventExecutor thread : crew) {
            if (thread.inEventLoop()) {
                return true;
            }
        }
        return false;
    }
}
