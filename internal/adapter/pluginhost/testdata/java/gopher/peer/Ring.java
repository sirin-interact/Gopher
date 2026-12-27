package gopher.peer;

import static gopher.peer.Shared.I;
import static gopher.peer.Shared.L;
import static gopher.peer.Shared.LONG;
import static gopher.peer.Shared.MEM;

import gopher.gen.Layout;

/** One direction of a channel. A side uses either the producer or the consumer half. */
final class Ring {
    private final long tail;
    private final long head;
    private final long consumer;
    private final long producer;
    private final long data;
    private final long cap;

    private long writeAt;
    private long knownHead;
    private long readAt;
    private long knownTail;
    private long freed;

    Ring(int channel, boolean up) {
        long entry = Layout.OFF_TABLE + (long) channel * Layout.TABLE_STRIDE;
        long control = MEM.get(Shared.INT, entry + Layout.TABLE_CONTROL) + (up ? Layout.CONTROL_STRIDE : 0);
        tail = control + Layout.CTL_TAIL;
        head = control + Layout.CTL_HEAD;
        consumer = control + Layout.CTL_CONSUMER;
        producer = control + Layout.CTL_PRODUCER;
        data = MEM.get(LONG, entry + (up ? Layout.TABLE_UP : Layout.TABLE_DOWN));
        cap = 1L << MEM.get(java.lang.foreign.ValueLayout.JAVA_BYTE, entry + (up ? Layout.TABLE_UP_LOG2 : Layout.TABLE_DOWN_LOG2));
    }

    private static long space(int n) {
        return n + Layout.HEADER + 7L & ~7L;
    }

    /** Returns the offset of the payload, or -1 when the ring is full. */
    long reserve(int kind, int flags, int method, int id, int n) {
        long need = space(n);
        long at = writeAt & cap - 1;
        long rest = cap - at;
        long total = rest < need ? need + rest : need;
        if (cap - (writeAt - knownHead) < total) {
            knownHead = (long) L.getAcquire(MEM, head);
            if (cap - (writeAt - knownHead) < total) {
                return -1;
            }
        }
        if (rest < need) {
            MEM.set(LONG, data + at, rest | (long) Layout.PAD << 32);
            writeAt += rest;
            at = 0;
        }
        MEM.set(LONG, data + at, n | (long) kind << 32 | (long) flags << 40 | (long) method << 48);
        MEM.set(LONG, data + at + 8, id & 0xffffffffL);
        writeAt += need;
        return data + at + Layout.HEADER;
    }

    /** Volatile, because the flag must not be read before the tail is visible. */
    boolean publish() {
        L.setVolatile(MEM, tail, writeAt);
        return (int) I.getVolatile(MEM, consumer) != 0 && (int) I.getAndSet(MEM, consumer, 0) != 0;
    }

    /** Returns the offset of the next record header, or -1. */
    long peek() {
        for (;;) {
            if (readAt == knownTail) {
                knownTail = (long) L.getAcquire(MEM, tail);
                if (readAt == knownTail) {
                    return -1;
                }
            }
            long p = data + (readAt & cap - 1);
            long word = MEM.get(LONG, p);
            if ((word >>> 32 & 0xff) != Layout.PAD) {
                return p;
            }
            readAt += word & 0xffffffffL;
        }
    }

    boolean release(int n) {
        readAt += space(n);
        if (readAt != knownTail && readAt - freed < cap / 8) {
            return false;
        }
        freed = readAt;
        L.setVolatile(MEM, head, readAt);
        return (int) I.getVolatile(MEM, producer) != 0 && (int) I.getAndSet(MEM, producer, 0) != 0;
    }

    boolean readable() {
        return (long) L.getVolatile(MEM, tail) != readAt;
    }

    void waiting(boolean on) {
        I.setVolatile(MEM, consumer, on ? 1 : 0);
    }
}
