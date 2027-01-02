/** Loops that wait for other threads, or calculate for long, while the VM has much to do for itself. */
public class StopTheWorld {
    static volatile boolean go;
    static int x;
    static long sink;

    static void await() {
        while (!go) Thread.onSpinWait();
    }

    static long work(int n) {
        long s = 0;
        for (int i = 0; i < n; i++) s += i ^ (s >>> 3);
        return s;
    }

    static Thread background(Runnable r) {
        Thread t = new Thread(r);
        t.setDaemon(true);
        t.start();
        return t;
    }

    public static void main(String[] args) throws Exception {
        go = true;
        for (int i = 0; i < 20000; i++) {
            await();
            sink += work(100);
        }
        background(() -> { while (true) sink += work(2_000_000_000); });
        for (int k = 0; k < 2; k++) {
            background(() -> {
                for (;;) {
                    background(() -> x++);
                    try {
                        Thread.sleep(1);
                    } catch (InterruptedException e) {
                        return;
                    }
                }
            });
        }
        for (int i = 0; i < 400; i++) {
            go = false;
            Thread t = background(StopTheWorld::await);
            Thread.sleep(2);
            go = true;
            t.join();
            if (i % 50 == 0) {
                System.gc();
                System.out.println("round: " + i);
            }
        }
        System.out.println("end: " + (sink != 0));
    }
}
