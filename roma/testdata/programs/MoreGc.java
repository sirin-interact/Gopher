// Reference kinds and cleanup: soft, weak and phantom references with their
// queues, a Cleaner, fixed work in six threads with per-thread checksums,
// big arrays in a loop, an allocation that runs out of memory, and a hundred
// thousand interns. Finalizers are not used anywhere.
import java.lang.ref.Cleaner;
import java.lang.ref.PhantomReference;
import java.lang.ref.Reference;
import java.lang.ref.ReferenceQueue;
import java.lang.ref.SoftReference;
import java.lang.ref.WeakReference;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;

public class MoreGc {
    static final int THREADS = 6;
    static final int ROUNDS = 4;
    static final int CHUNKS = 250;
    static final int BIG = 20 * 1024 * 1024;
    static final int BIG_ROUNDS = 15;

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

    // Holds the events of one Cleaner registration and reports its own close.
    static class MoreGcResource implements AutoCloseable {
        final List<String> events;
        final String name;
        boolean closed;

        MoreGcResource(List<String> events, String name) {
            this.events = events;
            this.name = name;
        }

        public void close() {
            closed = true;
            events.add("closed:" + name);
        }
    }

    static void references() throws InterruptedException {
        ReferenceQueue<byte[]> softQueue = new ReferenceQueue<>();
        ReferenceQueue<byte[]> weakQueue = new ReferenceQueue<>();
        ReferenceQueue<byte[]> phantomQueue = new ReferenceQueue<>();
        byte[] referent = new byte[64];
        SoftReference<byte[]> soft = new SoftReference<>(referent, softQueue);
        WeakReference<byte[]> weak = new WeakReference<>(referent, weakQueue);
        PhantomReference<byte[]> phantom = new PhantomReference<>(referent, phantomQueue);
        bl("ref.softBefore", soft.get() != null);
        bl("ref.weakBefore", weak.get() != null);
        bl("ref.phantomGetIsNull", phantom.get() == null);
        bl("ref.queuesEmpty", softQueue.poll() == null && weakQueue.poll() == null && phantomQueue.poll() == null);
        Reference.reachabilityFence(referent);
        soft.clear();
        weak.clear();
        phantom.clear();
        System.gc();
        Reference<?> fromSoft = softQueue.remove(1000);
        Reference<?> fromWeak = weakQueue.remove(1000);
        Reference<?> fromPhantom = phantomQueue.remove(1000);
        bl("ref.softQueued", fromSoft == soft);
        bl("ref.weakQueued", fromWeak == weak);
        bl("ref.phantomQueued", fromPhantom == phantom);
        bl("ref.softGone", soft.get() == null);
        bl("ref.weakGone", weak.get() == null);
        bl("ref.phantomStillNull", phantom.get() == null);
        bl("ref.queuesDrained", softQueue.poll() == null && weakQueue.poll() == null && phantomQueue.poll() == null);
        // A cleared reference with no referent at all still gets enqueued.
        ReferenceQueue<Object> emptyQueue = new ReferenceQueue<>();
        PhantomReference<Object> gone = new PhantomReference<>(new Object(), emptyQueue);
        System.gc();
        bl("ref.unheldQueued", emptyQueue.remove(1000) == gone);
    }

    static void cleaner() {
        Cleaner cleaner = Cleaner.create();
        List<String> events = Collections.synchronizedList(new ArrayList<String>());
        MoreGcResource alpha = new MoreGcResource(events, "alpha");
        Cleaner.Cleanable cleanable = cleaner.register(alpha, () -> events.add("cleaned:" + alpha.name));
        cleanable.clean();
        str("cleaner.afterFirst", events.toString());
        cleanable.clean(); // the second call has nothing left to do
        str("cleaner.afterSecond", events.toString());
        MoreGcResource beta = new MoreGcResource(events, "beta");
        Cleaner.Cleanable removed = cleaner.register(beta, () -> events.add("cleaned:" + beta.name));
        removed.clean();
        str("cleaner.afterBeta", events.toString());
        try (MoreGcResource gamma = new MoreGcResource(events, "gamma")) {
            str("cleaner.whileOpen", events.toString());
            bl("cleaner.gammaOpen", !gamma.closed);
        }
        str("cleaner.afterClose", events.toString());
        Cleaner.Cleanable nullCheck = cleaner.register(new MoreGcResource(events, "delta"), () -> events.add("cleaned:delta"));
        nullCheck.clean();
        nullCheck.clean();
        str("cleaner.final", events.toString());
    }

    static void threads() throws InterruptedException {
        long[] results = new long[THREADS * ROUNDS];
        Thread[] workers = new Thread[THREADS];
        for (int t = 0; t < THREADS; t++) {
            final int id = t;
            workers[t] = new Thread(() -> {
                for (int round = 0; round < ROUNDS; round++) {
                    long h = 0;
                    for (int chunk = 0; chunk < CHUNKS; chunk++) {
                        byte[] block = new byte[8192];
                        for (int i = 0; i < block.length; i++) {
                            block[i] = (byte) (i * 31 + id * 7 + round * 3 + chunk);
                        }
                        for (int i = 0; i < block.length; i += 97) {
                            h = h * 131 + (block[i] & 0xFFL);
                        }
                    }
                    results[id * ROUNDS + round] = h;
                }
            });
        }
        for (Thread w : workers) w.start();
        for (Thread w : workers) w.join();
        long total = 0;
        for (int i = 0; i < results.length; i++) {
            ii("threads.sum" + i, results[i]);
            total += results[i];
        }
        ii("threads.total", total);
    }

    static void bigArrays() {
        for (int round = 0; round < BIG_ROUNDS; round++) {
            byte[] a = new byte[BIG];
            a[0] = (byte) round;
            a[BIG / 2] = (byte) (round + 1);
            a[BIG - 1] = (byte) (round + 2);
            long head = 0;
            long tail = 0;
            for (int i = 0; i < BIG / 2; i += 4096) {
                head = head * 31 + a[i];
            }
            for (int i = BIG / 2; i < BIG; i += 4097) {
                tail = tail * 31 + a[i];
            }
            ii("big.head" + round, head);
            ii("big.tail" + round, tail);
            a = null;
        }
    }

    static void outOfMemory() {
        try {
            byte[] huge = new byte[Integer.MAX_VALUE];
            ii("oom.huge", huge.length);
        } catch (OutOfMemoryError e) {
            err("oom.huge", e);
        }
        try {
            int[] half = new int[Integer.MAX_VALUE / 2];
            ii("oom.half", half.length);
        } catch (OutOfMemoryError e) {
            err("oom.half", e);
        }
        long[] after = new long[1000]; // the heap still works afterwards
        for (int i = 0; i < after.length; i++) after[i] = i * 3L;
        ii("oom.recovered", after[999]);
    }

    static void interning() {
        long hashSum = 0;
        long sameCount = 0;
        for (int i = 0; i < 100000; i++) {
            String built = "k" + i;
            String other = new StringBuilder("k").append(i).toString();
            String a = built.intern();
            String b = other.intern();
            hashSum += a.hashCode() * 31 + b.hashCode();
            if (a == b) sameCount++;
        }
        ii("interning.hashSum", hashSum);
        ii("interning.sameCount", sameCount);
        bl("interning.literalIsPooled", "k12345".intern() == "k12345");
        bl("interning.emptyIsPooled", "".intern() == "");
        ii("interning.emptyLen", "".intern().length());
    }

    public static void main(String[] args) throws InterruptedException {
        references();
        cleaner();
        threads();
        bigArrays();
        outOfMemory();
        interning();
    }
}