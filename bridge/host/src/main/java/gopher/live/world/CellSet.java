package gopher.live.world;

import gopher.gen.Cells;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;

/** Blocks of a section in the form in which many of them go to the core at once. */
public final class CellSet {
    private static final byte[] ALL = {};

    private CellSet() {}

    /** The states are one for each block of the section or a single one, of which only those in the mask count. */
    public static Cells cells(int x, int y, int z, long[] mask, char[] states) {
        int count = 0;
        for (long word : mask) {
            count += Long.bitCount(word);
        }
        byte[] chosen = ALL;
        if (count < Sections.VOLUME) {
            chosen = new byte[mask.length * Long.BYTES];
            ByteBuffer.wrap(chosen).order(ByteOrder.LITTLE_ENDIAN).asLongBuffer().put(mask);
        }
        return new Cells(x, y, z, chosen, states(mask, states, count));
    }

    private static byte[] states(long[] mask, char[] states, int count) {
        char[] found = new char[count];
        int at = 0;
        boolean same = true;
        for (int word = 0; word < mask.length; word++) {
            for (long left = mask[word]; left != 0; left &= left - 1) {
                char state = states[states.length == 1 ? 0 : word << 6 | Long.numberOfTrailingZeros(left)];
                same &= at == 0 || state == found[0];
                found[at++] = state;
            }
        }
        int kept = same ? Math.min(count, 1) : count;
        byte[] bytes = new byte[kept * Character.BYTES];
        ByteBuffer.wrap(bytes).order(ByteOrder.LITTLE_ENDIAN).asCharBuffer().put(found, 0, kept);
        return bytes;
    }
}
