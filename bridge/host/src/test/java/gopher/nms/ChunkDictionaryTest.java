package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import gopher.gen.Layout;
import io.netty.buffer.ByteBuf;
import io.netty.buffer.UnpooledByteBufAllocator;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.Arrays;
import org.junit.jupiter.api.Test;

class ChunkDictionaryTest {
    private static final int SIZE = 65536;
    private static final int ID = SIZE << 8 | 7;
    private final ChunkDictionary dictionary = new ChunkDictionary();

    private static ByteBuffer grant(long ticket) {
        return ByteBuffer.allocate(12).order(ByteOrder.LITTLE_ENDIAN).putInt(ID).putLong(ticket).flip();
    }

    @Test
    void retainedOutputsAreIndependentOfTheSlotAndOtherPlayers() {
        byte[] source = new byte[SIZE];
        Arrays.fill(source, (byte) 42);
        for (int i = 0; i < SIZE; i += 16384) {
            dictionary.define(ID, ByteBuffer.wrap(source, i, 16384), i + 16384 < SIZE);
        }
        var slow = dictionary.resolve(grant(1));
        var other = dictionary.resolve(grant(2));
        Arrays.fill(source, (byte) 3);
        dictionary.define(ID, ByteBuffer.wrap(source), false);
        var newer = dictionary.resolve(grant(3));
        ByteBuf a = slow.view(UnpooledByteBufAllocator.DEFAULT);
        ByteBuf b = other.view(UnpooledByteBufAllocator.DEFAULT);
        ByteBuf direct = UnpooledByteBufAllocator.DEFAULT.directBuffer(SIZE + 1);
        try {
            assertTrue(slow.matches(a));
            a.setByte(SIZE - 1, 0);
            assertFalse(slow.matches(a));
            assertTrue(other.matches(b));
            assertFalse(newer.matches(b));
            direct.writeByte(0).writeBytes(b, 0, SIZE).skipBytes(1);
            assertTrue(slow.matches(direct));
            direct.setByte(173, 99);
            assertFalse(slow.matches(direct));
            assertFalse(slow.matches(b.skipBytes(1)));
            assertEquals(2L, other.echo().order(ByteOrder.LITTLE_ENDIAN).getLong());
        } finally {
            direct.release();
            a.release();
            b.release();
        }
    }

    @Test
    void rejectsUnknownOrIncompleteDefinitions() {
        assertThrows(IllegalStateException.class, () -> dictionary.resolve(grant(1)));
        assertThrows(IllegalStateException.class, () -> dictionary.define(Layout.CHUNK_SLOTS | 256, ByteBuffer.allocate(1), false));
        assertThrows(IllegalStateException.class, () -> dictionary.define((Layout.MAX_CHUNK_BODY + 1) << 8, ByteBuffer.allocate(1), true));
        dictionary.define(ID, ByteBuffer.allocate(SIZE / 2), true);
        assertThrows(IllegalStateException.class, () -> dictionary.resolve(grant(1)));
        assertThrows(IllegalStateException.class, () -> dictionary.define(ID + 1, ByteBuffer.allocate(SIZE / 2), false));
        assertThrows(IllegalStateException.class, () -> dictionary.define(ID, ByteBuffer.allocate(1), false));
    }
}
