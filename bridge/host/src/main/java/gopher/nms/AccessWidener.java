package gopher.nms;

import java.lang.classfile.ClassFile;
import java.nio.ByteBuffer;
import java.util.Set;

/**
 * Opens the classes of the official server for plugins, which expect more public members than there are. It changes the
 * flags in place, because thousands of classes pass here at the start.
 */
final class AccessWidener {
    /** Plugins find the list of open ports in it by its being private. */
    private static final String PORTS = "net/minecraft/server/network/ServerConnectionListener";
    private static final int NOT_PUBLIC = ClassFile.ACC_PRIVATE | ClassFile.ACC_PROTECTED;

    /**
     * Name and descriptor of members that plugins use. Other private methods stay private, so that nothing overrides them, and
     * nobody finds them who looks for a method by its parameters. Other fields stay final, because some look for that, too.
     */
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
        boolean isRecord = isRecord(in, at, offsets);
        int start = at + 2;
        at += 6;
        at += 2 + 2 * Short.toUnsignedInt(in.getShort(at));
        boolean keepsFields = name(in, start, offsets).equals(PORTS);
        at = members(in, at, offsets, false, isInterface || isRecord, keepsFields);
        members(in, at, offsets, true, isInterface, false);
        return classFile;
    }

    private static boolean isRecord(ByteBuffer in, int at, int[] offsets) {
        return in.getShort(at + 4) != 0 && name(in, at + 4, offsets).equals("java/lang/Record");
    }

    private static String name(ByteBuffer in, int reference, int[] offsets) {
        int type = offsets[Short.toUnsignedInt(in.getShort(reference))];
        return ConstantOffsets.text(in, offsets[Short.toUnsignedInt(in.getShort(type + 1))]);
    }

    /** The JVM relies on some fields being final. */
    private int members(ByteBuffer in, int start, int[] offsets, boolean methods, boolean fixed, boolean closed) {
        int at = start + 2;
        for (int left = Short.toUnsignedInt(in.getShort(start)); left > 0; left--) {
            int flags = in.getShort(at);
            int name = offsets[Short.toUnsignedInt(in.getShort(at + 2))];
            int descriptor = offsets[Short.toUnsignedInt(in.getShort(at + 4))];
            if (!methods && !fixed && (flags & (ClassFile.ACC_STATIC | ClassFile.ACC_FINAL)) == ClassFile.ACC_FINAL
                    && isWanted(in, name, descriptor)) {
                flags &= ~ClassFile.ACC_FINAL;
                in.putShort(at, (short) flags);
            }
            if ((flags & ClassFile.ACC_PUBLIC) == 0 && !(methods && fixed) && !closed
                    && (!methods || opens(flags, in, name, descriptor))) {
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
        return (flags & ClassFile.ACC_PRIVATE) == 0 || in.get(name + 3) == '<' || isWanted(in, name, descriptor);
    }

    private boolean isWanted(ByteBuffer in, int name, int descriptor) {
        return wanted.contains(ConstantOffsets.text(in, name) + ConstantOffsets.text(in, descriptor));
    }
}
