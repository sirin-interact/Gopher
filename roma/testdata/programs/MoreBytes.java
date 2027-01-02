// Byte buffers and memory segments: heap and direct buffers, absolute and
// relative access, byte orders, exceptions in the middle of a sequence,
// segments over arrays and over native memory, layouts, and arenas that are
// closed while segments from them are still in use.
import java.lang.foreign.Arena;
import java.lang.foreign.GroupLayout;
import java.lang.foreign.MemoryLayout;
import java.lang.foreign.MemorySegment;
import java.lang.foreign.SequenceLayout;
import java.lang.foreign.ValueLayout;
import java.nio.BufferOverflowException;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.CharBuffer;
import java.nio.InvalidMarkException;
import java.nio.ReadOnlyBufferException;
import java.util.Arrays;
import java.util.Locale;

public class MoreBytes {
    static void ii(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void bl(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void str(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    static void hex(String label, long value, int digits) {
        System.out.println(label + ": " + String.format(Locale.ROOT, "%0" + digits + "x", value));
    }

    static long pack(byte[] b) {
        long v = 0;
        for (int i = 0; i < b.length; i++) v = v * 256 + (b[i] & 0xFFL);
        return v;
    }

    static void heapWrap() {
        byte[] base = new byte[24];
        for (int i = 0; i < base.length; i++) base[i] = (byte) (i * 5 - 7);
        ByteBuffer b = ByteBuffer.wrap(base);
        bl("wrap.hasArray", b.hasArray());
        ii("wrap.arrayOffset", b.arrayOffset());
        ii("wrap.position", b.position());
        ii("wrap.limit", b.limit());
        ii("wrap.capacity", b.capacity());
        ii("wrap.remaining", b.remaining());
        b.position(3);
        ii("wrap.getAfterSeek", b.get());
        b.mark();
        b.position(8);
        ii("wrap.get8", b.get());
        b.reset();
        ii("wrap.positionAfterReset", b.position());
        b.position(10);
        b.limit(14);
        ii("wrap.remainingSet", b.remaining());
        ByteBuffer slice = b.slice();
        ii("slice.capacity", slice.capacity());
        slice.put((byte) 77);
        ii("sliceWritesBase", base[10]);
        ByteBuffer dup = b.duplicate();
        dup.limit(dup.capacity());
        dup.position(0);
        dup.get(base);
        ii("dupCopiesBack", base[3]);
        ByteBuffer part = ByteBuffer.wrap(base, 3, 10);
        ii("part.position", part.position());
        ii("part.limit", part.limit());
        ii("part.capacity", part.capacity());
        ii("part.arrayOffset", part.arrayOffset());
        part.position(4);
        ii("part.get", part.get());
        ii("partWritesBase", base[7]);
        ByteBuffer ro = b.asReadOnlyBuffer();
        bl("ro.isReadOnly", ro.isReadOnly());
        try {
            ro.put(0, (byte) 1);
            ii("ro.put", -1);
        } catch (ReadOnlyBufferException e) {
            err("ro.put", e);
        }
        CharBuffer view = b.asCharBuffer();
        view.put(0, 'A'); // two bytes, little bit of overlap with ints below
        hex("view.packed", pack(new byte[] {b.get(0), b.get(1), b.get(2), b.get(3)}), 8);
        try {
            b.asShortBuffer().put(2, (short) -5);
            ii("view.shortBack", b.getShort(2));
        } catch (RuntimeException e) {
            err("view.shortPut", e);
        }
    }

    static void positions() {
        ByteBuffer f = ByteBuffer.allocate(8);
        f.put((byte) 1);
        f.put((byte) 2);
        f.flip();
        ii("flip.position", f.position());
        ii("flip.limit", f.limit());
        ii("flip.remaining", f.remaining());
        f.rewind();
        ii("rewind.position", f.position());
        ii("rewind.limit", f.limit());
        f.position(2);
        f.clear();
        ii("clear.position", f.position());
        ii("clear.limit", f.capacity());
        ByteBuffer c = ByteBuffer.allocate(8);
        c.put((byte) 9);
        c.put((byte) 8);
        c.position(4);
        c.compact();
        ii("compact.position", c.position());
        ii("compact.firstKept", c.get(0));
        ii("compact.secondKept", c.get(1));
        ii("compact.thirdZero", c.get(2));
        ByteBuffer m = ByteBuffer.allocate(4);
        try {
            m.reset();
            ii("nomark.reset", -1);
        } catch (InvalidMarkException e) {
            err("nomark.reset", e);
        }
        m.position(2);
        m.mark();
        m.position(4);
        m.reset();
        ii("mark.resetBack", m.position());
        m.limit(3);
        try {
            m.get(3);
            ii("underflow.get", -1);
        } catch (RuntimeException e) {
            err("underflow.get", e);
        }
        try {
            m.put((byte) 1);
            m.put((byte) 2);
            ii("overflow.put", -1);
        } catch (BufferOverflowException e) {
            err("overflow.put", e);
        }
        ByteBuffer e2 = ByteBuffer.allocate(1);
        try {
            e2.put((byte) 0);
            e2.put((byte) 0);
            ii("full.put", -1);
        } catch (BufferOverflowException e) {
            err("full.put", e);
        }
        try {
            ByteBuffer.allocate(2).position(9);
            ii("big.position", -1);
        } catch (RuntimeException e) {
            err("big.position", e);
        }
    }

    static void orders() {
        byte[] four = new byte[8];
        ByteBuffer bo = ByteBuffer.wrap(four);
        bo.order(ByteOrder.BIG_ENDIAN);
        bo.putInt(0, 0x11223344);
        bo.order(ByteOrder.LITTLE_ENDIAN);
        bo.putInt(4, 0x11223344);
        hex("orders.packed", pack(four), 16);
        bl("orders.defaultBig", bo.order() == ByteOrder.BIG_ENDIAN);
        bo.order(ByteOrder.LITTLE_ENDIAN);
        bo.putInt(0, 0x55667788);
        ii("orders.littleFirst", four[0]);
        hex("orders.littlePacked", pack(four), 16);
        ByteBuffer f = ByteBuffer.allocate(48);
        float[] floats = {-0.0f, 0.0f, Float.NaN, Float.MAX_VALUE, Float.MIN_VALUE, Float.MIN_NORMAL};
        for (int i = 0; i < floats.length; i++) {
            f.putFloat(i * 8, floats[i]);
            float back = f.getFloat(i * 8);
            hex("floats." + i, Float.floatToRawIntBits(back), 8);
        }
        double[] doubles = {-0.0, Double.NaN, Double.POSITIVE_INFINITY, Double.MIN_VALUE, 1.0 / 3.0, Double.MIN_NORMAL};
        for (int i = 0; i < doubles.length; i++) {
            f.putDouble(i * 8, doubles[i]);
            double back = f.getDouble(i * 8);
            hex("doubles." + i, Double.doubleToLongBits(back), 16);
        }
        bl("floats.negZeroBits", Float.floatToRawIntBits(f.getFloat(0)) == 0x80000000);
        bl("doubles.negZeroBits", Double.doubleToLongBits(f.getDouble(8)) == Long.MIN_VALUE);
    }

    static void charBuffers() {
        String s = "Aa\u00e9\u4e2d\ud83d\ude00";
        char[] chars = s.toCharArray();
        CharBuffer cb = CharBuffer.wrap(chars);
        ii("char.length", chars.length);
        ii("char.position", cb.position());
        ii("char.limit", cb.limit());
        ii("char.charAt2", (int) cb.charAt(2));
        int first = cb.get(4);
        int second = cb.get(5);
        ii("char.surrogateHi", Character.isHighSurrogate((char) first) ? 1 : 0);
        ii("char.surrogatePairCodePoint", Character.toCodePoint((char) first, (char) second));
        cb.position(1);
        cb.limit(3);
        CharSequence sub = cb.subSequence(0, 2);
        ii("sub.length", sub.toString().length());
        ii("sub.first", (int) sub.toString().charAt(0));
        cb.position(2);
        cb.compact();
        ii("char.compactPosition", cb.position());
        ii("char.compactKept", (int) cb.get(2));
        ii("char.compactZero", (int) cb.get(0));
        CharBuffer heap = CharBuffer.allocate(4);
        CharBuffer direct = ByteBuffer.allocateDirect(8).asCharBuffer();
        str("char.heapClass", heap.getClass().getSimpleName());
        str("char.directClass", direct.getClass().getSimpleName());
        CharBuffer ro = cb.asReadOnlyBuffer();
        try {
            ro.put((char) 1);
            ii("char.roPut", -1);
        } catch (ReadOnlyBufferException e) {
            err("char.roPut", e);
        }
        CharBuffer full = CharBuffer.wrap(new char[2]);
        full.put('a');
        full.put('b');
        try {
            full.put('c');
            ii("char.fullPut", -1);
        } catch (BufferOverflowException e) {
            err("char.fullPut", e);
        }
        CharBuffer x = CharBuffer.wrap(new char[] {'b', 'a'});
        CharBuffer y = CharBuffer.wrap(new char[] {'a', 'b'});
        ii("char.compare", x.compareTo(y));
        CharBuffer z = CharBuffer.wrap(new char[] {'b'});
        ii("char.comparePrefix", x.compareTo(z));
        CharBuffer shared = CharBuffer.wrap(chars);
        shared.position(2);
        CharBuffer sh = shared.slice();
        sh.put((char) 0x4242);
        ii("char.sliceWritesBase", chars[2]);
    }

    static void segmentArrays() {
        int[] ia = {1, 2, 3, Integer.MAX_VALUE};
        MemorySegment si = MemorySegment.ofArray(ia);
        ii("segInt.size", si.byteSize());
        ii("segInt.get0", si.get(ValueLayout.JAVA_INT, 0));
        ii("segInt.get3", si.get(ValueLayout.JAVA_INT, 12));
        si.set(ValueLayout.JAVA_INT, 8, -5); // byte offset, element is 4 bytes
        ii("segInt.written", ia[2]);
        bl("segInt.equalsOther", si.equals(MemorySegment.ofArray(ia)));
        long[] la = {Long.MIN_VALUE, 0, 1};
        MemorySegment sl = MemorySegment.ofArray(la);
        sl.set(ValueLayout.JAVA_LONG, 8, -1);
        ii("segLong.written", la[1]);
        short[] sa = {(short) -3, Short.MAX_VALUE};
        MemorySegment ss = MemorySegment.ofArray(sa);
        ss.set(ValueLayout.JAVA_SHORT, 0, (short) 7);
        ii("segShort.written", sa[0]);
        char[] ca = {'x', '\u00e9'};
        MemorySegment sc = MemorySegment.ofArray(ca);
        sc.set(ValueLayout.JAVA_CHAR, 2, 'z');
        ii("segChar.written", ca[1]);
        double[] da = {-0.0, 1.5};
        MemorySegment sd = MemorySegment.ofArray(da);
        sd.set(ValueLayout.JAVA_DOUBLE, 0, -1.25);
        hex("segDouble.writtenBits", Double.doubleToRawLongBits(da[0]), 16);
        float[] fa = {1.5f, 0.0f};
        MemorySegment sf = MemorySegment.ofArray(fa);
        sf.set(ValueLayout.JAVA_FLOAT, 4, -2.5f);
        hex("segFloat.writtenBits", Float.floatToIntBits(fa[1]), 8);
        byte[] raw = new byte[12];
        for (int i = 0; i < raw.length; i++) raw[i] = (byte) (i * 3);
        MemorySegment sra = MemorySegment.ofArray(raw);
        ii("segPart.size", sra.byteSize());
        ii("segPart.get", sra.get(ValueLayout.JAVA_BYTE, 2));
        sra.set(ValueLayout.JAVA_BYTE, 2, (byte) 99);
        ii("segPartWritesRaw", raw[2]);
        MemorySegment viaBuffer = MemorySegment.ofBuffer(ByteBuffer.wrap(raw, 4, 6));
        ii("segViaBuffer.get", viaBuffer.get(ValueLayout.JAVA_BYTE, 0));
        viaBuffer.set(ValueLayout.JAVA_BYTE, 0, (byte) 88);
        ii("segViaBufferWritesRaw", raw[4]);
        MemorySegment wrapped = MemorySegment.ofArray(raw);
        ByteBuffer view = wrapped.asByteBuffer();
        view.put(5, (byte) 42);
        ii("segViaViewWritesRaw", raw[5]);
        java.nio.IntBuffer ib = ByteBuffer.wrap(raw, 0, 8).asIntBuffer();
        ib.put(0, 0x01020304);
        hex("segIntViewBytes", pack(new byte[] {raw[0], raw[1], raw[2], raw[3]}), 8);
    }

    static void nativeMemory() {
        try (Arena arena = Arena.ofConfined()) {
            MemorySegment seg = arena.allocate(64, 8);
            ii("seg.byteSize", seg.byteSize());
            bl("seg.equalsSelf", seg.equals(seg.reinterpret(64)));
            seg.set(ValueLayout.JAVA_SHORT, 0, (short) -3);
            seg.set(ValueLayout.JAVA_SHORT, 2, Short.MAX_VALUE);
            seg.set(ValueLayout.JAVA_INT, 8, 0x5eed);
            seg.set(ValueLayout.JAVA_LONG, 16, Long.MIN_VALUE);
            seg.set(ValueLayout.JAVA_FLOAT, 24, Float.intBitsToFloat(0x7f800001));
            seg.set(ValueLayout.JAVA_DOUBLE, 32, -0.0);
            seg.set(ValueLayout.JAVA_CHAR, 40, 'x');
            seg.set(ValueLayout.JAVA_BOOLEAN, 42, true);
            ii("seg.short0", seg.get(ValueLayout.JAVA_SHORT, 0));
            ii("seg.short2", seg.get(ValueLayout.JAVA_SHORT, 2));
            hex("seg.int8", seg.get(ValueLayout.JAVA_INT, 8) & 0xFFFFFFFFL, 8);
            ii("seg.long16", seg.get(ValueLayout.JAVA_LONG, 16));
            hex("seg.float24", Float.floatToRawIntBits(seg.get(ValueLayout.JAVA_FLOAT, 24)), 8);
            hex("seg.double32", Double.doubleToLongBits(seg.get(ValueLayout.JAVA_DOUBLE, 32)), 16);
            ii("seg.char40", seg.get(ValueLayout.JAVA_CHAR, 40));
            ii("seg.bool42", seg.get(ValueLayout.JAVA_BOOLEAN, 42) ? 1 : 0);
            MemorySegment two = arena.allocate(4);
            two.set(ValueLayout.JAVA_SHORT, 0, (short) 0x1122);
            hex("seg.bigEndianByte", two.get(ValueLayout.JAVA_BYTE, 0) & 0xFF, 2);
            hex("seg.littleEndianByte", two.get(ValueLayout.JAVA_BYTE.withOrder(ByteOrder.LITTLE_ENDIAN), 0) & 0xFF, 2);
            MemorySegment words = arena.allocate(4);
            words.set(ValueLayout.JAVA_INT, 0, 0x11223344);
            hex("seg.wordByte0", words.get(ValueLayout.JAVA_BYTE, 0) & 0xFF, 2);
            hex("seg.wordByte3", words.get(ValueLayout.JAVA_BYTE, 3) & 0xFF, 2);
            MemorySegment nullSeg = arena.allocate(8, 1);
            nullSeg.set(ValueLayout.JAVA_LONG, 0, 0);
            ii("seg.nullReadBack", nullSeg.get(ValueLayout.JAVA_LONG, 0));
            ii("seg.nullByteSize", MemorySegment.NULL.byteSize());
            bl("seg.nullNotEqual", !MemorySegment.NULL.equals(seg));
        }
    }

    static void layouts() {
        try (Arena arena = Arena.ofConfined()) {
            SequenceLayout seq = MemoryLayout.sequenceLayout(4, ValueLayout.JAVA_INT);
            ii("seq.byteSize", seq.byteSize());
            ii("seq.elementCount", seq.elementCount());
            ii("seq.elementStride", seq.elementLayout().byteSize());
            MemorySegment arr = arena.allocate(seq.byteSize(), 1);
            long sum = 0;
            for (int i = 0; i < 4; i++) {
                arr.set(ValueLayout.JAVA_INT, i * 4, i * 7);
                sum += arr.get(ValueLayout.JAVA_INT, i * 4);
            }
            ii("seq.sum", sum);
            MemoryLayout group = MemoryLayout.structLayout(ValueLayout.JAVA_INT, ValueLayout.JAVA_BYTE);
            ii("group.byteSize", group.byteSize());
            ii("group.byteAlignment", group.byteAlignment());
            MemorySegment g = arena.allocate(group.byteSize(), 1);
            g.set(ValueLayout.JAVA_INT, 0, 0x01020304);
            g.set(ValueLayout.JAVA_BYTE, 4, (byte) -1);
            ii("group.readByte", g.get(ValueLayout.JAVA_BYTE, 4));
            hex("group.readInt", g.get(ValueLayout.JAVA_INT, 0) & 0xFFFFFFFFL, 8);
            MemoryLayout st = MemoryLayout.structLayout(ValueLayout.JAVA_INT);
            ii("struct.byteSize", st.byteSize());
            ii("struct.byteAlignment", st.byteAlignment());
            MemoryLayout un = MemoryLayout.unionLayout(ValueLayout.JAVA_LONG, ValueLayout.JAVA_FLOAT);
            ii("union.byteSize", un.byteSize());
            ii("union.members", ((GroupLayout) un).memberLayouts().size());
            MemorySegment u = arena.allocate(un.byteSize(), 1);
            u.set(ValueLayout.JAVA_LONG, 0, 0x0102030405060708L);
            hex("union.floatView", Float.floatToRawIntBits(u.get(ValueLayout.JAVA_FLOAT, 0)), 8);
            MemoryLayout pad = MemoryLayout.paddingLayout(7);
            ii("pad.byteSize", pad.byteSize());
            ii("pad.byteAlignment", pad.byteAlignment());
            MemorySegment aligned = arena.allocate(3, 8);
            bl("aligned.size8", aligned.byteSize() >= 3);
            MemorySegment re = arr.reinterpret(64);
            ii("re.interpretSize", re.byteSize());
            ii("re.firstElement", re.get(ValueLayout.JAVA_INT, 0));
            MemorySegment span = arr.asSlice(0, 8);
            ii("span.size", span.byteSize());
            MemorySegment ints = arr.asSlice(0, 16);
            ii("elements.size", ints.byteSize());
            ints.set(ValueLayout.JAVA_INT, 0, 55);
            ii("spanWritesArr", arr.get(ValueLayout.JAVA_INT, 0));
            arr.fill((byte) 7);
            ii("fill.first", arr.get(ValueLayout.JAVA_BYTE, 0));
            byte[] src = new byte[100];
            for (int i = 0; i < src.length; i++) src[i] = (byte) (i ^ 0x5a);
            MemorySegment dst = arena.allocate(200, 1);
            MemorySegment.copy(src, 0, dst, ValueLayout.JAVA_BYTE, 1, 50);
            byte[] out = new byte[50];
            MemorySegment.copy(dst, ValueLayout.JAVA_BYTE, 1, out, 0, 50);
            bl("copy.roundTrip", Arrays.equals(src, 0, 50, out, 0, 50));
            MemorySegment other = arena.allocate(200, 1);
            MemorySegment.copy(dst, 1, other, 0, 60);
            hex("copy.rawChecksum", pack(other.reinterpret(8).toArray(ValueLayout.JAVA_BYTE)), 16);
            ii("copy.mismatchSelf", dst.mismatch(dst.reinterpret(200)));
            MemorySegment zero = arena.allocate(0, 1);
            ii("zero.size", zero.byteSize());
            bl("zero.empty", zero.byteSize() == 0);
        }
    }

    static void arenas() {
        Arena a = Arena.ofConfined();
        MemorySegment s = a.allocate(16);
        a.close();
        try {
            s.get(ValueLayout.JAVA_INT, 0);
            ii("closed.read", -1);
        } catch (RuntimeException e) {
            err("closed.read", e);
        }
        try {
            a.allocate(8);
            ii("closed.allocate", -1);
        } catch (RuntimeException e) {
            err("closed.allocate", e);
        }
        try {
            a.close();
            ii("closed.doubleClose", 0);
        } catch (RuntimeException e) {
            err("closed.doubleClose", e);
        }
        Arena sh = Arena.ofShared();
        MemorySegment shared = sh.allocate(32);
        shared.set(ValueLayout.JAVA_INT, 0, 12);
        sh.close();
        try (Arena again = Arena.ofShared()) {
            MemorySegment m2 = again.allocate(32);
            m2.set(ValueLayout.JAVA_INT, 0, 34);
            ii("shared.value", m2.get(ValueLayout.JAVA_INT, 0));
        } catch (RuntimeException e) {
            err("shared.value", e);
        }
        Arena auto = Arena.ofAuto();
        MemorySegment big = auto.allocate(1024);
        big.set(ValueLayout.JAVA_LONG, 0, 5);
        ii("auto.value", big.get(ValueLayout.JAVA_LONG, 0));
        try {
            auto.close();
            ii("auto.closed", 0);
        } catch (RuntimeException e) {
            err("auto.close", e);
        }
        try (Arena confined = Arena.ofConfined()) {
            MemorySegment m = confined.allocate(64, 8);
            m.set(ValueLayout.JAVA_INT, 8, 99);
            try (Arena inner = Arena.ofConfined()) {
                MemorySegment in = inner.allocate(8);
                in.set(ValueLayout.JAVA_INT, 0, 7);
                ii("nested.value", in.get(ValueLayout.JAVA_INT, 0));
            }
            ii("nested.closed", 0);
            ii("outer.value", m.get(ValueLayout.JAVA_INT, 8));
        }
    }

    public static void main(String[] args) {
        heapWrap();
        positions();
        orders();
        charBuffers();
        segmentArrays();
        nativeMemory();
        layouts();
        arenas();
    }
}