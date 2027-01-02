package gopher.link;

import gopher.gen.In;
import gopher.gen.Layout;
import gopher.gen.Out;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.lang.foreign.MemorySegment;
import java.lang.foreign.ValueLayout;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.StandardSocketOptions;
import java.nio.channels.ServerSocketChannel;
import java.nio.channels.SocketChannel;
import java.util.function.Consumer;

/** The other end of both channels, in the same process and without the skill of the real one. */
final class FakeCore implements AutoCloseable {
    private static final int LOG2 = 16;
    private static final int FRAGMENT = 4096;
    private static final int DATA = Layout.OFF_DATA;
    private static final int CHANNELS = Layout.PACKET_CHANNEL + Layout.THREADS;

    /** Answers an op of the host by filling in the result. */
    @FunctionalInterface
    interface Ops {
        void run(int op, In arguments, Out result);
    }

    /** One end of one channel. */
    static final class Side {
        private final Region region;
        private final Ring down;
        private final Ring up;
        private final Doorbell doorbell;
        int kind;
        int method;
        int id;

        private final long issued;

        Side(Region region, int channel, Doorbell doorbell) {
            this.region = region;
            long entry = Layout.OFF_TABLE + (long) channel * Layout.TABLE_STRIDE;
            issued = region.memory.get(Region.INT, entry + Layout.TABLE_CONTROL) + Layout.CTL_ISSUED;
            this.doorbell = doorbell;
            down = region.ring(channel, false);
            up = region.ring(channel, true);
        }

        void announce() {
            Region.LONGS.getAndAdd(region.memory, issued, 1L);
        }

        void write(int kind, int method, int id, Out out) throws IOException {
            announce();
            publish(kind, method, id, out);
        }

        void publish(int kind, int method, int id, Out out) throws IOException {
            int from = 0;
            do {
                int length = Math.min(out.size() - from, FRAGMENT);
                int flags = from + length < out.size() ? Layout.MORE : 0;
                long payload;
                while ((payload = down.reserve(kind, flags, method, id, length)) < 0) {
                    flush();
                    Thread.onSpinWait();
                }
                out.copyTo(from, region.memory, payload, length);
                from += length;
            } while (from < out.size());
            flush();
        }

        private void flush() throws IOException {
            if (down.publish()) {
                doorbell.ring();
            }
        }

        In read() throws IOException {
            In in = new In();
            boolean more = true;
            while (more) {
                long record = up.next();
                if (record < 0) {
                    up.waitForRecord(true);
                    if (!up.hasRecord()) {
                        doorbell.await();
                    }
                    up.waitForRecord(false);
                    continue;
                }
                long header = region.memory.get(Region.LONG, record);
                kind = (int) (header >>> 32) & 0xFF;
                method = (int) (header >>> 48);
                id = (int) region.memory.get(Region.LONG, record + 8);
                more = (header >>> 40 & Layout.MORE) != 0;
                in.add(region.memory, record + Layout.HEADER, (int) header);
                if (up.release((int) header)) {
                    doorbell.ring();
                }
            }
            return in;
        }
    }

    static final long SIZE = DATA + (2L * CHANNELS << LOG2);

    final Region region;
    final Side main;
    final Side async;
    private int lastId;

    /** The bells are the core's ends of the two connections. */
    FakeCore(Region region, Doorbell mainBell, Doorbell asyncBell) {
        this.region = region;
        main = new Side(region, Layout.MAIN_CHANNEL, mainBell);
        async = new Side(region, Layout.ASYNC_CHANNEL, asyncBell);
    }

    /** Writes the superblock the way the core does. */
    static Region format(MemorySegment memory, long spinNanos) {
        long capacity = 1L << LOG2;
        memory.set(Region.INT, Layout.OFF_VERSION, Layout.VERSION);
        memory.set(Region.LONG, Layout.OFF_SCHEMA, Layout.SCHEMA);
        memory.set(Region.INT, Layout.OFF_SPIN, (int) spinNanos);
        for (int channel = 0; channel < CHANNELS; channel++) {
            long entry = Layout.OFF_TABLE + (long) channel * Layout.TABLE_STRIDE;
            memory.set(Region.INT, entry + Layout.TABLE_CONTROL, 0x1000 + 2 * channel * Layout.CONTROL_STRIDE);
            memory.set(ValueLayout.JAVA_BYTE, entry + Layout.TABLE_DOWN_LOG2, (byte) LOG2);
            memory.set(ValueLayout.JAVA_BYTE, entry + Layout.TABLE_UP_LOG2, (byte) LOG2);
            memory.set(Region.LONG, entry + Layout.TABLE_DOWN, DATA + 2 * channel * capacity);
            memory.set(Region.LONG, entry + Layout.TABLE_UP, DATA + (2 * channel + 1) * capacity);
            memory.set(Region.INT, entry + Layout.TABLE_FRAGMENT, FRAGMENT);
        }
        memory.set(Region.LONG, Layout.OFF_MAGIC, Layout.MAGIC);
        return Region.of(memory);
    }

    /** Two connected doorbells. */
    static Doorbell[] pair() throws IOException {
        try (ServerSocketChannel server = ServerSocketChannel.open()
                .bind(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0))) {
            return new Doorbell[] {doorbell(SocketChannel.open(server.getLocalAddress())), doorbell(server.accept())};
        }
    }

    /** Without this option Linux holds single bytes back until the other side has acknowledged the last ones. */
    static Doorbell doorbell(SocketChannel socket) throws IOException {
        return new Doorbell(socket.setOption(StandardSocketOptions.TCP_NODELAY, true));
    }

    /** Sends a call or an event and serves the ops the host makes until it answers. */
    In exchange(int kind, int method, Consumer<Out> arguments, Ops ops) {
        try {
            int expected = ++lastId;
            Out out = new Out();
            arguments.accept(out);
            main.write(kind, method, expected, out);
            while (true) {
                In in = main.read();
                switch (main.kind) {
                    case Layout.RETURN, Layout.ERROR -> {
                        if (main.id != expected) {
                            throw new IllegalStateException("answer to " + main.id + " instead of " + expected);
                        }
                        if (main.kind == Layout.ERROR) {
                            throw Failure.read(in);
                        }
                        return in;
                    }
                    case Layout.CALL, Layout.ONEWAY -> serve(main, in, ops);
                    default -> throw new IllegalStateException("unexpected record of kind " + main.kind);
                }
            }
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }

    static void serve(Side side, In in, Ops ops) throws IOException {
        int kind = side.kind;
        int id = side.id;
        Out result = new Out();
        int answer = Layout.RETURN;
        try {
            ops.run(side.method, in, result);
        } catch (RuntimeException e) {
            answer = Layout.ERROR;
            Failure.write(result, e);
        }
        if (kind == Layout.CALL) {
            side.write(answer, 0, id, result);
        }
    }

    @Override
    public void close() throws IOException {
        main.doorbell.close();
        async.doorbell.close();
    }
}
