package gopher.link;

import gopher.gen.WorldLayout;
import java.lang.foreign.Arena;
import java.lang.foreign.MemorySegment;
import java.lang.foreign.ValueLayout;

/** The memory of worlds as the core would have it, made by hand and as simple as possible. */
public final class SharedMemory {
    private static final int GROUPS = 16;
    private static final int IN_GROUP = 15;
    private static final int VOLUME = 4096;
    private static final long SLOTS = 1 << 20;

    private final MemorySegment memory;
    /** The first slot is none. */
    private int used = 1;

    public SharedMemory(int slots) {
        memory = Arena.ofAuto().allocate(SLOTS + (long) (slots + 1) * WorldLayout.LARGEST_SLOT, WorldLayout.LARGEST_SLOT);
        memory.set(SharedWorlds.INT, WorldLayout.OFF_VERSION, WorldLayout.VERSION);
        memory.set(SharedWorlds.INT, WorldLayout.OFF_GROUPS, GROUPS);
        memory.set(Region.LONG, WorldLayout.OFF_SLOTS, SLOTS);
        memory.set(Region.LONG, 0, WorldLayout.MAGIC);
    }

    void set(long at, int value) {
        memory.set(SharedWorlds.INT, at, value);
    }

    public SharedWorlds open() {
        return SharedWorlds.of(memory.asReadOnly());
    }

    /** Shows these worlds to a host without another process, or nothing for null. */
    public static void show(Region region, SharedMemory worlds) {
        region.worlds(worlds == null ? null : worlds.open());
    }

    private int slot() {
        return used++ * (WorldLayout.LARGEST_SLOT >> WorldLayout.REF_SHIFT);
    }

    private static long address(int ref) {
        return SLOTS + ((long) ref << WorldLayout.REF_SHIFT);
    }

    /** A chunk with so many sections, the lowest and the highest of which only have light. */
    public final class Chunk {
        private final long place;
        private final int lowest;
        private final long rows;

        private Chunk(long place, int lowest, int rows) {
            this.place = place;
            this.lowest = lowest;
            this.rows = address(rows);
        }

        private long row(int y) {
            return rows + (long) (y - lowest) * WorldLayout.ROW;
        }

        void count(int y, int version) {
            long at = row(y) + version;
            SharedWorlds.INTS.setVolatile(memory, at, memory.get(SharedWorlds.INT, at) + 1);
        }

        public void states(int y, int kind, char... values) {
            count(y, WorldLayout.ROW_CONTENT);
            memory.set(SharedWorlds.CHAR, row(y) + WorldLayout.ROW_SINGLE, values[0]);
            memory.set(ValueLayout.JAVA_BYTE, row(y) + WorldLayout.ROW_KIND, (byte) kind);
            set(row(y) + WorldLayout.ROW_BLOCKS, switch (kind) {
                case WorldLayout.UNIFORM -> 0;
                case WorldLayout.FOUR_BIT -> packed(4, WorldLayout.FOUR_BIT_PALETTE, values);
                case WorldLayout.EIGHT_BIT -> packed(8, WorldLayout.EIGHT_BIT_PALETTE, values);
                default -> packed(16, 0, values);
            });
            count(y, WorldLayout.ROW_CONTENT);
        }

        public void biomes(int y, int kind, char... values) {
            count(y, WorldLayout.ROW_CONTENT);
            memory.set(SharedWorlds.CHAR, row(y) + WorldLayout.ROW_BIOME, values[0]);
            memory.set(ValueLayout.JAVA_BYTE, row(y) + WorldLayout.ROW_BIOMES, (byte) kind);
            set(row(y) + WorldLayout.ROW_BIOME_AT, switch (kind) {
                case WorldLayout.BIOME_UNIFORM -> 0;
                case WorldLayout.BIOME_TWO -> packed(2, WorldLayout.TWO_BIT_PALETTE, values);
                case WorldLayout.BIOME_FOUR -> packed(4, WorldLayout.FOUR_BIT_PALETTE, values);
                case WorldLayout.BIOME_EIGHT -> packed(8, WorldLayout.EIGHT_BIT_PALETTE, values);
                default -> packed(16, 0, values);
            });
            count(y, WorldLayout.ROW_CONTENT);
        }

        /** Light in the form of a {@link gopher.gen.BlockView}, or null for none in the whole section. */
        public void light(int y, byte[] values) {
            count(y, WorldLayout.ROW_LIGHT);
            set(row(y) + WorldLayout.ROW_SKY, values == null ? 0 : levels(values, 4));
            set(row(y) + WorldLayout.ROW_GLOW, values == null ? 0 : levels(values, 0));
            count(y, WorldLayout.ROW_LIGHT);
        }

        void fullSky(int y) {
            set(row(y) + WorldLayout.ROW_SKY, WorldLayout.LIGHT_FULL);
        }

        void nonsense(int y) {
            for (int at : new int[] {WorldLayout.ROW_BLOCKS, WorldLayout.ROW_BIOME_AT, WorldLayout.ROW_SKY, WorldLayout.ROW_GLOW}) {
                set(row(y) + at, -1);
            }
            memory.set(ValueLayout.JAVA_BYTE, row(y) + WorldLayout.ROW_KIND, (byte) WorldLayout.DIRECT);
            memory.set(ValueLayout.JAVA_BYTE, row(y) + WorldLayout.ROW_BIOMES, (byte) WorldLayout.BIOME_DIRECT);
        }

        public void leave() {
            SharedWorlds.INTS.setVolatile(memory, place, memory.get(SharedWorlds.INT, place) + 1);
        }
    }

    /** One number of so many bits for each value, the low ones first, and behind them what the numbers stand for. */
    private int packed(int bits, int palette, char[] values) {
        int ref = slot();
        long at = address(ref);
        int kinds = 0;
        for (int i = 0; i < values.length; i++) {
            if (palette == 0) {
                memory.set(SharedWorlds.CHAR, at + 2L * i, values[i]);
                continue;
            }
            int k = 0;
            while (k < kinds && memory.get(SharedWorlds.CHAR, at + palette + 2L * k) != values[i]) {
                k++;
            }
            if (k == kinds) {
                memory.set(SharedWorlds.CHAR, at + palette + 2L * kinds++, values[i]);
            }
            long in = at + (long) i * bits / 8;
            memory.set(ValueLayout.JAVA_BYTE, in, (byte) (memory.get(ValueLayout.JAVA_BYTE, in) | k << i * bits % 8));
        }
        return ref;
    }

    private int levels(byte[] values, int shift) {
        int ref = slot();
        for (int i = 0; i < VOLUME; i++) {
            long in = address(ref) + i / 2;
            memory.set(ValueLayout.JAVA_BYTE, in, (byte) (memory.get(ValueLayout.JAVA_BYTE, in) | (values[i] >> shift & IN_GROUP) << i % 2 * 4));
        }
        return ref;
    }

    /** Lists a chunk of air without light. */
    public Chunk chunk(int world, int x, int z, int lowest, int count) {
        int hash = (x >> 4) * WorldLayout.MIX_X ^ (z >> 4) * WorldLayout.MIX_Z ^ world * WorldLayout.MIX_WORLD;
        hash = (hash ^ hash >>> 16) * WorldLayout.MIX_Z;
        hash = (hash ^ hash >>> 13) * WorldLayout.MIX_WORLD;
        hash ^= hash >>> 16;
        for (int tries = 0; tries < WorldLayout.TRIES; tries++) {
            int group = hash + tries * (hash >>> 20 | 1) & GROUPS - 1;
            long place = WorldLayout.HEAD + (long) (group << 8 | (z & IN_GROUP) << 4 | x & IN_GROUP) * WorldLayout.PLACE;
            int turn = memory.get(SharedWorlds.INT, place);
            if (turn != 0 && turn % 2 == 0) {
                continue; // another one is there
            }
            int rows = slot();
            set(place + WorldLayout.PLACE_ROWS, rows);
            set(place + WorldLayout.PLACE_WORLD, world);
            set(place + WorldLayout.PLACE_X, x);
            set(place + WorldLayout.PLACE_Z, z);
            set(place + WorldLayout.PLACE_LOWEST, lowest);
            set(place + WorldLayout.PLACE_COUNT, count);
            SharedWorlds.INTS.setVolatile(memory, place, turn + (turn == 0 ? 2 : 1));
            return new Chunk(place, lowest, rows);
        }
        throw new IllegalStateException("no place for the chunk");
    }
}
