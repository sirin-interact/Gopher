package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import io.netty.buffer.ByteBuf;
import io.netty.buffer.Unpooled;
import org.junit.jupiter.api.Test;

class ChunkPalettesTest {
    private static final int FIRST = 32366;
    private static final int ID = 155;

    @Test
    void directPalettesRoundTripAcrossTheRegistryBoundary() {
        for (int protocol : new int[] {774, 776, 779}) {
            char[] display = new char[65536 - FIRST];
            display[0] = 513;
            display[display.length - 1] = 1234;
            ChunkPalettes palettes = new ChunkPalettes(ID, protocol, 70, FIRST, display);
            ByteBuf packet = Unpooled.buffer();
            try {
                int counts = protocol < 775 ? 2 : 4;
                // An offset, a multi-byte packet id, coordinates and a heightmap.
                packet.writeByte(9).writeByte(128 | (ID & 127)).writeByte(ID >> 7).writeLong(7);
                packet.writeByte(1).writeByte(4).writeByte(2).writeLong(1).writeLong(2);
                int length = packet.writerIndex();
                packet.writeZero(3);
                // One local palette followed by a single biome.
                packet.writeZero(counts).writeByte(4).writeByte(2).writeByte(0).writeByte(129).writeByte(1);
                packet.writeZero(2048).writeByte(0).writeByte(42);
                int first = direct(packet, counts);
                if (protocol < 779) {
                    packet.writeByte(7).writeZero(8 * Long.BYTES);
                } else {
                    packet.writeByte(1).writeByte(2).writeByte(5).writeByte(10).writeZero(64 * Long.BYTES);
                }
                int last = direct(packet, counts);
                packet.writeByte(0).writeByte(1);
                int size = packet.writerIndex() - length - 3;
                packet.setByte(length, 128 | (size & 127))
                        .setByte(length + 1, 128 | (size >> 7 & 127)).setByte(length + 2, size >> 14);
                packet.writeInt(42);
                assertFalse(palettes.isChunk(packet));
                packet.skipBytes(1);
                assertTrue(palettes.isChunk(packet));
                ByteBuf original = packet.copy();
                try {
                    palettes.convert(packet, true);
                    assertEquals(1, packet.readerIndex());
                    long expected = 1L | 173L << 16 | 511L << 32 | 32365L << 48;
                    assertEquals(16, packet.getByte(first - 1));
                    assertEquals(expected, packet.getLong(first));
                    assertEquals(expected, packet.getLong(last + 1023 * Long.BYTES));
                    palettes.convert(packet, false);
                    assertEquals(original, packet);
                    // An engine that already wrote the client width must not be translated twice.
                    palettes.convert(packet, false);
                    assertEquals(original, packet);
                    palettes.convert(packet, true);
                    packet.setLong(last, FIRST | 65535L << 16 | 123L << 32 | 1L << 48);
                    palettes.convert(packet, false);
                    assertEquals(513L | 1234L << 15 | 123L << 30 | 1L << 45, packet.getLong(last));
                } finally {
                    original.release();
                }
            } finally {
                packet.release();
            }
        }
    }

    private static int direct(ByteBuf packet, int counts) {
        packet.writeZero(counts).writeByte(15);
        int at = packet.writerIndex();
        for (int i = 0; i < 1024; i++) {
            packet.writeLong(1L | 173L << 15 | 511L << 30 | 32365L << 45);
        }
        return at;
    }

    @Test
    void truncatedSectionsDoNotReachTheFollowingData() {
        ChunkPalettes palettes = new ChunkPalettes(1, 776, 70, FIRST, new char[1000]);
        ByteBuf packet = Unpooled.buffer();
        try {
            packet.writeByte(1).writeLong(0).writeByte(0).writeByte(5).writeInt(0).writeByte(15).writeZero(8192);
            assertThrows(IllegalArgumentException.class, () -> palettes.convert(packet, true));
            assertEquals(0, packet.readerIndex());
            assertEquals(15, packet.getByte(15));
        } finally {
            packet.release();
        }
    }
}
