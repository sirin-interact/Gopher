package gopher.nms;

import gopher.gen.Layout;
import io.netty.buffer.ByteBuf;
import io.netty.buffer.ByteBufAllocator;
import io.netty.buffer.ByteBufUtil;
import io.netty.buffer.Unpooled;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.Arrays;

/**
 * Owned by the packet reader. Definitions and references arrive in FIFO order.
 * Resolve before handing work to a thread: a slow thread may still use the
 * previous contents of a slot when the reader replaces it.
 */
final class ChunkDictionary {
    private final byte[][] slots = new byte[Layout.CHUNK_SLOTS][];
    private byte[] building;
    private int definition;
    private int filled;

    void define(int id, ByteBuffer fragment, boolean more) {
        // The low byte names a slot. The upper bits give the exact size
        // before the first fragment is copied from the ring.
        int slot = id & 255;
        int length = id >>> 8;
        if (slot >= slots.length || length == 0 || length > Layout.MAX_CHUNK_BODY) {
            throw new IllegalStateException("invalid chunk definition");
        }
        if (building == null) {
            building = new byte[length];
            definition = id;
            filled = 0;
        }
        int count = fragment.remaining();
        if (id != definition || count == 0 || count > length - filled || more != (filled + count < length)) {
            throw new IllegalStateException("inconsistent chunk fragments");
        }
        fragment.get(building, filled, count);
        filled += count;
        if (!more) {
            slots[slot] = building;
            building = null;
        }
    }

    Offer resolve(ByteBuffer body) {
        if (body.remaining() != Integer.BYTES + Long.BYTES || building != null) {
            throw new IllegalStateException("invalid chunk reference");
        }
        int id = body.order(ByteOrder.LITTLE_ENDIAN).getInt();
        int slot = id & 255;
        if (slot >= slots.length || slots[slot] == null || slots[slot].length != id >>> 8) {
            throw new IllegalStateException("unknown chunk definition");
        }
        return new Offer(slots[slot], body.getLong());
    }

    static final class Offer {
        private final byte[] original;
        private final long ticket;

        Offer(byte[] original, long ticket) {
            this.original = original;
            this.ticket = ticket;
        }

        /** Plugins can retain, slice or change this buffer in place. */
        ByteBuf view(ByteBufAllocator allocator) {
            return new SharedPacket(allocator, original);
        }

        /** Compare the final readable bytes, even if a handler returned the same object. */
        boolean matches(ByteBuf output) {
            if (output.readableBytes() != original.length) {
                return false;
            }
            boolean compareArray;
            if (output instanceof SharedPacket packet) {
                if (packet.shares(original)) {
                    return true;
                }
                // After a write we already own a copy. Compare the array
                // directly, avoiding a virtual buffer read for each word.
                compareArray = packet.hasPrivateArray();
            } else {
                compareArray = output.hasArray() && output.unwrap() == null;
            }
            if (compareArray) {
                int from = output.arrayOffset() + output.readerIndex();
                return Arrays.equals(original, 0, original.length, output.array(), from, from + original.length);
            }
            // A slice or duplicate may share a still-private dictionary
            // view. Accessing its array or NIO buffer would force a copy.
            ByteBuf expected = Unpooled.wrappedBuffer(original);
            try {
                return ByteBufUtil.equals(expected, output);
            } finally {
                expected.release();
            }
        }

        ByteBuffer echo() {
            return ByteBuffer.allocate(Long.BYTES).order(ByteOrder.LITTLE_ENDIAN).putLong(0, ticket);
        }
    }
}
