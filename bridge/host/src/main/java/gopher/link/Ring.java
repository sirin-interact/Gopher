package gopher.link;

import gopher.gen.Layout;
import java.lang.foreign.MemorySegment;

/**
 * One direction of a channel: a ring of records with one writer and one reader. A side uses only its own half of the
 * methods. Publishing must be sequentially consistent, otherwise a sleeping reader can be missed.
 */
final class Ring {
    private static final int ALIGNMENT = 8;

    private final MemorySegment memory;
    private final long tail;
    private final long head;
    private final long readerWaits;
    private final long writerWaits;
    private final long data;
    private final long capacity;

    private long writeAt;
    private long knownHead;
    private long readAt;
    private long knownTail;
    private long published;

    Ring(MemorySegment memory, long control, long data, long capacity) {
        this.memory = memory;
        this.data = data;
        this.capacity = capacity;
        tail = control + Layout.CTL_TAIL;
        head = control + Layout.CTL_HEAD;
        readerWaits = control + Layout.CTL_CONSUMER;
        writerWaits = control + Layout.CTL_PRODUCER;
    }

    private static long space(int length) {
        return (length + Layout.HEADER + ALIGNMENT - 1L) & -ALIGNMENT;
    }

    /** Writes a header and returns the offset of the payload to fill in, or -1 when the ring is full. */
    long reserve(int kind, int flags, int method, int id, int length) {
        long needed = space(length);
        if (needed > capacity / 2) {
            throw new IllegalArgumentException("a record of " + length + " bytes does not fit into the ring");
        }
        long position = writeAt & (capacity - 1);
        long rest = capacity - position;
        long total = rest < needed ? needed + rest : needed;
        if (capacity - (writeAt - knownHead) < total) {
            knownHead = (long) Region.LONGS.getAcquire(memory, head);
            if (capacity - (writeAt - knownHead) < total) {
                return -1;
            }
        }
        if (rest < needed) {
            memory.set(Region.LONG, data + position, rest | (long) Layout.PAD << 32);
            writeAt += rest;
            position = 0;
        }
        long record = data + position;
        memory.set(Region.LONG, record,
                length | (long) kind << 32 | (long) flags << 40 | (long) method << 48);
        memory.set(Region.LONG, record + 8, id & 0xFFFFFFFFL);
        writeAt += needed;
        return record + Layout.HEADER;
    }

    /** Makes all reserved records visible. Returns whether the reader has to be woken. */
    boolean publish() {
        Region.LONGS.setVolatile(memory, tail, writeAt);
        return takeFlag(readerWaits);
    }

    private boolean takeFlag(long flag) {
        return (int) Region.INTS.getVolatile(memory, flag) != 0 && (int) Region.INTS.getAndSet(memory, flag, 0) != 0;
    }

    /** Whether a record of this length fits, wherever it would start. */
    boolean hasRoom(int length) {
        long needed = Math.min(capacity, 2 * space(length));
        return capacity - (writeAt - (long) Region.LONGS.getVolatile(memory, head)) >= needed;
    }

    /** Asks the reader for a doorbell when it makes room. Check hasRoom again before sleeping. */
    void waitForRoom(boolean waiting) {
        Region.INTS.setVolatile(memory, writerWaits, waiting ? 1 : 0);
    }

    /** Returns the offset of the next record, or -1. */
    long next() {
        while (true) {
            if (readAt == knownTail) {
                knownTail = (long) Region.LONGS.getAcquire(memory, tail);
                if (readAt == knownTail) {
                    return -1;
                }
            }
            long record = data + (readAt & (capacity - 1));
            long header = memory.get(Region.LONG, record);
            if ((header >>> 32 & 0xFF) != Layout.PAD) {
                return record;
            }
            readAt += header & 0xFFFFFFFFL;
        }
    }

    /** Gives the current record back. Returns whether the writer has to be woken. */
    boolean release(int length) {
        readAt += space(length);
        if (readAt != knownTail && readAt - published < capacity / 8) {
            return false;
        }
        published = readAt;
        Region.LONGS.setVolatile(memory, head, readAt);
        return takeFlag(writerWaits);
    }

    /** Packet lane only. Includes complete messages still in the producer backlog. */
    long issued() {
        return (long) Region.LONGS.getVolatile(memory, tail - Layout.CTL_TAIL + Layout.CTL_ISSUED);
    }

    /** How far the writer has come. Any thread may ask. */
    long written() {
        return (long) Region.LONGS.getVolatile(memory, tail);
    }

    /** How far the reader has come, which is where the writer was when everything is read. */
    long read() {
        return readAt;
    }

    boolean hasRecord() {
        return (long) Region.LONGS.getVolatile(memory, tail) != readAt;
    }

    /** Asks the writer for a doorbell. Check hasRecord again before sleeping. */
    void waitForRecord(boolean waiting) {
        Region.INTS.setVolatile(memory, readerWaits, waiting ? 1 : 0);
    }
}
