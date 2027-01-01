package gopher.live.world;

import gopher.link.SharedSection;
import gopher.link.SharedWorlds;
import gopher.live.Live;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;

/** Sections of 16 by 16 by 16 blocks, and the form in which they travel: one number for each, or a single one where all are the same. */
public final class Sections {
    public static final int VOLUME = 4096;

    private Sections() {}

    public static int index(int x, int y, int z) {
        return (y & 15) << 8 | (z & 15) << 4 | x & 15;
    }

    /** Biomes come as one for all, as one for each 4 by 4 by 4 blocks, or like blocks. */
    public static int biomeIndex(char[] biomes, int x, int y, int z) {
        return switch (biomes.length) {
            case 1 -> 0;
            case VOLUME -> index(x, y, z);
            default -> (y & 15) >> 2 << 4 | (z & 15) >> 2 << 2 | (x & 15) >> 2;
        };
    }

    /** The states of the blocks of a section, or a single one where the core has no more. */
    public static char[] states(int world, int x, int y, int z) {
        SharedSection shared = shared(world, x, y, z);
        char[] states = shared == null ? null : shared.states();
        return states == null ? chars(Live.core().blockSection(world, x, y, z)) : states;
    }

    /** The biomes of a section, see {@link #biomeIndex}. */
    public static char[] biomes(int world, int x, int y, int z) {
        SharedSection shared = shared(world, x, y, z);
        char[] biomes = shared == null ? null : shared.biomes();
        return biomes == null ? chars(Live.core().blockBiomes(world, x, y, z)) : biomes;
    }

    /** The light of the blocks of a section, or a single one for all. That of the sky is above that of the blocks. */
    public static byte[] light(int world, int x, int y, int z) {
        SharedSection shared = shared(world, x, y, z);
        byte[] light = shared == null ? null : shared.light();
        return light == null ? Live.core().blockLight(world, x, y, z) : light;
    }

    /** Null where only the core can tell. What the server thread has changed comes first, as it does before every op. */
    private static SharedSection shared(int world, int x, int y, int z) {
        SharedWorlds worlds = Live.region().worlds();
        if (worlds == null) {
            return null;
        }
        if (Live.onServerThread()) {
            Edits.flush();
        }
        return worlds.section(world, x, y, z);
    }

    public static char[] chars(byte[] content) {
        char[] values = new char[content.length / Character.BYTES];
        ByteBuffer.wrap(content).order(ByteOrder.LITTLE_ENDIAN).asCharBuffer().get(values);
        return values;
    }

    public static byte[] bytes(char[] values) {
        byte[] content = new byte[values.length * Character.BYTES];
        ByteBuffer.wrap(content).order(ByteOrder.LITTLE_ENDIAN).asCharBuffer().put(values);
        return content;
    }
}
