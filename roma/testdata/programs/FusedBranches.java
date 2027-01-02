import java.util.List;
import java.util.function.Predicate;

/** Comparisons and small methods whose result only decides where the code goes on. */
public class FusedBranches {
    static String floats(float a, float b) {
        StringBuilder s = new StringBuilder();
        if (a < b) s.append("lt ");
        if (a <= b) s.append("le ");
        if (a > b) s.append("gt ");
        if (a >= b) s.append("ge ");
        if (a == b) s.append("eq ");
        if (a != b) s.append("ne ");
        if (!(a < b)) s.append("nlt ");
        if (!(a >= b)) s.append("nge ");
        return s.toString();
    }

    static int doubles(double a, double b) {
        int n = 0;
        if (a < b) n |= 1;
        if (a <= b) n |= 2;
        if (a > b) n |= 4;
        if (a >= b) n |= 8;
        if (a == b) n |= 16;
        if (a != b) n |= 32;
        while (a < b && n < 1000) { n += 64; a += 1; }
        return n;
    }

    static int longs(long a, long b) {
        int n = 0;
        if (a < b) n |= 1;
        if (a <= b) n |= 2;
        if (a > b) n |= 4;
        if (a >= b) n |= 8;
        if (a == b) n |= 16;
        if (a != b) n |= 32;
        if (a == 0) n |= 64;
        if (5L > b) n |= 128;
        return n + Long.compare(a, b);
    }

    interface Shape { boolean round(); default boolean big(int n) { return n > 10; } }
    record Ball(int r) implements Shape { public boolean round() { return true; } }
    record Box(int w) implements Shape { public boolean round() { return false; } @Override public boolean big(int n) { return w * n > 20; } }
    static class Odd implements Shape { int calls; public boolean round() { return ++calls % 3 == 0; } }

    static boolean both(boolean a, boolean b) { return a && b; }
    static boolean inRange(int v, int lo, int hi) { return v >= lo && v < hi; }
    static boolean failing(int v) { if (v == 777) throw new IllegalStateException("777"); return v % 2 == 0; }
    static synchronized boolean locked(int v) { return v % 5 == 0; }
    static boolean contains(List<?> l, Object o) { for (Object x : l) { if (x.equals(o)) return true; } return false; }
    static int count(List<Integer> l, Predicate<Integer> p) { int n = 0; for (int v : l) { if (p.test(v)) n++; else n += 100; } return n; }

    static int work(Shape[] l, int i) {
        int n = 0;
        Shape s = l[i % l.length];
        if (s.round()) n += 1; else n += 2;
        if (!s.big(i % 30)) n += 4;
        if (both(s instanceof Ball, i % 2 == 0)) n += 8;
        for (int k = 0; inRange(k, 0, 5); k++) n += k;
        do { n++; } while (inRange(n, 0, 20));
        if (locked(i)) n += 100;
        try {
            if (failing(i)) n += 1000; else n += 2000;
        } catch (IllegalStateException e) {
            n += 5000;
        }
        return n;
    }

    public static void main(String[] args) {
        float[] f = {0f, -0f, 1f, -1f, Float.NaN, Float.POSITIVE_INFINITY, Float.NEGATIVE_INFINITY, Float.MIN_VALUE};
        double[] d = {0, -0.0, 1, 3.5, Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY, 1e-300};
        long[] l = {0, 1, -1, 5, Long.MAX_VALUE, Long.MIN_VALUE, 1L << 32, -(1L << 32)};
        long sum = 0;
        for (int k = 0; k < 500; k++) {
            for (int i = 0; i < 8; i++) {
                for (int j = 0; j < 8; j++) {
                    sum = sum * 31 + floats(f[i], f[j]).hashCode() + 7L * doubles(d[i], d[j]) + 13L * longs(l[i], l[j]);
                }
            }
        }
        System.out.println(sum);
        for (float a : f) System.out.println(a + ": " + floats(a, 1f) + "| " + floats(Float.NaN, a) + "| " + doubles(a, 2) + " " + longs((long) a, 1));
        Shape[] some = {new Ball(1), new Box(3), new Ball(2), new Odd()};
        Shape[] same = {new Ball(1)};
        long n = 0;
        for (int i = 0; i < 20000; i++) n += work(same, i);
        for (int i = 0; i < 20000; i++) n = n * 3 + work(some, i);
        System.out.println(n);
        List<Integer> numbers = List.of(1, 2, 3, 4, 5, 6, 7, 8, 9);
        int c = 0;
        for (int i = 0; i < 5000; i++) {
            if (contains(numbers, i % 12)) c++;
            if (!contains(List.of(), i)) c += 2;
            c += count(numbers, v -> v % 2 == 0) + count(numbers, v -> v > 5) + count(numbers, FusedBranches::failing);
        }
        System.out.println(c);
    }
}
