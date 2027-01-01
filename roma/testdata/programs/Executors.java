// Executors: fixed and cached pools, invokeAll, scheduled work, rejected
// tasks, shutdown and a ForkJoinPool recursive sum.
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.Callable;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.ForkJoinPool;
import java.util.concurrent.Future;
import java.util.concurrent.RecursiveTask;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.ScheduledThreadPoolExecutor;
import java.util.concurrent.ThreadPoolExecutor;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicLong;
import java.util.Locale;

public class Executors {
    static final int FIXED_TASKS = 12;
    static final int CACHED_TASKS = 40;
    static final int SUM_LENGTH = 4000;

    static void p(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void pf(String label, long value) {
        System.out.println(String.format(Locale.ROOT, "%s: %d", label, value));
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    static final class ExecutorsSquare implements Callable<Long> {
        final int index;

        ExecutorsSquare(int index) {
            this.index = index;
        }

        @Override
        public Long call() {
            return (long) index * index;
        }
    }

    static final class ExecutorsBoom implements Callable<Long> {
        @Override
        public Long call() {
            throw new IllegalStateException("task boom");
        }
    }

    static final class ExecutorsSum extends RecursiveTask<Long> {
        final long[] values;
        final int from;
        final int to;

        ExecutorsSum(long[] values, int from, int to) {
            this.values = values;
            this.from = from;
            this.to = to;
        }

        @Override
        protected Long compute() {
            if (to - from <= 64) {
                long sum = 0;
                for (int k = from; k < to; k++) {
                    sum += values[k];
                }
                return sum;
            }
            int mid = (from + to) >>> 1;
            ExecutorsSum left = new ExecutorsSum(values, from, mid);
            left.fork();
            long tail = new ExecutorsSum(values, mid, to).compute();
            return tail + left.join();
        }
    }

    public static void main(String[] args) throws Exception {
        fixedPool();
        cachedPool();
        scheduledByCount();
        rejectedTasks();
        forkJoinSum();
    }

    static void fixedPool() throws Exception {
        ExecutorService pool = java.util.concurrent.Executors.newFixedThreadPool(3);
        p("fixed.shutdown.before", pool.isShutdown());
        List<Future<Long>> futures = new ArrayList<>();
        for (int k = 0; k < FIXED_TASKS; k++) {
            futures.add(pool.submit(new ExecutorsSquare(k)));
        }
        for (int k = 0; k < futures.size(); k++) {
            pf("fixed.square." + k, futures.get(k).get());
        }
        p("fixed.all.done", futures.get(0).isDone() && futures.get(11).isDone());

        List<Callable<Long>> constant = new ArrayList<>();
        for (int k = 0; k < 3; k++) {
            constant.add(() -> 42L);
        }
        pf("fixed.invokeAny", pool.invokeAny(constant));
        List<Future<Long>> all = pool.invokeAll(constant);
        pf("fixed.invokeAll.size", all.size());
        pf("fixed.invokeAll.first", all.get(0).get());

        Future<Long> broken = pool.submit(new ExecutorsBoom());
        try {
            broken.get();
            p("fixed.broken", false);
        } catch (ExecutionException e) {
            p("fixed.broken.class", e.getCause().getClass().getName());
            p("fixed.broken.message", String.valueOf(e.getCause().getMessage()));
        }
        p("fixed.broken.done", broken.isDone());

        if (pool instanceof ThreadPoolExecutor) {
            ThreadPoolExecutor tpe = (ThreadPoolExecutor) pool;
            pf("fixed.core", tpe.getCorePoolSize());
            pf("fixed.maximum", tpe.getMaximumPoolSize());
            p("fixed.pool.terminated.before", tpe.isTerminated());
        }
        pool.shutdown();
        p("fixed.shutdown.flag", pool.isShutdown());
        p("fixed.terminated", pool.awaitTermination(5, TimeUnit.SECONDS));
        p("fixed.terminated.after", pool.isTerminated());
    }

    static void cachedPool() throws Exception {
        ExecutorService cached = java.util.concurrent.Executors.newCachedThreadPool();
        long[] squares = new long[CACHED_TASKS];
        for (int k = 0; k < CACHED_TASKS; k++) {
            final int idx = k;
            cached.execute(() -> squares[idx] = (long) idx * idx);
        }
        cached.shutdown();
        p("cached.terminated", cached.awaitTermination(5, TimeUnit.SECONDS));
        long sum = 0;
        for (int k = 0; k < squares.length; k++) {
            pf("cached.square." + k, squares[k]);
            sum += squares[k];
        }
        pf("cached.sum", sum);
        pf("cached.expected",
                (long) (CACHED_TASKS - 1) * CACHED_TASKS * (2 * CACHED_TASKS - 1) / 6);
        p("cached.terminated.after", cached.isTerminated());
    }

    static void scheduledByCount() throws Exception {
        ScheduledThreadPoolExecutor sched = new ScheduledThreadPoolExecutor(1);
        Future<Long> once = sched.schedule(new ExecutorsSquare(7), 0, TimeUnit.MILLISECONDS);
        pf("scheduled.once", once.get());

        AtomicLong calls = new AtomicLong();
        sched.scheduleAtFixedRate(() -> {
            if (calls.incrementAndGet() == 5) {
                sched.shutdown();
            }
        }, 0, 1, TimeUnit.MILLISECONDS);
        p("scheduled.stopped", sched.awaitTermination(5, TimeUnit.SECONDS));
        pf("scheduled.calls", calls.get());
        p("scheduled.shutdown.flag", sched.isShutdown());
        p("scheduled.terminated", sched.isTerminated());

        ScheduledThreadPoolExecutor stopped = new ScheduledThreadPoolExecutor(1);
        stopped.shutdownNow();
        p("scheduled.rejected.shutdown", stopped.isShutdown());
        try {
            stopped.schedule(new ExecutorsSquare(1), 0, TimeUnit.MILLISECONDS);
            p("scheduled.rejected", false);
        } catch (RejectedExecutionException e) {
            // The message quotes the future task, whose identity differs per run.
            p("scheduled.rejected", e.getClass().getName());
        }
    }

    static void rejectedTasks() throws Exception {
        ExecutorService dead = java.util.concurrent.Executors.newFixedThreadPool(1);
        dead.submit(new ExecutorsSquare(1));
        dead.shutdownNow();
        p("rejected.shutdown", dead.isShutdown());
        p("rejected.stopped", dead.awaitTermination(5, TimeUnit.SECONDS));
        p("rejected.terminated", dead.isTerminated());
        try {
            dead.submit(new ExecutorsSquare(2));
            p("rejected.submit", false);
        } catch (RejectedExecutionException e) {
            // The message quotes the wrapping future, whose identity differs.
            p("rejected.submit", e.getClass().getName());
        }
        try {
            dead.execute(() -> { });
            p("rejected.execute", false);
        } catch (RejectedExecutionException e) {
            // The message quotes the task and the pool, whose identities differ.
            p("rejected.execute", e.getClass().getName());
        }
    }

    static void forkJoinSum() {
        long[] values = new long[SUM_LENGTH];
        long expected = 0;
        for (int k = 0; k < values.length; k++) {
            values[k] = (long) k * k;
            expected += values[k];
        }
        ForkJoinPool pool = new ForkJoinPool(2);
        long sum;
        int parallelism;
        try {
            sum = pool.invoke(new ExecutorsSum(values, 0, values.length));
            parallelism = pool.getParallelism();
        } finally {
            pool.shutdown();
        }
        pf("forkjoin.sum", sum);
        pf("forkjoin.expected", expected);
        p("forkjoin.equal", sum == expected);
        pf("forkjoin.parallelism", parallelism);
    }
}