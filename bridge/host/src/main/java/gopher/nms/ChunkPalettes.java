package gopher.nms;

import gopher.boot.pack.PackTables;
import gopher.gen.AddedBlock;
import gopher.value.Values;
import io.netty.buffer.ByteBuf;
import java.util.List;

/**
 * A direct palette has no table. Its reader gets the number of bits from the local registry,
 * even when the packet announces a different width. Crossing 32,768 states changes that
 * width from 15 to 16 for plugin packet handlers. Both representations fit four cells per long.
 */
final class ChunkPalettes {
    private static final int CLIENT_LIMIT = 1 << 15;
    private static final int BLOCKS = 4096;
    private static final int WORDS = BLOCKS / 4;
    private final int packetId;
    private final int counts;
    private final int biomeCells;
    private final int biomeBits;
    private final int first;
    private final char[] display;

    static ChunkPalettes added(Values values, int first, int total, List<AddedBlock> blocks) {
        if (first > CLIENT_LIMIT || total <= CLIENT_LIMIT) {
            return null;
        }
        char[] display = new char[total - first];
        for (AddedBlock block : blocks) {
            int i = block.first() - first;
            for (var state : block.states()) {
                display[i++] = (char) state.display();
            }
        }
        var pack = values.host().pack();
        int biomes = pack.keys("worldgen/biome").size();
        return new ChunkPalettes(chunkId(pack.tables().table("packet")), values.protocol(), biomes, first, display);
    }

    private static int chunkId(PackTables.Table table) {
        String[] names = table.strings("name");
        String[] states = table.strings("state");
        String[] directions = table.strings("direction");
        for (int i = 0; i < names.length; i++) {
            if (names[i].equals("level_chunk_with_light") && states[i].equals("play") && directions[i].equals("clientbound")) {
                return table.ints("id")[i];
            }
        }
        throw new IllegalStateException("Missing chunk packet");
    }

    ChunkPalettes(int packetId, int protocol, int biomes, int first, char[] display) {
        this.packetId = packetId;
        counts = protocol >= 775 ? 4 : 2;
        biomeCells = protocol >= 779 ? BLOCKS : 64;
        biomeBits = Math.max(1, Integer.SIZE - Integer.numberOfLeadingZeros(biomes - 1));
        this.first = first;
        this.display = display;
    }

    boolean isChunk(ByteBuf packet) {
        return Connections.firstVarInt(packet) == packetId;
    }

    /** Only on a private copy of the packet. Keep coordinates, heightmaps, biomes, light and indices intact. */
    void convert(ByteBuf packet, boolean forPlugins) {
        int start = packet.readerIndex();
        try {
            number(packet);
            packet.skipBytes(8);
            for (int i = number(packet); i > 0; i--) {
                number(packet);
                packet.skipBytes(number(packet) * Long.BYTES);
            }
            int size = number(packet);
            if (size > packet.readableBytes()) {
                throw new IllegalArgumentException("Truncated chunk sections");
            }
            int end = packet.readerIndex() + size;
            while (packet.readerIndex() < end) {
                packet.skipBytes(counts);
                int bits = packet.readUnsignedByte();
                if (bits > 8) {
                    if (packet.readerIndex() + WORDS * Long.BYTES > end) {
                        throw new IllegalArgumentException("Truncated direct palette");
                    }
                    if (bits == (forPlugins ? 15 : 16)) {
                        repack(packet, forPlugins);
                    }
                    packet.skipBytes(WORDS * Long.BYTES);
                } else {
                    skip(packet, bits, BLOCKS, 8);
                }
                skip(packet, packet.readUnsignedByte(), biomeCells, biomeCells == BLOCKS ? 8 : 3);
            }
            if (packet.readerIndex() != end) {
                throw new IllegalArgumentException("Invalid chunk section size");
            }
        } finally {
            packet.readerIndex(start);
        }
    }

    private void skip(ByteBuf packet, int bits, int cells, int widest) {
        if (bits == 0) {
            number(packet);
            return;
        }
        if (bits <= widest) {
            for (int i = number(packet); i > 0; i--) {
                number(packet);
            }
        } else {
            bits = biomeBits;
        }
        int perWord = Long.SIZE / bits;
        packet.skipBytes(Math.ceilDiv(cells, perWord) * Long.BYTES);
    }

    /** All lengths and ids in a chunk section fit in three bytes. */
    private static int number(ByteBuf packet) {
        int value = 0;
        for (int shift = 0; shift < 21; shift += 7) {
            byte part = packet.readByte();
            value |= (part & 127) << shift;
            if (part >= 0) {
                return value;
            }
        }
        throw new IllegalArgumentException("Invalid chunk palette number");
    }

    private void repack(ByteBuf packet, boolean forPlugins) {
        int at = packet.readerIndex();
        packet.setByte(at - 1, forPlugins ? 16 : 15);
        for (int end = at + WORDS * Long.BYTES; at < end; at += Long.BYTES) {
            long word = packet.getLong(at);
            if (word != 0) {
                long mapped = forPlugins
                        ? (word & 0x7fff) | (word << 1 & 0x7fff0000L)
                                | (word << 2 & 0x7fff00000000L) | (word << 3 & 0x7fff000000000000L)
                        : client(word) | client(word >>> 16) << 15 | client(word >>> 32) << 30 | client(word >>> 48) << 45;
                packet.setLong(at, mapped);
            }
        }
    }

    private long client(long lane) {
        int id = (char) lane;
        if (id < first) {
            return id;
        }
        if (id - first >= display.length) {
            throw new IllegalArgumentException("Unknown block state " + id);
        }
        return display[id - first];
    }
}
