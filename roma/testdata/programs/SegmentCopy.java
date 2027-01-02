import java.lang.foreign.Arena;
import java.lang.foreign.MemorySegment;
import java.lang.foreign.ValueLayout;
import java.lang.reflect.Array;
import java.nio.ByteBuffer;
import java.util.Arrays;

/** Copies of all lengths between arrays and memory, also onto themselves, often enough to be compiled. */
public class SegmentCopy {
    static long sum(byte[] b) {
        long s = 0;
        for (int i = 0; i < b.length; i++) s = s * 31 + b[i];
        return s;
    }

    static int lengths(Object[] l) {
        int n = 0;
        for (Object o : l) n += Array.getLength(o);
        return n;
    }

    public static void main(String[] args) {
        try (Arena arena = Arena.ofConfined()) {
            MemorySegment m = arena.allocate(10000, 8);
            byte[] from = new byte[9000];
            for (int i = 0; i < from.length; i++) from[i] = (byte) (i * 7 + (i >> 8));
            long all = 0;
            for (int round = 0; round < 30; round++) {
                for (int n = 0; n < 300; n++) {
                    int at = (n * 13 + round) % 64;
                    MemorySegment.copy(from, at, m, ValueLayout.JAVA_BYTE, round, n);
                    byte[] to = new byte[n + 3];
                    MemorySegment.copy(m, ValueLayout.JAVA_BYTE, round, to, 1, n);
                    if (!Arrays.equals(from, at, at + n, to, 1, n + 1) || to[0] != 0 || to[n + 1] != 0 || to[n + 2] != 0) System.out.println("wrong " + n + " " + at);
                    all += sum(to);
                }
                for (int n : new int[]{1000, 4095, 4096, 4097, 8000}) {
                    MemorySegment.copy(from, round, m, ValueLayout.JAVA_BYTE, 3, n);
                    byte[] to = new byte[n];
                    MemorySegment.copy(m, ValueLayout.JAVA_BYTE, 3, to, 0, n);
                    all += sum(to);
                }
            }
            System.out.println(all);

            byte[] one = new byte[600]; // onto itself, in both directions
            MemorySegment s = MemorySegment.ofArray(one);
            long both = 0;
            for (int round = 0; round < 3000; round++) {
                for (int i = 0; i < one.length; i++) one[i] = (byte) (i ^ round);
                int n = 1 + round % 250;
                int by = 1 + round % 20;
                MemorySegment.copy(s, 50, s, 50 + by, n);
                both += sum(one);
                MemorySegment.copy(s, 50 + by, s, 50, n);
                both += sum(one);
            }
            System.out.println(both);

            int[] ints = new int[100];
            long total = 0;
            for (int i = 0; i < 20000; i++) {
                m.set(ValueLayout.JAVA_INT, (i & 63) * 4L, i);
                MemorySegment.copy(m, ValueLayout.JAVA_INT, 0, ints, i % 30, 64);
                total += ints[i % 30 + (i & 63)];
            }
            System.out.println(total);
            ByteBuffer b = ByteBuffer.allocateDirect(512);
            byte[] some = new byte[77];
            for (int i = 0; i < 20000; i++) {
                b.clear();
                b.put(from, i % 100, 77).flip();
                b.get(some);
                total += some[i % 77];
            }
            System.out.println(total);
        }
        Object[] arrays = {new int[3], new byte[5], new Object[7], new long[2][9], new String[0]};
        int n = 0;
        for (int i = 0; i < 5000; i++) n += lengths(arrays);
        System.out.println(n);
        for (Object o : new Object[]{"no array", null}) {
            try {
                lengths(new Object[]{o});
            } catch (RuntimeException e) {
                System.out.println(e);
            }
        }
    }
}
