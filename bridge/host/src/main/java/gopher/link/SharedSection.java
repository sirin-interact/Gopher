package gopher.link;

import gopher.gen.WorldLayout;
import java.lang.foreign.MemorySegment;
import java.lang.foreign.ValueLayout;
import java.lang.invoke.VarHandle;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;

/**
 * A section in the memory of the core. Everything here is an answer from one moment, or none: then the chunk is not loaded, the
 * section is not inside of the world, or the core has been writing all the time. Whoever gets none has to ask the core.
 *
 * <p>The core makes the version of what it changes odd before and even again after that. A single block may also change without the
 * first, because nobody can see half of it. So what has been read is right when the version was even and still is the same.
 */
public final class SharedSection {
    /** Instead of a number. */
    public static final int UNKNOWN = -1;

    private static final int VOLUME = 4096;
    private static final int TRIES = 64;
    private static final int NIBBLE = 15;

    private final SharedWorlds worlds;
    private final MemorySegment memory;
    private final int world;
    private final int x;
    private final int y;
    private final int z;
    /** 0 as long as the section has not been found. */
    private long row;
    private long turnAt;
    private int turn;

    SharedSection(SharedWorlds worlds, int world, int x, int y, int z) {
        this.worlds = worlds;
        this.memory = worlds.memory;
        this.world = world;
        this.x = x;
        this.y = y;
        this.z = z;
    }

    private boolean find() {
        row = 0;
        long found = worlds.find(world, x, z);
        if (found == 0) {
            return false;
        }
        long place = SharedWorlds.place((int) (found >>> 32));
        long index = (long) y - memory.get(SharedWorlds.INT, place + WorldLayout.PLACE_LOWEST);
        int count = memory.get(SharedWorlds.INT, place + WorldLayout.PLACE_COUNT);
        long rows = worlds.slot(memory.get(SharedWorlds.INT, place + WorldLayout.PLACE_ROWS));
        // The first and the last row are outside of the world and only have light, for which the core has more rules.
        if (rows == 0 || index < 1 || index >= count - 1 || count > WorldLayout.LARGEST_SLOT / WorldLayout.ROW) {
            return false;
        }
        turnAt = place + WorldLayout.PLACE_TURN;
        turn = (int) found;
        row = rows + index * WorldLayout.ROW;
        return true;
    }

    /** What follows is not read before this. */
    private int version(long row, int of) {
        return (int) SharedWorlds.INTS.getAcquire(memory, row + of);
    }

    /** Whether everything read since {@link #version} belongs together. Without the chunk the section has to be found again. */
    private boolean isStill(long row, int of, int version) {
        VarHandle.loadLoadFence();
        boolean same = (version & 1) == 0 && memory.get(SharedWorlds.INT, row + of) == version;
        VarHandle.loadLoadFence(); // the version only was that of this section if the chunk still is there after it
        if (memory.get(SharedWorlds.INT, turnAt) != turn) {
            this.row = 0;
            return false;
        }
        if (!same) {
            Thread.onSpinWait();
        }
        return same;
    }

    private int u16(long at) {
        return memory.get(SharedWorlds.CHAR, at);
    }

    private int u8(long at) {
        return memory.get(ValueLayout.JAVA_BYTE, at) & 0xFF;
    }

    /** The state of a block. */
    public int state(int cell) {
        for (int tries = 0; tries < TRIES && (row != 0 || find()); tries++) {
            long row = this.row;
            int version = version(row, WorldLayout.ROW_CONTENT);
            int state = state(row, cell);
            if (isStill(row, WorldLayout.ROW_CONTENT, version)) {
                return state;
            }
        }
        return UNKNOWN;
    }

    private int state(long row, int cell) {
        int kind = u8(row + WorldLayout.ROW_KIND);
        if (kind == WorldLayout.UNIFORM) {
            return u16(row + WorldLayout.ROW_SINGLE);
        }
        long at = worlds.slot(memory.get(SharedWorlds.INT, row + WorldLayout.ROW_BLOCKS));
        if (at == 0) {
            return UNKNOWN;
        }
        return switch (kind) {
            case WorldLayout.FOUR_BIT -> u16(at + WorldLayout.FOUR_BIT_PALETTE
                    + 2L * (u8(at + (cell >> 1)) >> (cell & 1) * 4 & NIBBLE));
            case WorldLayout.EIGHT_BIT -> u16(at + WorldLayout.EIGHT_BIT_PALETTE + 2L * u8(at + cell));
            default -> u16(at + 2L * cell);
        };
    }

    /** The number of the biome at a block. */
    public int biome(int cell) {
        for (int tries = 0; tries < TRIES && (row != 0 || find()); tries++) {
            long row = this.row;
            int version = version(row, WorldLayout.ROW_CONTENT);
            int biome = biome(row, cell);
            if (isStill(row, WorldLayout.ROW_CONTENT, version)) {
                return biome;
            }
        }
        return UNKNOWN;
    }

    private int biome(long row, int cell) {
        int kind = u8(row + WorldLayout.ROW_BIOMES);
        if (kind == WorldLayout.BIOME_UNIFORM) {
            return u16(row + WorldLayout.ROW_BIOME);
        }
        long at = worlds.slot(memory.get(SharedWorlds.INT, row + WorldLayout.ROW_BIOME_AT));
        if (at == 0) {
            return UNKNOWN;
        }
        return switch (kind) {
            case WorldLayout.BIOME_TWO -> u16(at + WorldLayout.TWO_BIT_PALETTE + 2L * (u8(at + (cell >> 2)) >> (cell & 3) * 2 & 3));
            case WorldLayout.BIOME_FOUR -> u16(at + WorldLayout.FOUR_BIT_PALETTE
                    + 2L * (u8(at + (cell >> 1)) >> (cell & 1) * 4 & NIBBLE));
            case WorldLayout.BIOME_EIGHT -> u16(at + WorldLayout.EIGHT_BIT_PALETTE + 2L * u8(at + cell));
            case WorldLayout.BIOME_NOISE -> u16(at + 2L * (cell >> 10 << 4 | (cell >> 6 & 3) << 2 | cell >> 2 & 3));
            default -> u16(at + 2L * cell);
        };
    }

    /** The light at a block, that of the sky above that of the blocks, with four bits each. */
    public int light(int cell) {
        for (int tries = 0; tries < TRIES && (row != 0 || find()); tries++) {
            long row = this.row;
            int version = version(row, WorldLayout.ROW_LIGHT);
            int light = light(row + WorldLayout.ROW_SKY, cell) << 4 | light(row + WorldLayout.ROW_GLOW, cell);
            if (isStill(row, WorldLayout.ROW_LIGHT, version)) {
                return light;
            }
        }
        return UNKNOWN;
    }

    private int light(long at, int cell) {
        int ref = memory.get(SharedWorlds.INT, at);
        long slot = isUniform(ref) ? 0 : worlds.slot(ref);
        return slot == 0 ? level(ref) : u8(slot + (cell >> 1)) >> (cell & 1) * 4 & NIBBLE;
    }

    private static boolean isUniform(int ref) {
        return Integer.compareUnsigned(ref, WorldLayout.LIGHT_ARRAY) < 0;
    }

    private static int level(int uniform) {
        return uniform == WorldLayout.LIGHT_FULL ? NIBBLE : 0;
    }

    /** All states, or a single one when the core has no more, or null. */
    public char[] states() {
        for (int tries = 0; tries < TRIES && (row != 0 || find()); tries++) {
            long row = this.row;
            int version = version(row, WorldLayout.ROW_CONTENT);
            int kind = u8(row + WorldLayout.ROW_KIND);
            char single = (char) u16(row + WorldLayout.ROW_SINGLE);
            long at = worlds.slot(memory.get(SharedWorlds.INT, row + WorldLayout.ROW_BLOCKS));
            Packing packing = switch (kind) {
                case WorldLayout.UNIFORM -> Packing.NONE;
                case WorldLayout.FOUR_BIT -> Packing.FOUR;
                case WorldLayout.EIGHT_BIT -> Packing.EIGHT;
                default -> Packing.DIRECT;
            };
            byte[] copy = copy(packing, at);
            if (isStill(row, WorldLayout.ROW_CONTENT, version)) {
                return packing.unpack(copy, single);
            }
        }
        return null;
    }

    /** All biomes, or one for each 4 by 4 by 4 blocks, or a single one, or null. */
    public char[] biomes() {
        for (int tries = 0; tries < TRIES && (row != 0 || find()); tries++) {
            long row = this.row;
            int version = version(row, WorldLayout.ROW_CONTENT);
            int kind = u8(row + WorldLayout.ROW_BIOMES);
            char single = (char) u16(row + WorldLayout.ROW_BIOME);
            long at = worlds.slot(memory.get(SharedWorlds.INT, row + WorldLayout.ROW_BIOME_AT));
            Packing packing = switch (kind) {
                case WorldLayout.BIOME_UNIFORM -> Packing.NONE;
                case WorldLayout.BIOME_TWO -> Packing.TWO;
                case WorldLayout.BIOME_FOUR -> Packing.FOUR;
                case WorldLayout.BIOME_EIGHT -> Packing.EIGHT;
                case WorldLayout.BIOME_NOISE -> Packing.NOISE;
                default -> Packing.DIRECT;
            };
            byte[] copy = copy(packing, at);
            if (isStill(row, WorldLayout.ROW_CONTENT, version)) {
                return packing.unpack(copy, single);
            }
        }
        return null;
    }

    /**
     * What is in a slot goes away quickly, so that the core seldom gets in the way, and is only understood later. A copy is also made
     * when the version is odd already, because that takes about as long as the core needs to finish.
     */
    private byte[] copy(Packing packing, long at) {
        byte[] copy = new byte[at == 0 ? 0 : packing.size];
        MemorySegment.copy(memory, ValueLayout.JAVA_BYTE, at, copy, 0, copy.length);
        return copy;
    }

    /** The light of all blocks in the form of {@link #light(int)}, or a single one, or null. */
    public byte[] light() {
        for (int tries = 0; tries < TRIES && (row != 0 || find()); tries++) {
            long row = this.row;
            int version = version(row, WorldLayout.ROW_LIGHT);
            int sky = memory.get(SharedWorlds.INT, row + WorldLayout.ROW_SKY);
            int glow = memory.get(SharedWorlds.INT, row + WorldLayout.ROW_GLOW);
            byte[] fromSky = levels(sky);
            byte[] fromBlocks = levels(glow);
            if (!isStill(row, WorldLayout.ROW_LIGHT, version)) {
                continue;
            }
            if (fromSky == null && fromBlocks == null) {
                return new byte[] {(byte) (level(sky) << 4 | level(glow))};
            }
            byte[] light = new byte[VOLUME];
            for (int i = 0; i < VOLUME / 2; i++) { // two blocks each
                int above = fromSky == null ? level(sky) * 0x11 : fromSky[i];
                int below = fromBlocks == null ? level(glow) * 0x11 : fromBlocks[i];
                light[2 * i] = (byte) (above << 4 | below & NIBBLE);
                light[2 * i + 1] = (byte) (above & 0xF0 | below >> 4 & NIBBLE);
            }
            return light;
        }
        return null;
    }

    private byte[] levels(int ref) {
        long at = isUniform(ref) ? 0 : worlds.slot(ref);
        if (at == 0) {
            return null;
        }
        byte[] levels = new byte[VOLUME / 2];
        MemorySegment.copy(memory, ValueLayout.JAVA_BYTE, at, levels, 0, levels.length);
        return levels;
    }

    /** How a slot holds one number for each block: as it is, or as an index into a palette behind all of them. */
    private enum Packing {
        NONE(0),
        TWO(WorldLayout.TWO_BIT_PALETTE + 4 * Character.BYTES),
        FOUR(WorldLayout.FOUR_BIT_PALETTE + 16 * Character.BYTES),
        EIGHT(WorldLayout.EIGHT_BIT_PALETTE + 256 * Character.BYTES),
        DIRECT(VOLUME * Character.BYTES),
        NOISE(VOLUME / 64 * Character.BYTES);

        /** In bytes, with the palette. */
        private final int size;

        Packing(int size) {
            this.size = size;
        }

        char[] unpack(byte[] copy, char single) {
            if (this == NONE) {
                return new char[] {single};
            }
            if (copy.length < size) {
                return null; // the slot was none
            }
            return switch (this) {
                case TWO -> two(copy);
                case FOUR -> four(copy);
                case EIGHT -> eight(copy);
                default -> numbers(copy, 0, new char[size / Character.BYTES]);
            };
        }

        // Each has its own loop with arrays of a known length, because that takes half the time.

        private static char[] numbers(byte[] copy, int from, char[] into) {
            ByteBuffer.wrap(copy, from, into.length * Character.BYTES).order(ByteOrder.LITTLE_ENDIAN).asCharBuffer().get(into);
            return into;
        }

        private static char[] two(byte[] copy) {
            char[] palette = numbers(copy, WorldLayout.TWO_BIT_PALETTE, new char[4]);
            char[] all = new char[VOLUME];
            for (int i = 0; i < VOLUME / 4; i++) {
                int word = copy[i];
                all[4 * i] = palette[word & 3];
                all[4 * i + 1] = palette[word >> 2 & 3];
                all[4 * i + 2] = palette[word >> 4 & 3];
                all[4 * i + 3] = palette[word >> 6 & 3];
            }
            return all;
        }

        private static char[] four(byte[] copy) {
            char[] palette = numbers(copy, WorldLayout.FOUR_BIT_PALETTE, new char[16]);
            char[] all = new char[VOLUME];
            for (int i = 0; i < VOLUME / 2; i++) {
                int word = copy[i];
                all[2 * i] = palette[word & 15];
                all[2 * i + 1] = palette[word >> 4 & 15];
            }
            return all;
        }

        private static char[] eight(byte[] copy) {
            char[] palette = numbers(copy, WorldLayout.EIGHT_BIT_PALETTE, new char[256]);
            char[] all = new char[VOLUME];
            for (int i = 0; i < VOLUME; i++) {
                all[i] = palette[copy[i] & 0xFF];
            }
            return all;
        }
    }
}
