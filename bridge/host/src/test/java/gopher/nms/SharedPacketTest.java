package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertArrayEquals;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import io.netty.buffer.ByteBuf;
import io.netty.buffer.ByteBufAllocator;
import io.netty.buffer.ByteBufUtil;
import io.netty.buffer.Unpooled;
import io.netty.util.IllegalReferenceCountException;
import java.io.OutputStream;
import java.nio.ByteBuffer;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.Consumer;
import org.junit.jupiter.api.Test;

class SharedPacketTest {
    private final byte[] original = new byte[128 * 1024];
    private final ChunkDictionary.Offer offer = new ChunkDictionary.Offer(original, 7);

    @Test
    void readsAndAnEchoKeepTheOriginalStorage() {
        Arrays.fill(original, (byte) 19);
        SharedPacket buf = (SharedPacket) offer.view(ByteBufAllocator.DEFAULT);
        ByteBuf other = Unpooled.directBuffer(32);
        try {
            assertNull(buf.unwrap());
            assertFalse(buf.isReadOnly());
            assertEquals(19, buf.readUnsignedByte());
            assertFalse(offer.matches(buf));
            buf.readerIndex(0);
            assertEquals(0x13131313, buf.slice(5, 7).getIntLE(2));
            assertEquals(0x131313, buf.duplicate().getUnsignedMedium(3));
            buf.getBytes(31, other, 0, 32);
            buf.getBytes(9, new byte[8]);
            buf.getBytes(12, ByteBuffer.allocate(7));
            assertEquals(19, other.getByte(8));
            ByteBuf copy = buf.copy();
            try {
                assertTrue(offer.matches(copy));
                copy.setByte(8, 7);
                assertFalse(offer.matches(copy));
            } finally {
                copy.release();
            }
            assertTrue(offer.matches(buf));
            assertTrue(offer.matches(buf.slice()));
            assertTrue(offer.matches(buf.duplicate()));
            assertTrue(offer.matches(buf.asReadOnly()));
            var parts = Unpooled.compositeBuffer();
            try {
                parts.addComponents(true, buf.retainedSlice(0, 8), buf.retainedSlice(8, original.length - 8));
                assertTrue(offer.matches(parts));
            } finally {
                parts.release();
            }
            assertTrue(buf.shares(original));
        } finally {
            other.release();
            assertTrue(buf.release());
        }
        assertThrows(IllegalReferenceCountException.class, () -> buf.setInt(1, 2));
    }

    @Test
    void allWritableViewsDetachAndRetainedSlicesObserveTheSameChange() {
        List<Consumer<ByteBuf>> mutations = List.of(
                b -> b.setLong(0, 1),
                b -> b.slice(4, 8).setIntLE(3, 1),
                b -> b.duplicate().setMedium(5, 1),
                b -> b.array()[b.arrayOffset() + 7] = 1,
                b -> b.nioBuffer(5, 3).put(2, (byte) 1),
                b -> b.nioBuffers(5, 3)[0].put(2, (byte) 1),
                b -> b.internalNioBuffer(7, 1).put((byte) 1),
                b -> b.setBytes(7, new byte[] {1}),
                b -> b.setBytes(7, ByteBuffer.wrap(new byte[] {1})),
                b -> {
                    ByteBuf value = Unpooled.wrappedBuffer(new byte[] {1});
                    try {
                        b.setBytes(7, value, 0, 1);
                    } finally {
                        value.release();
                    }
                },
                b -> b.capacity(b.capacity() + 123).setByte(7, 1),
                b -> b.writerIndex(7).writeByte(1).writerIndex(original.length));
        for (Consumer<ByteBuf> mutate : mutations) {
            SharedPacket a = (SharedPacket) offer.view(ByteBufAllocator.DEFAULT);
            ByteBuf b = a.retainedSlice(6, 3);
            try {
                mutate.accept(a);
                assertFalse(a.shares(original));
                assertFalse(offer.matches(a));
                assertEquals(0, original[7]);
                assertFalse(a.release());
                assertEquals(1, b.getByte(1));
                b.setByte(1, 0);
                assertTrue(offer.matches(a));
            } finally {
                b.release();
            }
        }
    }

    @Test
    void comparesOnlyReadableBytesAfterDetaching() {
        byte[] other = original.clone();
        SharedPacket packet = new SharedPacket(ByteBufAllocator.DEFAULT, other);
        try {
            assertTrue(offer.matches(packet));
            assertTrue(packet.shares(other));
            assertFalse(packet.hasPrivateArray());
            packet.writeByte(1).skipBytes(1);
            assertTrue(packet.hasPrivateArray());
            assertFalse(offer.matches(packet));
            packet.setByte(packet.writerIndex() - 1, 0);
            packet.setByte(0, 1); // outside the readable range
            assertTrue(offer.matches(packet));
            assertArrayEquals(original, other);
        } finally {
            packet.release();
        }
    }

    @Test
    void anOutputStreamCannotScribbleOnTheDictionary() throws Exception {
        var packet = offer.view(ByteBufAllocator.DEFAULT);
        try {
            packet.getBytes(7, new OutputStream() {
                @Override
                public void write(int value) {}

                @Override
                public void write(byte[] b, int off, int len) {
                    b[off] = 42;
                }
            }, 6);
            assertArrayEquals(new byte[original.length], original);
        } finally {
            packet.release();
        }
    }

    /** Plugins may look at an ordinary buffer on several threads as long as nobody writes. Most ways to read it ask for its array. */
    @Test
    void severalThreadsReadAtOnce() throws Exception {
        byte[] bytes = new byte[600];
        Arrays.fill(bytes, (byte) 19);
        int threads = 3;
        try (var readers = Executors.newFixedThreadPool(threads)) {
            for (int round = 0; round < 300; round++) {
                SharedPacket packet = new SharedPacket(ByteBufAllocator.DEFAULT, bytes);
                AtomicInteger missing = new AtomicInteger(threads);
                List<Future<?>> reading = new ArrayList<>();
                for (int i = 0; i < threads; i++) {
                    ByteBuf view = packet.retainedDuplicate();
                    reading.add(readers.submit(() -> {
                        missing.decrementAndGet();
                        while (missing.get() > 0) {
                            Thread.onSpinWait();
                        }
                        try {
                            assertEquals(0x1313131313131313L, view.getLong(8));
                            assertArrayEquals(bytes, ByteBufUtil.getBytes(view));
                            assertEquals(0x1313131313131313L, view.getLong(16));
                        } finally {
                            view.release();
                        }
                    }));
                }
                for (Future<?> reader : reading) {
                    reader.get();
                }
                assertTrue(packet.release());
            }
        }
    }
}
