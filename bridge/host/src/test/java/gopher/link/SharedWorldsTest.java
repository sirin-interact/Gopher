package gopher.link;

import static org.junit.jupiter.api.Assertions.assertArrayEquals;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import gopher.gen.WorldLayout;
import java.util.Random;
import org.junit.jupiter.api.Test;

class SharedWorldsTest {
    private static final int VOLUME = 4096;
    private static final int UNKNOWN = SharedSection.UNKNOWN;

    private final Random random = new Random(5);
    private final SharedMemory memory = new SharedMemory(64);
    private final SharedWorlds worlds = memory.open();

    /** So many numbers of so many kinds. */
    private char[] some(int count, int kinds) {
        char[] values = new char[count];
        for (int i = 0; i < count; i++) {
            values[i] = (char) (0xFFFF - 7 * (i < kinds ? i : random.nextInt(kinds)));
        }
        return values;
    }

    private static void nothing(SharedSection section) {
        assertEquals(UNKNOWN, section.state(5));
        assertEquals(UNKNOWN, section.biome(5));
        assertEquals(UNKNOWN, section.light(5));
        assertNull(section.states());
        assertNull(section.biomes());
        assertNull(section.light());
    }

    @Test
    void blocksOfEveryKindAreTheSameAloneAndTogether() {
        SharedMemory.Chunk chunk = memory.chunk(3, -7, 1_000_000, -5, 26);
        SharedSection section = worlds.section(3, -7, -4, 1_000_000);
        int[][] kinds = {{WorldLayout.UNIFORM, 1}, {WorldLayout.FOUR_BIT, 16}, {WorldLayout.EIGHT_BIT, 256}, {WorldLayout.DIRECT, 900}};
        for (int[] kind : kinds) {
            char[] values = some(kind[0] == WorldLayout.UNIFORM ? 1 : VOLUME, kind[1]);
            chunk.states(-4, kind[0], values);
            assertArrayEquals(values, section.states());
            for (int i = 0; i < VOLUME; i++) {
                assertEquals(values[values.length == 1 ? 0 : i], section.state(i));
            }
        }
        assertArrayEquals(new char[] {0}, section.biomes(), "the biomes have not changed");
        assertArrayEquals(new char[] {0}, worlds.section(3, -7, -3, 1_000_000).states(), "nor has the section above");
    }

    @Test
    void biomesOfEveryKindAreTheSameAloneAndTogether() {
        SharedMemory.Chunk chunk = memory.chunk(0, 0, 0, -1, 18);
        SharedSection section = worlds.section(0, 0, 15, 0);
        int[][] kinds = {{WorldLayout.BIOME_UNIFORM, 1, 1}, {WorldLayout.BIOME_TWO, 4, VOLUME}, {WorldLayout.BIOME_FOUR, 16, VOLUME},
            {WorldLayout.BIOME_EIGHT, 250, VOLUME}, {WorldLayout.BIOME_DIRECT, 300, VOLUME}, {WorldLayout.BIOME_NOISE, 40, 64}};
        for (int[] kind : kinds) {
            char[] values = some(kind[2], kind[1]);
            chunk.biomes(15, kind[0], values);
            assertArrayEquals(values, section.biomes());
            for (int i = 0; i < VOLUME; i++) {
                int x = i & 15;
                int y = i >> 8;
                int z = i >> 4 & 15;
                assertEquals(values[switch (values.length) {
                    case 1 -> 0;
                    case 64 -> y / 4 * 16 + z / 4 * 4 + x / 4;
                    default -> i;
                }], section.biome(i));
            }
        }
    }

    @Test
    void lightIsTheSameAloneAndTogether() {
        SharedMemory.Chunk chunk = memory.chunk(0, 1, 1, -1, 4);
        SharedSection section = worlds.section(0, 1, 1, 1);
        assertArrayEquals(new byte[1], section.light());
        chunk.fullSky(1);
        assertArrayEquals(new byte[] {(byte) 0xF0}, section.light());
        assertEquals(0xF0, section.light(77));
        byte[] values = new byte[VOLUME];
        random.nextBytes(values);
        chunk.light(1, values);
        assertArrayEquals(values, section.light());
        for (int i = 0; i < VOLUME; i++) {
            assertEquals(values[i] & 0xFF, section.light(i));
        }
        chunk.fullSky(1);
        for (int i = 0; i < VOLUME; i++) {
            values[i] |= (byte) 0xF0;
        }
        assertArrayEquals(values, section.light(), "only the blocks give a light that differs");
    }

    @Test
    void whatTheCoreIsWritingIsNoAnswer() {
        SharedMemory.Chunk chunk = memory.chunk(0, 0, 0, -1, 18);
        chunk.states(2, WorldLayout.UNIFORM, (char) 9);
        SharedSection section = worlds.section(0, 0, 2, 0);
        chunk.count(2, WorldLayout.ROW_CONTENT);
        assertEquals(UNKNOWN, section.state(0));
        assertEquals(UNKNOWN, section.biome(0));
        assertNull(section.states());
        assertNull(section.biomes());
        assertEquals(0, section.light(0), "light has a version of its own");
        chunk.count(2, WorldLayout.ROW_CONTENT);
        chunk.count(2, WorldLayout.ROW_LIGHT);
        assertEquals(9, section.state(0));
        assertEquals(UNKNOWN, section.light(0));
        assertNull(section.light());
        chunk.count(2, WorldLayout.ROW_LIGHT);
        assertEquals(0, section.light(0));
    }

    @Test
    void onlySectionsOfLoadedChunksInsideOfTheWorldAreKnown() {
        SharedSection section = worlds.section(0, 5, 3, 5);
        nothing(section);
        assertFalse(worlds.has(0, 5, 5));
        SharedMemory.Chunk chunk = memory.chunk(0, 5, 5, -1, 6);
        chunk.states(3, WorldLayout.UNIFORM, (char) 7);
        assertTrue(worlds.has(0, 5, 5));
        assertEquals(7, section.state(0), "who has asked too early finds it now");
        for (int y : new int[] {Integer.MIN_VALUE, -2, -1, 4, 5, Integer.MAX_VALUE}) {
            nothing(worlds.section(0, 5, y, 5));
        }
        for (int[] other : new int[][] {{1, 5, 5}, {0, 6, 5}, {0, 5, 4}, {0, 5 + 16, 5}, {0, 5, 5 - 16}, {-1, 5, 5}}) {
            assertFalse(worlds.has(other[0], other[1], other[2]));
            nothing(worlds.section(other[0], other[1], 3, other[2]));
        }
        chunk.leave();
        assertFalse(worlds.has(0, 5, 5));
        nothing(section);
        memory.chunk(0, 5, 5, -1, 6).states(3, WorldLayout.UNIFORM, (char) 8);
        assertEquals(8, section.state(0), "the chunk is back in another slot");
    }

    /** More chunks than groups that share a place, so that some are only found behind others. */
    @Test
    void chunksWithTheSamePlaceDoNotHideEachOther() {
        int[] at = new int[24];
        for (int i = 0; i < 12; i++) {
            at[2 * i] = random.nextInt(1000) * 16;
            at[2 * i + 1] = -random.nextInt(1000) * 16;
        }
        SharedMemory.Chunk[] chunks = new SharedMemory.Chunk[12];
        for (int i = 0; i < 12; i++) {
            chunks[i] = memory.chunk(0, at[2 * i], at[2 * i + 1], -1, 3);
            chunks[i].states(0, WorldLayout.UNIFORM, (char) (100 + i));
        }
        for (int i = 0; i < 12; i += 2) {
            chunks[i].leave();
        }
        for (int i = 0; i < 12; i++) {
            assertEquals(i % 2 == 1, worlds.has(0, at[2 * i], at[2 * i + 1]));
            assertEquals(i % 2 == 1 ? 100 + i : UNKNOWN, worlds.section(0, at[2 * i], 0, at[2 * i + 1]).state(1));
        }
    }

    /** While the core writes, half of a number may be new. Nobody may look outside of the memory because of that. */
    @Test
    void nonsenseLeadsNowhere() {
        SharedMemory.Chunk chunk = memory.chunk(0, 0, 0, -1, 4);
        chunk.nonsense(1);
        SharedSection section = worlds.section(0, 0, 1, 0);
        assertEquals(UNKNOWN, section.state(4095));
        assertEquals(UNKNOWN, section.biome(4095));
        assertNull(section.states());
        assertNull(section.biomes());
        section.light(4095);
        section.light();
    }

    @Test
    void memoryOfAnotherVersionIsRefused() {
        memory.set(WorldLayout.OFF_VERSION, WorldLayout.VERSION + 1);
        assertThrows(IllegalStateException.class, memory::open);
        memory.set(WorldLayout.OFF_VERSION, WorldLayout.VERSION);
        for (int groups : new int[] {0, 3, 1 << 20, -1}) {
            memory.set(WorldLayout.OFF_GROUPS, groups);
            assertThrows(IllegalStateException.class, memory::open, () -> groups + " groups");
        }
    }
}
