package gopher.nms;

import java.lang.classfile.ClassFile;
import java.nio.ByteBuffer;
import java.util.Set;

/**
 * Opens the classes of the official server for plugins, which expect more public members than there are. It changes the
 * flags in place, because thousands of classes pass here at the start.
 */
final class AccessWidener {
    private static final int NOT_PUBLIC = ClassFile.ACC_PRIVATE | ClassFile.ACC_PROTECTED;

    /** Name and descriptor of private methods that plugins call. Others stay private, so that nothing overrides them. */
    private final Set<String> wanted;

    AccessWidener(Set<String> wanted) {
        this.wanted = wanted;
    }

    byte[] widen(byte[] classFile) {
        ByteBuffer in = ByteBuffer.wrap(classFile);
        int[] offsets = ConstantOffsets.of(in);
        int at = offsets[offsets.length - 1];
        in.putShort(at, (short) (in.getShort(at) | ClassFile.ACC_PUBLIC));
        boolean isInterface = (in.getShort(at) & ClassFile.ACC_INTERFACE) != 0;
        at += 6;
        at += 2 + 2 * Short.toUnsignedInt(in.getShort(at));
        at = members(in, at, offsets, false, isInterface);
        members(in, at, offsets, true, isInterface);
        return classFile;
    }

    private int members(ByteBuffer in, int start, int[] offsets, boolean methods, boolean isInterface) {
        int at = start + 2;
        for (int left = Short.toUnsignedInt(in.getShort(start)); left > 0; left--) {
            int flags = in.getShort(at);
            if ((flags & ClassFile.ACC_PUBLIC) == 0 && !isInterface
                    && (!methods || opens(flags, in, offsets[Short.toUnsignedInt(in.getShort(at + 2))], offsets[Short.toUnsignedInt(in.getShort(at + 4))]))) {
                in.putShort(at, (short) (flags & ~NOT_PUBLIC | ClassFile.ACC_PUBLIC));
            }
            int attributes = Short.toUnsignedInt(in.getShort(at + 6));
            at += 8;
            for (; attributes > 0; attributes--) {
                at += 6 + in.getInt(at + 2);
            }
        }
        return at;
    }

    private boolean opens(int flags, ByteBuffer in, int name, int descriptor) {
        boolean safe = (flags & ClassFile.ACC_PRIVATE) == 0 || (flags & ClassFile.ACC_STATIC) != 0;
        return safe || in.get(name + 3) == '<' || wanted.contains(ConstantOffsets.text(in, name) + ConstantOffsets.text(in, descriptor));
    }
}
