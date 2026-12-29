package gopher.live.world;

import java.nio.ByteBuffer;
import java.nio.ByteOrder;

/** The form in which 16 by 16 by 16 blocks travel: one number for each, or a single one where all are the same. */
public final class Sections {
    public static final int VOLUME = 4096;

    private Sections() {}

    public static int index(int x, int y, int z) {
        return (y & 15) << 8 | (z & 15) << 4 | x & 15;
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
