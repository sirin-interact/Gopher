package gopher.relink;

import gopher.nms.ConstantOffsets;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;

/** Where things are in a class file. Text is read byte by byte, so that it can be written back as it was. */
final class ClassLayout {
    static final int UTF8 = 1;
    static final int CLASS = 7;
    static final int FIELD = 9;
    static final int METHOD = 10;
    static final int INTERFACE_METHOD = 11;
    static final int METHOD_TYPE = 16;
    static final int CALL_SITE = 18;
    /** Behind the start of a field or a method. */
    static final int NAME = 2;
    static final int DESCRIPTOR = 4;

    final ByteBuffer in;
    /** Of the constants by number. The last one is the end of all. */
    final int[] constants;
    final int[] fields;
    final int[] methods;
    private final int attributes;

    ClassLayout(byte[] classFile) {
        in = ByteBuffer.wrap(classFile);
        constants = ConstantOffsets.of(in);
        int at = end() + 6;
        at += 2 + 2 * number(at);
        fields = new int[number(at)];
        at = members(at, fields);
        methods = new int[number(at)];
        attributes = members(at, methods);
    }

    private int members(int start, int[] places) {
        int at = start + 2;
        for (int i = 0; i < places.length; i++) {
            places[i] = at;
            int left = number(at + 6);
            at += 8;
            for (; left > 0; left--) {
                at += 6 + in.getInt(at + 2);
            }
        }
        return at;
    }

    int end() {
        return constants[constants.length - 1];
    }

    int number(int at) {
        return Short.toUnsignedInt(in.getShort(at));
    }

    /** The kind of a constant, 0 for the numbers that none has. */
    int kind(int constant) {
        return constants[constant] == 0 ? 0 : in.get(constants[constant]);
    }

    String text(int constant) {
        int at = constants[constant];
        return new String(in.array(), at + 3, number(at + 1), StandardCharsets.ISO_8859_1);
    }

    /** The number of the text with the name of the class itself. */
    int self() {
        return nameOf(number(end() + 2));
    }

    int nameOf(int classConstant) {
        return number(constants[classConstant] + 1);
    }

    /** Numbers of the texts with the names of the superclass and of the interfaces. */
    int[] parents() {
        int parent = number(end() + 4);
        int[] names = new int[number(end() + 6) + (parent == 0 ? 0 : 1)];
        for (int i = 0; i < names.length; i++) {
            int at = parent == 0 ? end() + 8 + 2 * i : i == 0 ? end() + 4 : end() + 6 + 2 * i;
            names[i] = nameOf(number(at));
        }
        return names;
    }

    /** Where the content of the attribute of the class begins, or 0. */
    int attribute(String name) {
        int at = attributes + 2;
        for (int left = number(attributes); left > 0; left--) {
            if (text(number(at)).equals(name)) {
                return at + 6;
            }
            at += 6 + in.getInt(at + 2);
        }
        return 0;
    }
}
