package gopher.relink;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;

/** Edits the constant pool of a class file directly. */
final class ConstantPool {
    private static final int HEADER = 8;

    private ConstantPool() {}

    /** Whether a name that consists of ASCII letters is anywhere in the file. */
    static boolean mentions(byte[] classFile, String name) {
        byte[] wanted = name.getBytes(StandardCharsets.US_ASCII);
        int last = wanted.length - 1;
        for (int i = last; i < classFile.length; i++) {
            if (classFile[i] == wanted[last] && Arrays.equals(classFile, i - last, i + 1, wanted, 0, last + 1)) {
                return true;
            }
        }
        return false;
    }

    /** Renames a type everywhere: class references, descriptors and signatures all live in text entries of the pool. */
    static byte[] renameType(byte[] classFile, String from, String to) {
        ByteArrayOutputStream result = new ByteArrayOutputStream(classFile.length + 256);
        DataInputStream in = new DataInputStream(new ByteArrayInputStream(classFile));
        DataOutputStream out = new DataOutputStream(result);
        try {
            out.write(in.readNBytes(HEADER));
            int count = in.readUnsignedShort();
            out.writeShort(count);
            for (int i = 1; i < count; i++) {
                int tag = in.readUnsignedByte();
                out.writeByte(tag);
                switch (tag) {
                    case 1 -> out.writeUTF(renamed(in.readUTF(), from, to));
                    case 7, 8, 16, 19, 20 -> out.write(in.readNBytes(2));
                    case 15 -> out.write(in.readNBytes(3));
                    case 5, 6 -> {
                        out.write(in.readNBytes(8));
                        i++;
                    }
                    default -> out.write(in.readNBytes(4));
                }
            }
            in.transferTo(out);
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
        return result.toByteArray();
    }

    private static String renamed(String text, String from, String to) {
        if (text.equals(from)) {
            return to;
        }
        return text.replace('L' + from + ';', 'L' + to + ';').replace('L' + from + '<', 'L' + to + '<');
    }
}
