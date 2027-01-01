import java.util.*;

/** Small programs that are typical for what plugins do. Prints nanoseconds for each round of each, the best of some tries. */
public class Bench {
    interface Shape { double area(); }
    record Square(double a) implements Shape { public double area() { return a * a; } }
    record Circle(double r) implements Shape { public double area() { return 3.14159 * r * r; } }
    record Box(double a, double b) implements Shape { public double area() { return a * b; } }

    static int fib(int n) { return n < 2 ? n : fib(n - 1) + fib(n - 2); }
    static long sink;

    static void loop(int n) { int s = 0; for (int i = 0; i < n; i++) s = s * 31 + i; sink += s; }
    static int[] ints = new int[4096];
    static void array(int n) { int s = 0; for (int k = 0; k < n; k++) s += ints[k & 4095] ^ k; sink += s; }
    static void floats(int n) { double x = 0.5; for (int i = 0; i < n; i++) x = x * 1.0000001 + Math.sqrt(x) * 1e-9; sink += (long) x; }
    static Map<Integer, Integer> map = new HashMap<>();
    static void hash(int n) { int s = 0; for (int i = 0; i < n; i++) s += map.get(i & 1023); sink += s; }
    static Shape[] shapes = new Shape[300];
    static void virtual(int n) { double s = 0; for (int i = 0; i < n; i++) s += shapes[i % 300].area(); sink += (long) s; }
    static void strings(int n) { int s = 0; for (int i = 0; i < n; i++) s += ("player" + i + ":" + (i * 7)).hashCode(); sink += s; }
    static void allocate(int n) { Object[] o = new Object[64]; for (int i = 0; i < n; i++) o[i & 63] = new Square(i); sink += o.length; }
    static void sort(int n) { Random r = new Random(1); Integer[] a = new Integer[n]; for (int i = 0; i < n; i++) a[i] = r.nextInt(); Arrays.sort(a, Comparator.reverseOrder()); sink += a[0]; }
    static void streams(int n) { sink += java.util.stream.IntStream.range(0, n).filter(i -> i % 3 == 0).mapToObj(Integer::toString).mapToInt(String::length).sum(); }
    static void builder(int n) { StringBuilder b = new StringBuilder(); for (int i = 0; i < n; i++) b.append((char) ('a' + i % 26)); sink += b.length(); }
    static void calls(int n) { sink += fib(n); }

    interface Work { void run(int n); }
    static void time(String name, Work w, int n, double rounds) {
        long best = Long.MAX_VALUE, end = System.nanoTime() + 1_500_000_000L;
        do {
            long t = System.nanoTime();
            w.run(n);
            best = Math.min(best, System.nanoTime() - t);
        } while (System.nanoTime() < end);
        System.out.println(String.format(Locale.ROOT, "%-9s %9.2f", name, best / rounds));
    }

    public static void main(String[] args) {
        for (int i = 0; i < 1024; i++) map.put(i, i * 3);
        for (int i = 0; i < shapes.length; i++) shapes[i] = i % 3 == 0 ? new Square(i) : i % 3 == 1 ? new Circle(i) : new Box(i, 2);
        int n = 200_000;
        time("loop", Bench::loop, n, n);
        time("array", Bench::array, n, n);
        time("floats", Bench::floats, n, n);
        time("calls", Bench::calls, 20, 21891);
        time("virtual", Bench::virtual, n, n);
        time("hash", Bench::hash, n, n);
        time("allocate", Bench::allocate, n, n);
        time("strings", Bench::strings, 20_000, 20_000);
        time("builder", Bench::builder, n, n);
        time("sort", Bench::sort, 20_000, 20_000);
        time("streams", Bench::streams, 20_000, 20_000);
    }
}
