// Two thousand virtual threads that sleep, take locks and pass values through
// queues. Every printed line is computed by the main thread from indexed
// results, so the output does not depend on scheduling.
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.Callable;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.Semaphore;
import java.util.concurrent.atomic.AtomicReference;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.ArrayBlockingQueue;
import java.util.concurrent.locks.ReentrantLock;

public class Virtual {
    static final int N = 2000;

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

    // Computes the per-thread value that every section agrees on.
    static long valueOf(int id) {
        return ((long) id * 2027L + 11L) % 1000003L;
    }

    public static void main(String[] args) throws Exception {
        long[] results = new long[N];
        boolean[] isVirtual = new boolean[N];
        AtomicReference<String> uncaught = new AtomicReference<>();
        ReentrantLock lock = new ReentrantLock();
        long[] sum = {0};
        long[] xor = {0};
        long[] min = {Long.MAX_VALUE};
        long[] max = {Long.MIN_VALUE};
        int[] guardCount = {0};
        LinkedBlockingQueue<Long> queue = new LinkedBlockingQueue<>();
        ArrayBlockingQueue<Long> bounded = new ArrayBlockingQueue<>(64);
        Semaphore permits = new Semaphore(50);
        Thread[] threads = new Thread[N];
        long[] boundedCount = {0};
        long[] boundedXor = {0};
        // A consumer drains the bounded queue, otherwise the workers could fill
        // all 64 slots and block in put before every permit was released.
        Thread consumer = Thread.ofVirtual().start(() -> {
            long seen = 0;
            try {
                while (seen < N) {
                    Long value = bounded.take();
                    boundedCount[0]++;
                    boundedXor[0] ^= value;
                    seen++;
                }
            } catch (InterruptedException e) {
                boundedCount[0] = -1;
            }
        });
        Thread.Builder builder = Thread.ofVirtual()
                .name("virtual-worker-", 0)
                .uncaughtExceptionHandler((t, e) ->
                        uncaught.compareAndSet(null, e.getClass().getName() + " " + e.getMessage()));
        for (int id = 0; id < N; id++) {
            final int index = id;
            threads[id] = builder.start(() -> {
                try {
                    long v = valueOf(index);
                    isVirtual[index] = Thread.currentThread().isVirtual();
                    try {
                        Thread.sleep(1);
                    } catch (InterruptedException e) {
                        isVirtual[index] = false;
                    }
                    lock.lock();
                    try {
                        sum[0] += v;
                        xor[0] ^= v;
                        min[0] = Math.min(min[0], v);
                        max[0] = Math.max(max[0], v);
                        guardCount[0]++;
                    } finally {
                        lock.unlock();
                    }
                    long result = v * v % 999983L;
                    results[index] = result;
                    queue.put(result);
                    permits.acquire();
                    try {
                        bounded.put(result);
                    } finally {
                        permits.release();
                    }
                    if (index == N - 1) {
                        throw new IllegalStateException("boom " + index);
                    }
                } catch (InterruptedException e) {
                    results[index] = -1;
                }
            });
        }
        for (Thread t : threads) {
            t.join();
        }
        consumer.join();
        ii("virtual.threadCount", N);
        int virtualCount = 0;
        for (boolean v : isVirtual) {
            if (v) {
                virtualCount++;
            }
        }
        ii("virtual.isVirtualCount", virtualCount);
        bl("virtual.threadsAreVirtual", virtualCount == N);
        ii("virtual.guardCount", guardCount[0]);
        bl("virtual.guardCountExact", guardCount[0] == N);
        ii("virtual.sum", sum[0]);
        long expectedSum = 0;
        long expectedXor = 0;
        long expectedMin = Long.MAX_VALUE;
        long expectedMax = Long.MIN_VALUE;
        for (int id = 0; id < N; id++) {
            long v = valueOf(id);
            expectedSum += v;
            expectedXor ^= v;
            expectedMin = Math.min(expectedMin, v);
            expectedMax = Math.max(expectedMax, v);
        }
        ii("virtual.sumExact", sum[0] == expectedSum ? 1 : 0);
        ii("virtual.xor", xor[0]);
        ii("virtual.xorExact", xor[0] == expectedXor ? 1 : 0);
        ii("virtual.min", min[0]);
        ii("virtual.max", max[0]);
        bl("virtual.minExact", min[0] == expectedMin);
        bl("virtual.maxExact", max[0] == expectedMax);

        long queueCount = 0;
        long queueSum = 0;
        long queueXor = 0;
        Long item;
        while ((item = queue.poll()) != null) {
            queueCount++;
            queueSum += item;
            queueXor ^= item;
        }
        ii("virtual.queue.drained", queueCount);
        bl("virtual.queue.sizeAfterDrain", queue.size() == 0);
        long expectedQueueSum = 0;
        for (int id = 0; id < N; id++) {
            expectedQueueSum += results[id];
        }
        ii("virtual.queue.sum", queueSum);
        ii("virtual.queue.sumExact", queueSum == expectedQueueSum ? 1 : 0);
        long expectedQueueXor = 0;
        for (int id = 0; id < N; id++) {
            expectedQueueXor ^= results[id];
        }
        ii("virtual.queue.xor", queueXor);
        ii("virtual.queue.xorExact", queueXor == expectedQueueXor ? 1 : 0);

        ii("virtual.bounded.drained", boundedCount[0]);
        ii("virtual.bounded.xorExact", boundedXor[0] == expectedQueueXor ? 1 : 0);
        bl("virtual.bounded.sizeAfterDrain", bounded.size() == 0);
        ii("virtual.permits.left", permits.availablePermits());

        str("virtual.uncaught", String.valueOf(uncaught.get()));

        for (int k = 0; k < 100; k++) {
            int index = k * 20;
            long expected = valueOf(index) * valueOf(index) % 999983L;
            str("virtual.sample." + index, results[index] == expected
                    ? Long.toString(expected)
                    : "mismatch " + results[index]);
        }
        invokeAllSection();
    }

    // invokeAll keeps the submission order, so these lines are deterministic.
    static void invokeAllSection() throws Exception {
        List<Callable<Long>> tasks = new ArrayList<>(N);
        for (int id = 0; id < N; id++) {
            final int index = id;
            tasks.add(() -> (long) index * 2L + valueOf(index));
        }
        long sum = 0;
        long first = -1;
        long last = -1;
        try (ExecutorService executor = Executors.newVirtualThreadPerTaskExecutor()) {
            List<Future<Long>> futures = executor.invokeAll(tasks);
            for (int i = 0; i < futures.size(); i++) {
                long value = futures.get(i).get();
                if (i == 0) {
                    first = value;
                }
                last = value;
                sum += value;
            }
        }
        ii("virtual.invokeAll.first", first);
        ii("virtual.invokeAll.last", last);
        ii("virtual.invokeAll.sum", sum);
        long expected = 0;
        for (int id = 0; id < N; id++) {
            expected += (long) id * 2L + valueOf(id);
        }
        ii("virtual.invokeAll.sumExact", sum == expected ? 1 : 0);
    }
}