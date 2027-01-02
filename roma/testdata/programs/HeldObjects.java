import java.util.concurrent.*;

/** Compiled code that is called by a native method or by the VM itself makes far more than fits into memory. All of it is garbage. */
public class HeldObjects {
    static long sum;

    static int make(int rounds, int size) {
        int n = 0;
        for (int i = 0; i < rounds; i++) {
            byte[] a = new byte[size];
            a[size - 1] = (byte) i;
            n += a[size - 1];
        }
        return n;
    }

    static long small(int rounds) {
        long n = 0;
        for (int i = 0; i < rounds; i++) {
            Object[] a = {i, "x" + i, new int[i % 50]};
            n += a.length + ((String) a[1]).length();
        }
        return n;
    }

    static class HeldObjectsInit {
        static final int VALUE = make(600, 1 << 20);
    }

    public static void main(String[] args) throws Exception {
        for (int i = 0; i < 20000; i++) sum += make(3, 16) + small(1);
        System.out.println("warm: " + sum);
        System.out.println("main: " + make(1000, 1 << 20));
        System.out.println("small: " + small(3_000_000));
        int[] result = new int[1];
        Thread t = new Thread(() -> result[0] = make(1000, 1 << 20));
        t.start();
        t.join();
        System.out.println("thread: " + result[0]);
        System.out.println("initialiser: " + HeldObjectsInit.VALUE);
        System.out.println("reflection: " + HeldObjects.class.getDeclaredMethod("make", int.class, int.class).invoke(null, 1000, 1 << 20));
        try (ExecutorService pool = Executors.newFixedThreadPool(2)) {
            Future<Integer> a = pool.submit(() -> make(700, 1 << 20)), b = pool.submit(() -> make(701, 1 << 20));
            System.out.println("pool: " + a.get() + " " + b.get());
        }
        ThreadLocal<byte[]> local = ThreadLocal.withInitial(() -> new byte[make(300, 1 << 20) & 0xff]);
        System.out.println("local: " + local.get().length);
    }
}
