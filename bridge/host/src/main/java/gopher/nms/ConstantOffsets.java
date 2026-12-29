package gopher.nms;

import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;

/** Finds the entries of the constant pool of a class file. The last offset is the end of the pool. */
public final class ConstantOffsets {
    private static final int START = 8;

    private ConstantOffsets() {}

    /** One offset per entry, 0 for the numbers that no entry has. */
    public static int[] of(ByteBuffer in) {
        int count = Short.toUnsignedInt(in.getShort(START));
        int[] offsets = new int[count + 1];
        int at = START + 2;
        for (int i = 1; i < count; i++) {
            offsets[i] = at;
            int tag = in.get(at);
            at += switch (tag) {
                case 1 -> 3 + Short.toUnsignedInt(in.getShort(at + 1));
                case 5, 6 -> 9;
                case 7, 8, 16, 19, 20 -> 3;
                case 15 -> 4;
                default -> 5;
            };
            if (tag == 5 || tag == 6) {
                i++;
            }
        }
        offsets[count] = at;
        return offsets;
    }

    static String text(ByteBuffer in, int offset) {
        int length = Short.toUnsignedInt(in.getShort(offset + 1));
        return new String(in.array(), offset + 3, length, StandardCharsets.UTF_8);
    }
}
