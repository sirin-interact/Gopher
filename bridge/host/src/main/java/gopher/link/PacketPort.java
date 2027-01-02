package gopher.link;

import gopher.gen.Layout;
import java.io.IOException;
import java.lang.foreign.MemorySegment;
import java.nio.ByteBuffer;
import java.util.Objects;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.BooleanSupplier;

/** One reader and its packet worker own a pair of rings. Only that worker writes here. */
public final class PacketPort {
    private static final int INTERACTIVE_BATCH = 16;
    private static final int BYTE_BUDGET = 256 << 10;

    /** Gets one record, or a piece of one when more follow. The memory is only valid during the call. */
    public interface Receiver {
        void record(int method, int connection, ByteBuffer body, boolean more);
    }

    private final Region region;
    private final Ring down;
    private final Ring up;
    private final Doorbell doorbell;
    private final int fragment;
    private long messages;
    private final AtomicBoolean asleep = new AtomicBoolean();

    PacketPort(Region region, Doorbell doorbell) {
        this(region, doorbell, Layout.PACKET_CHANNEL);
    }

    PacketPort(Region region, Doorbell doorbell, int channel) {
        this.region = region;
        this.doorbell = doorbell;
        down = region.ring(channel, false);
        up = region.ring(channel, true);
        fragment = region.fragmentSize(channel);
    }

    void close() throws IOException {
        doorbell.close();
    }

    /** Sends one record. The reader does not wait for others, so the wait for room is short. */
    public void send(int method, int connection, ByteBuffer body) throws IOException {
        send(method, connection, MemorySegment.ofBuffer(body));
    }

    /** Worker only. Copy before returning. No other worker waits for space on this ring. */
    public void send(int method, int connection, MemorySegment source) throws IOException {
        long size = source.byteSize();
        long from = 0;
        do {
            int length = (int) Math.min(size - from, fragment);
            int flags = from + length < size ? Layout.MORE : 0;
            long payload = up.reserve(Layout.ONEWAY, flags, method, connection, length);
            while (payload < 0) {
                publish();
                AsyncPort.pause();
                payload = up.reserve(Layout.ONEWAY, flags, method, connection, length);
            }
            MemorySegment.copy(source, from, region.memory, payload, length);
            from += length;
        } while (from < size);
        publish();
    }

    private void publish() throws IOException {
        if (up.publish()) {
            doorbell.ring();
        }
    }

    /**
     * Shorten a turn for input, acknowledgements and connection changes.
     * Give large payloads a byte budget too. End only between records: no
     * control record may jump ahead of the bytes that it acknowledges.
     */
    public int receive(Receiver receiver, int limit) throws IOException {
        int count = 0;
        long start = down.read();
        for (long record; count < limit && down.read() - start < BYTE_BUDGET && (record = down.next()) >= 0; count++) {
            long header = region.memory.get(Region.LONG, record);
            int length = (int) header;
            int method = (int) (header >>> 48);
            if (method != Layout.PACKET_OUT && method != Layout.PACKET_FRAME
                    && method != Layout.PACKET_DEFINE && method != Layout.PACKET_CHUNK) {
                limit = Math.min(limit, INTERACTIVE_BATCH);
            }
            int connection = (int) region.memory.get(Region.LONG, record + 8);
            ByteBuffer body = region.memory.asSlice(record + Layout.HEADER, length).asByteBuffer();
            boolean more = (header >>> 40 & Layout.MORE) != 0;
            try {
                receiver.record(method, connection, body, more);
            } finally {
                if (!more) {
                    messages++;
                }
                if (down.release(length)) {
                    doorbell.ring();
                }
            }
        }
        return count;
    }

    /** Whole messages accepted by the core, including ones not yet in
     * the ring. The worker's server-thread barriers must include them. */
    public long sent() {
        return down.issued();
    }

    /** How much of that the receiving thread has handed over, which is where the present record begins. Only that thread may ask. */
    public long received() {
        return messages;
    }

    /** Tells the core how many records one of the threads for the players has got, so that it notices when the thread hangs. */
    public void given(int thread, int count) {
        Region.INTS.setOpaque(region.memory, place(thread) + Layout.THREAD_GIVEN, count);
    }

    /** Tells the core how many of them the thread is done with. */
    public void done(int thread, int count) {
        Region.INTS.setOpaque(region.memory, place(thread) + Layout.THREAD_DONE, count);
    }

    /** External work may inject a packet before the next record of the core. */
    public void tasks(int thread, int delta) {
        Region.INTS.getAndAdd(region.memory, place(thread) + Layout.THREAD_TASKS, delta);
    }

    public long epoch() {
        return (long) Region.LONGS.getVolatile(region.memory, (long) Layout.OFF_PACKET_EPOCH);
    }

    public void invalidateAll() {
        Region.LONGS.getAndAdd(region.memory, (long) Layout.OFF_PACKET_EPOCH, 1L);
    }

    private static long pipelineSlot(int connection) {
        return Layout.OFF_PIPELINES + Integer.toUnsignedLong(connection) % Layout.PLAYER_SLOTS * Long.BYTES;
    }

    public long pipeline(int connection) {
        return (long) Region.LONGS.getVolatile(region.memory, pipelineSlot(connection));
    }

    public void invalidate(int connection) {
        Region.LONGS.getAndAdd(region.memory, pipelineSlot(connection), 1L);
    }

    private static long place(int thread) {
        return Layout.OFF_THREADS + (long) Objects.checkIndex(thread, Layout.THREADS) * Layout.THREAD_STRIDE;
    }

    /** Sleeps until there is a record, somebody calls wake, or the time is over. */
    public void sleep(long nanos, BooleanSupplier hasWork) throws IOException {
        asleep.set(true);
        down.waitForRecord(true);
        try {
            if (!down.hasRecord() && !hasWork.getAsBoolean()) {
                doorbell.await(nanos);
            }
        } finally {
            down.waitForRecord(false);
            asleep.set(false);
        }
    }

    public void wake() {
        if (asleep.compareAndSet(true, false)) {
            doorbell.wake();
        }
    }
}
