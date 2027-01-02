// Fork/join work: recursive tasks and actions, a counted completer, a managed
// blocker, parallel streams and the parallel array helpers. Every task writes
// into its own slot or returns a value that is combined, so the printed lines
// are sums, sorted arrays and states read after the work finished.
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.List;
import java.util.concurrent.CompletionException;
import java.util.concurrent.CountedCompleter;
import java.util.concurrent.ForkJoinPool;
import java.util.concurrent.ForkJoinTask;
import java.util.concurrent.RecursiveAction;
import java.util.concurrent.RecursiveTask;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.stream.IntStream;
import java.util.stream.LongStream;

public class ConcFork {
    static final int SIZE = 1000;
    static final int MATRIX = 8;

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

    static long valueOf(int index) {
        return ((long) index * 7919L + 13L) % 1000003L;
    }

    static long[] values(int n) {
        long[] data = new long[n];
        for (int i = 0; i < n; i++) {
            data[i] = valueOf(i);
        }
        return data;
    }

    public static void main(String[] args) throws Exception {
        ForkJoinPool pool = new ForkJoinPool(4);
        try {
            recursiveTaskSum(pool);
            recursiveActionSort(pool);
            matrixMultiply(pool);
            countedCompleter(pool);
            managedBlocker(pool);
            subtaskExceptions(pool);
        } finally {
            pool.shutdown();
        }
        parallelStreams();
        parallelArrays();
    }

    // Sums a half open range. The threshold decides where a task stops forking,
    // the result of every leaf goes up to the root, so the sum does not depend
    // on how the work was split.
    static class ConcForkSumTask extends RecursiveTask<Long> {
        static final int LEAF = 16;
        final long[] data;
        final int from;
        final int to;

        ConcForkSumTask(long[] data, int from, int to) {
            this.data = data;
            this.from = from;
            this.to = to;
        }

        protected Long compute() {
            int n = to - from;
            if (n <= LEAF) {
                long sum = 0;
                for (int i = from; i < to; i++) {
                    sum += data[i];
                }
                return sum;
            }
            int mid = from + n / 2;
            ConcForkSumTask right = new ConcForkSumTask(data, mid, to);
            ConcForkSumTask left = new ConcForkSumTask(data, from, mid);
            right.fork();
            long leftSum = left.compute();
            return leftSum + right.join();
        }
    }

    static void recursiveTaskSum(ForkJoinPool pool) {
        long[] data = values(SIZE);
        long parallel = pool.invoke(new ConcForkSumTask(data, 0, data.length));
        long sequential = 0;
        for (long v : data) {
            sequential += v;
        }
        ii("fork.sum", parallel);
        ii("fork.sumSequential", sequential);
        ii("fork.sumExact", parallel == sequential ? 1 : 0);
        long[] small = {1, 2, 3};
        long smallSum = pool.invoke(new ConcForkSumTask(small, 0, small.length));
        ii("fork.sumSmall", smallSum);
        long[] empty = {};
        long emptySum = pool.invoke(new ConcForkSumTask(empty, 0, 0));
        ii("fork.sumEmpty", emptySum);
        long[] single = {-5};
        ii("fork.sumSingle", pool.invoke(new ConcForkSumTask(single, 0, 1)));
        ii("fork.sumParallelism", pool.getParallelism());
        // A task whose leaf is bigger than the data still works.
        long[] big = values(200);
        long sum = pool.invoke(new ConcForkSumTask(big, 0, big.length) {
            protected Long compute() {
                long total = 0;
                for (int i = from; i < to; i++) {
                    total += data[i];
                }
                return total;
            }
        });
        long expected = 0;
        for (int i = 0; i < big.length; i++) {
            expected += big[i];
        }
        ii("fork.sumSubclass", sum);
        ii("fork.sumSubclassExact", sum == expected ? 1 : 0);
    }

    // Merge sort that splits the range into two tasks and merges the halves.
    static final class ConcForkSortAction extends RecursiveAction {
        static final int LEAF = 32;
        final int[] data;
        final int[] scratch;
        final int from;
        final int to;

        ConcForkSortAction(int[] data, int[] scratch, int from, int to) {
            this.data = data;
            this.scratch = scratch;
            this.from = from;
            this.to = to;
        }

        protected void compute() {
            int n = to - from;
            if (n <= LEAF) {
                insertionSort(data, from, to);
                return;
            }
            int mid = from + n / 2;
            ConcForkSortAction right = new ConcForkSortAction(data, scratch, mid, to);
            ConcForkSortAction left = new ConcForkSortAction(data, scratch, from, mid);
            invokeAll(left, right);
            merge(data, scratch, from, mid, to);
        }
    }

    static void insertionSort(int[] data, int from, int to) {
        for (int i = from + 1; i < to; i++) {
            int v = data[i];
            int j = i - 1;
            while (j >= from && data[j] > v) {
                data[j + 1] = data[j];
                j--;
            }
            data[j + 1] = v;
        }
    }

    static void merge(int[] data, int[] scratch, int from, int mid, int to) {
        int i = from;
        int j = mid;
        for (int k = from; k < to; k++) {
            if (i < mid && (j >= to || data[i] <= data[j])) {
                scratch[k] = data[i++];
            } else {
                scratch[k] = data[j++];
            }
        }
        System.arraycopy(scratch, from, data, from, to - from);
    }

    static void recursiveActionSort(ForkJoinPool pool) {
        int[] data = new int[SIZE];
        for (int i = 0; i < SIZE; i++) {
            data[i] = (int) ((valueOf(i) * 31L) % 1000003L);
        }
        int[] copy = data.clone();
        int[] scratch = new int[SIZE];
        pool.invoke(new ConcForkSortAction(data, scratch, 0, SIZE));
        Arrays.sort(copy);
        boolean sorted = Arrays.equals(data, copy);
        ii("fork.sortSize", data.length);
        ii("fork.sorted", sorted ? 1 : 0);
        ii("fork.first", data[0]);
        ii("fork.last", data[SIZE - 1]);
        long sum = 0;
        for (int v : data) {
            sum += v;
        }
        ii("fork.sortSum", sum);
        long expectedSum = 0;
        for (int v : copy) {
            expectedSum += v;
        }
        ii("fork.sortSumExact", sum == expectedSum ? 1 : 0);
        ii("fork.firstTen", data[0] * 1000000000L + data[1] * 100000000L
                + data[2] * 10000000L + data[3] * 1000000L + data[4] * 100000L
                + data[5] * 10000L + data[6] * 1000L + data[7] * 100L
                + data[8] * 10L + data[9]);
        int[] tiny = {5, 3, 1};
        pool.invoke(new ConcForkSortAction(tiny, new int[3], 0, 3));
        str("fork.sortTiny", Arrays.toString(tiny));
        int[] emptyArray = {};
        pool.invoke(new ConcForkSortAction(emptyArray, new int[0], 0, 0));
        ii("fork.sortEmpty", emptyArray.length);
        int[] duplicates = {4, 4, 4, 4, 2, 2, 9, 9, 9, 0};
        pool.invoke(new ConcForkSortAction(duplicates, new int[10], 0, 10));
        str("fork.sortDuplicates", Arrays.toString(duplicates));
        boolean stable = true;
        for (int i = 1; i < duplicates.length; i++) {
            if (duplicates[i - 1] > duplicates[i]) {
                stable = false;
            }
        }
        bl("fork.sortDuplicatesOrdered", stable);
    }

    // Multiplies two flat matrices row by row. A task owns whole rows, so every
    // element of the result is written by exactly one task.
    static final class ConcForkMatrixTask extends RecursiveTask<Long> {
        static final int LEAF = 2;
        final long[] a;
        final long[] b;
        final long[] c;
        final int size;
        final int rowFrom;
        final int rowTo;

        ConcForkMatrixTask(long[] a, long[] b, long[] c, int size, int rowFrom, int rowTo) {
            this.a = a;
            this.b = b;
            this.c = c;
            this.size = size;
            this.rowFrom = rowFrom;
            this.rowTo = rowTo;
        }

        protected Long compute() {
            int rows = rowTo - rowFrom;
            if (rows <= LEAF) {
                long sum = 0;
                for (int r = rowFrom; r < rowTo; r++) {
                    for (int col = 0; col < size; col++) {
                        long acc = 0;
                        for (int k = 0; k < size; k++) {
                            acc += a[r * size + k] * b[k * size + col];
                        }
                        c[r * size + col] = acc;
                        sum += acc;
                    }
                }
                return sum;
            }
            int mid = rowFrom + rows / 2;
            ConcForkMatrixTask right = new ConcForkMatrixTask(a, b, c, size, mid, rowTo);
            ConcForkMatrixTask left = new ConcForkMatrixTask(a, b, c, size, rowFrom, mid);
            right.fork();
            long leftSum = left.compute();
            return leftSum + right.join();
        }
    }

    static void matrixMultiply(ForkJoinPool pool) {
        int size = MATRIX;
        long[] a = new long[size * size];
        long[] b = new long[size * size];
        for (int r = 0; r < size; r++) {
            for (int col = 0; col < size; col++) {
                a[r * size + col] = valueOf(r * size + col) % 7;
                b[r * size + col] = valueOf(col * size + r) % 5;
            }
        }
        long[] c = new long[size * size];
        long parallelSum = pool.invoke(new ConcForkMatrixTask(a, b, c, size, 0, size));
        long[] expected = new long[size * size];
        long expectedSum = 0;
        for (int r = 0; r < size; r++) {
            for (int col = 0; col < size; col++) {
                long acc = 0;
                for (int k = 0; k < size; k++) {
                    acc += a[r * size + k] * b[k * size + col];
                }
                expected[r * size + col] = acc;
                expectedSum += acc;
            }
        }
        boolean same = Arrays.equals(c, expected);
        ii("fork.matrixSum", parallelSum);
        ii("fork.matrixSumExact", parallelSum == expectedSum ? 1 : 0);
        bl("fork.matrixEqual", same);
        ii("fork.matrixElement00", c[0]);
        ii("fork.matrixElementLast", c[size * size - 1]);
        long diagonal = 0;
        for (int i = 0; i < size; i++) {
            diagonal += c[i * size + i];
        }
        ii("fork.matrixDiagonal", diagonal);
        ii("fork.matrixZeroCount", countZero(c));
        // A single row matrix goes through the leaf path.
        long[] single = new long[size];
        long[] rowResult = new long[size];
        long rowSum = pool.invoke(new ConcForkMatrixTask(a, b, rowResult, size, 0, 1));
        long expectedRow = 0;
        for (int col = 0; col < size; col++) {
            long acc = 0;
            for (int k = 0; k < size; k++) {
                acc += a[0 * size + k] * b[k * size + col];
            }
            expectedRow += acc;
        }
        ii("fork.matrixRowSum", rowSum);
        ii("fork.matrixRowSumExact", rowSum == expectedRow ? 1 : 0);
        for (int col = 0; col < size; col++) {
            single[col] = rowResult[col];
        }
        ii("fork.matrixRowMatches", Arrays.equals(single, Arrays.copyOfRange(expected, 0, size)) ? 1 : 0);
    }

    static long countZero(long[] values) {
        long count = 0;
        for (long v : values) {
            if (v == 0) {
                count++;
            }
        }
        return count;
    }

    // A tree of counted completers. Every task adds one to its pending count
    // for each child it forks, a child completes when its own count reaches
    // zero and then adds its sum into its parent, so the root holds the total.
    static final class ConcForkCountedTask extends CountedCompleter<Long> {
        static final int LEAF = 16;
        final long[] data;
        final int from;
        final int to;
        final AtomicInteger completions;
        long partial;

        ConcForkCountedTask(CountedCompleter<?> parent, long[] data, int from, int to,
                AtomicInteger completions) {
            super(parent);
            this.data = data;
            this.from = from;
            this.to = to;
            this.completions = completions;
        }

        public Long getRawResult() {
            return partial;
        }

        public void compute() {
            if (to - from <= LEAF) {
                addToPendingCount(1);
                long sum = 0;
                for (int i = from; i < to; i++) {
                    sum += data[i];
                }
                partial = sum;
                compareAndSetPendingCount(1, 0);
                return;
            }
            int mid = from + (to - from) / 2;
            ConcForkCountedTask right =
                    new ConcForkCountedTask(this, data, mid, to, completions);
            ConcForkCountedTask left =
                    new ConcForkCountedTask(this, data, from, mid, completions);
            addToPendingCount(1);
            addToPendingCount(1);
            // The children are computed in this thread, so the pending counts
            // decide the order and the result stays the same in every run.
            right.compute();
            left.compute();
        }

        public void onCompletion(CountedCompleter<?> caller) {
            completions.incrementAndGet();
            ConcForkCountedTask parent = (ConcForkCountedTask) getCompleter();
            if (parent != null) {
                parent.partial += partial;
            }
        }
    }

    static void countedCompleter(ForkJoinPool pool) {
        AtomicInteger completions = new AtomicInteger();
        long[] data = values(SIZE);
        ConcForkCountedTask task =
                new ConcForkCountedTask(null, data, 0, data.length, completions);
        task.compute();
        long sequential = 0;
        for (long v : data) {
            sequential += v;
        }
        ii("fork.countedResult", task.getRawResult());
        ii("fork.countedResultExact", task.getRawResult() == sequential ? 1 : 0);
        ii("fork.countedCompletions", completions.get());
        ii("fork.countedCompletionsExact", completions.get() == data.length ? 1 : 0);
        bl("fork.countedTerminated", task.isDone());
        ii("fork.countedCancelled", task.isCancelled() ? 1 : 0);
        // Several roots at the same time, each with its own counter.
        int tasks = 8;
        ForkJoinTask<Long>[] wrappers = new ForkJoinTask[tasks];
        for (int i = 0; i < tasks; i++) {
            long[] part = values(50);
            ConcForkCountedTask root = new ConcForkCountedTask(null, part, 0, 50,
                    new AtomicInteger());
            root.compute();
            wrappers[i] = root;
        }
        long total = 0;
        for (int i = 0; i < tasks; i++) {
            total += ((ConcForkCountedTask) wrappers[i]).getRawResult();
        }
        long expected = 0;
        for (int i = 0; i < tasks; i++) {
            long[] part = values(50);
            for (long v : part) {
                expected += v;
            }
        }
        ii("fork.countedMany", total);
        ii("fork.countedManyExact", total == expected ? 1 : 0);
    }

    static Throwable rootCause(Throwable t) {
        Throwable cause = t;
        while (cause.getCause() != null && cause.getCause() != cause) {
            cause = cause.getCause();
        }
        return cause;
    }

    static void managedBlocker(ForkJoinPool pool) throws Exception {
        ConcForkFlagBlocker blocker = new ConcForkFlagBlocker();
        java.util.concurrent.CountDownLatch started =
                new java.util.concurrent.CountDownLatch(1);
        long[] slot = {-2};
        ConcForkBlockerAction action = new ConcForkBlockerAction(blocker, started, slot);
        ForkJoinTask<?> job = pool.submit(action);
        boolean startedInTime = started.await(5, java.util.concurrent.TimeUnit.SECONDS);
        bl("fork.blockerStarted", startedInTime);
        blocker.release();
        job.join();
        ii("fork.blockerSlot", slot[0]);
        bl("fork.blockerReleasable", blocker.isReleasable());
        bl("fork.blockerJobDone", job.isDone());
        // The pool keeps working after a managed block.
        long[] data = values(100);
        long sum = pool.invoke(new ConcForkSumTask(data, 0, data.length));
        ii("fork.blockerPoolSum", sum);
        long expected = 0;
        for (long v : data) {
            expected += v;
        }
        ii("fork.blockerPoolSumExact", sum == expected ? 1 : 0);
        // A blocker that is already released does not block at all.
        ConcForkFlagBlocker ready = new ConcForkFlagBlocker();
        ready.release();
        long[] second = {-2};
        pool.invoke(new ConcForkBlockerAction(ready,
                new java.util.concurrent.CountDownLatch(1), second));
        ii("fork.blockerSecondSlot", second[0]);
    }

    static final class ConcForkFlagBlocker implements ForkJoinPool.ManagedBlocker {
        final Object guard = new Object();
        boolean released;

        public boolean block() {
            synchronized (guard) {
                while (!released) {
                    try {
                        guard.wait(20);
                    } catch (InterruptedException e) {
                        return false;
                    }
                }
            }
            return true;
        }

        public boolean isReleasable() {
            synchronized (guard) {
                return released;
            }
        }

        void release() {
            synchronized (guard) {
                released = true;
                guard.notifyAll();
            }
        }
    }

    static final class ConcForkBlockerAction extends RecursiveAction {
        final ConcForkFlagBlocker blocker;
        final java.util.concurrent.CountDownLatch started;
        final long[] slot;

        ConcForkBlockerAction(ConcForkFlagBlocker blocker,
                java.util.concurrent.CountDownLatch started, long[] slot) {
            this.blocker = blocker;
            this.started = started;
            this.slot = slot;
        }

        protected void compute() {
            started.countDown();
            try {
                ForkJoinPool.managedBlock(blocker);
                slot[0] = 42;
            } catch (InterruptedException e) {
                slot[0] = -1;
            }
        }
    }

    // Sums a range but fails in the leaf that covers one fixed index.
    static final class ConcForkThrowTask extends RecursiveTask<Long> {
        static final int LEAF = 4;
        final long[] data;
        final int from;
        final int to;
        final int breakAt;

        ConcForkThrowTask(long[] data, int from, int to, int breakAt) {
            this.data = data;
            this.from = from;
            this.to = to;
            this.breakAt = breakAt;
        }

        protected Long compute() {
            if (to - from <= LEAF) {
                if (breakAt >= from && breakAt < to) {
                    throw new IllegalStateException("broken at " + breakAt);
                }
                long sum = 0;
                for (int i = from; i < to; i++) {
                    sum += data[i];
                }
                return sum;
            }
            int mid = from + (to - from) / 2;
            ConcForkThrowTask right = new ConcForkThrowTask(data, mid, to, breakAt);
            ConcForkThrowTask left = new ConcForkThrowTask(data, from, mid, breakAt);
            right.fork();
            long leftSum = left.compute();
            return leftSum + right.join();
        }
    }

    static void subtaskExceptions(ForkJoinPool pool) {
        long[] data = values(SIZE);
        try {
            long sum = pool.invoke(new ConcForkThrowTask(data, 0, SIZE, 7));
            ii("fork.throwSum", sum);
            str("fork.throwResult", "no exception");
        } catch (Throwable t) {
            str("fork.throwResult", t.getClass().getName());
            err("fork.throwCause", rootCause(t));
        }
        // The same task without a broken leaf returns a plain sum.
        long fine = pool.invoke(new ConcForkThrowTask(data, 0, SIZE, -1));
        long expected = 0;
        for (long v : data) {
            expected += v;
        }
        ii("fork.throwNoBreak", fine);
        ii("fork.throwNoBreakExact", fine == expected ? 1 : 0);
        // A submitted task keeps the exception in its result.
        ForkJoinTask<Long> submitted = pool.submit(new ConcForkThrowTask(data, 0, SIZE, 3));
        try {
            submitted.join();
            str("fork.submitResult", "no exception");
        } catch (Throwable t) {
            err("fork.submitResult", t);
            err("fork.submitCause", rootCause(t));
        }
        bl("fork.submitDone", submitted.isDone());
        // A task that catches its own failure reports it through a slot.
        long[] slot = {-2};
        ForkJoinTask<Long> caught = pool.submit(() -> {
            try {
                return pool.invoke(new ConcForkThrowTask(data, 0, SIZE, 5));
            } catch (Throwable t) {
                slot[0] = rootCause(t).getMessage() == null ? -1 : 1;
                return -3L;
            }
        });
        long inner = caught.join();
        ii("fork.innerResult", inner);
        ii("fork.innerCaught", slot[0]);
        // invokeAll of two tasks, one of which fails.
        ForkJoinTask<Long> first = new ConcForkSumTask(data, 0, 100);
        ForkJoinTask<Long> second = new ConcForkThrowTask(data, 100, 200, 150);
        try {
            ForkJoinTask.invokeAll(Arrays.asList(first, second));
            str("fork.invokeAllResult", "no exception");
        } catch (Throwable t) {
            err("fork.invokeAllResult", rootCause(t));
        }
        bl("fork.invokeAllFirstDone", first.isDone());
        // Cancelling a task that already finished keeps its result.
        ForkJoinTask<Long> done = new ConcForkSumTask(data, 0, 50);
        pool.invoke(done);
        bl("fork.cancelAfterDone", done.cancel(true));
        ii("fork.cancelledValue", done.isCancelled() ? -1 : done.join());
    }

    static void parallelStreams() {
        long sum = IntStream.range(0, SIZE).parallel().mapToLong(ConcFork::valueOf).sum();
        long sequential = 0;
        for (int i = 0; i < SIZE; i++) {
            sequential += valueOf(i);
        }
        ii("stream.sum", sum);
        ii("stream.sumExact", sum == sequential ? 1 : 0);
        long reduced = LongStream.rangeClosed(1, 100).parallel().reduce(0L, (a, b) -> a + b);
        long boxedReduce = IntStream.rangeClosed(1, 50).parallel().boxed()
                .reduce(0L, (a, b) -> a + b, (a, b) -> a + b);
        ii("stream.reduce", reduced);
        ii("stream.reduceExact", reduced == 5050L ? 1 : 0);
        ii("stream.boxedReduce", boxedReduce);
        ii("stream.boxedReduceExact", boxedReduce == 1275L ? 1 : 0);
        long max = LongStream.rangeClosed(1, 500).parallel().max().getAsLong();
        long min = LongStream.rangeClosed(1, 500).parallel().min().getAsLong();
        ii("stream.max", max);
        ii("stream.min", min);
        long count = IntStream.range(0, 300).parallel().filter(i -> i % 3 == 0).count();
        long filteredSum = IntStream.range(0, 300).parallel().filter(i -> i % 3 == 0).sum();
        ii("stream.filterCount", count);
        ii("stream.filterSum", filteredSum);
        long expectedFiltered = 0;
        for (int i = 0; i < 300; i += 3) {
            expectedFiltered += i;
        }
        ii("stream.filterSumExact", filteredSum == expectedFiltered ? 1 : 0);
        long squares = IntStream.range(0, 200).parallel()
                .mapToLong(i -> (long) i * i).sum();
        long expectedSquares = 0;
        for (int i = 0; i < 200; i++) {
            expectedSquares += (long) i * i;
        }
        ii("stream.squares", squares);
        ii("stream.squaresExact", squares == expectedSquares ? 1 : 0);
        List<Long> collected = IntStream.range(0, 40).parallel()
                .mapToObj(ConcFork::valueOf)
                .collect(java.util.stream.Collectors.toList());
        Collections.sort(collected);
        ii("stream.collectedSize", collected.size());
        ii("stream.collectedFirst", collected.get(0));
        ii("stream.collectedLast", collected.get(39));
        long collectedSum = 0;
        for (long v : collected) {
            collectedSum += v;
        }
        ii("stream.collectedSumExact", collectedSum == sequential ? 1 : 0);
        String joined = IntStream.range(0, 10).parallel()
                .mapToObj(i -> "v" + i)
                .collect(java.util.stream.Collectors.joining(","));
        str("stream.joined", joined);
        java.util.Map<Integer, List<Integer>> grouped = IntStream.range(0, 40).parallel()
                .boxed()
                .collect(java.util.stream.Collectors.groupingBy(i -> i % 4));
        List<Integer> keys = new ArrayList<>(grouped.keySet());
        Collections.sort(keys);
        StringBuilder report = new StringBuilder();
        for (Integer key : keys) {
            List<Integer> bucket = grouped.get(key);
            Collections.sort(bucket);
            report.append(key).append('=').append(bucket.size()).append(';');
        }
        str("stream.grouped", report.toString());
        // A sequential and a parallel run over the same data agree.
        long parallelSum2 = IntStream.range(0, SIZE).parallel().mapToLong(ConcFork::valueOf).sum();
        long sequentialSum2 = IntStream.range(0, SIZE).mapToLong(ConcFork::valueOf).sum();
        bl("stream.agrees", parallelSum2 == sequentialSum2);
        ii("stream.parallelSum2", parallelSum2);
        long boxedSum = IntStream.range(0, 100).parallel().boxed()
                .mapToLong(Integer::longValue).sum();
        ii("stream.boxedSum", boxedSum);
        ii("stream.boxedSumExact", boxedSum == 4950L ? 1 : 0);
        long empty = IntStream.empty().parallel().sum();
        ii("stream.emptySum", empty);
        long oneElement = IntStream.of(7).parallel().mapToLong(i -> i * i).sum();
        ii("stream.singleElement", oneElement);
    }

    static void parallelArrays() {
        int[] prefix = new int[64];
        for (int i = 0; i < prefix.length; i++) {
            prefix[i] = i + 1;
        }
        int[] prefixCopy = prefix.clone();
        Arrays.parallelPrefix(prefix, (a, b) -> a + b);
        long expected = 0;
        boolean prefixOk = true;
        for (int i = 0; i < prefixCopy.length; i++) {
            expected += prefixCopy[i];
            if (prefix[i] != expected) {
                prefixOk = false;
            }
        }
        ii("array.prefixLast", prefix[prefix.length - 1]);
        ii("array.prefixLastExact", prefix[prefix.length - 1] == expected ? 1 : 0);
        bl("array.prefixMatchesSequential", prefixOk);
        long[] wide = new long[32];
        for (int i = 0; i < wide.length; i++) {
            wide[i] = Long.MAX_VALUE / 4;
        }
        Arrays.parallelPrefix(wide, (a, b) -> a + b);
        ii("array.prefixOverflowFirst", wide[1]);
        ii("array.prefixOverflowLast", wide[31]);
        long expectedWide = Long.MAX_VALUE / 4;
        for (int i = 1; i < wide.length; i++) {
            expectedWide += Long.MAX_VALUE / 4;
        }
        bl("array.prefixOverflowExact", wide[31] == expectedWide);
        int[] toSort = new int[SIZE];
        for (int i = 0; i < SIZE; i++) {
            toSort[i] = (int) ((valueOf(i) * 13L) % 99991L);
        }
        int[] toSortCopy = toSort.clone();
        Arrays.parallelSort(toSort);
        Arrays.sort(toSortCopy);
        bl("array.parallelSortMatches", Arrays.equals(toSort, toSortCopy));
        ii("array.sortedFirst", toSort[0]);
        ii("array.sortedLast", toSort[SIZE - 1]);
        long sortedSum = 0;
        for (int v : toSort) {
            sortedSum += v;
        }
        ii("array.sortedSum", sortedSum);
        long[] longs = new long[200];
        for (int i = 0; i < longs.length; i++) {
            longs[i] = valueOf(longs.length - 1 - i);
        }
        Arrays.parallelSort(longs);
        ii("array.sortedLongFirst", longs[0]);
        ii("array.sortedLongLast", longs[199]);
        String[] words = new String[12];
        for (int i = 0; i < words.length; i++) {
            words[i] = "item" + (words.length - 1 - i);
        }
        Arrays.parallelSort(words);
        StringBuilder sortedWords = new StringBuilder();
        for (String w : words) {
            sortedWords.append(w).append(',');
        }
        str("array.sortedWords", sortedWords.toString());
        int[] filled = new int[50];
        Arrays.parallelSetAll(filled, i -> i * 3);
        long filledSum = 0;
        for (int v : filled) {
            filledSum += v;
        }
        ii("array.setAllSum", filledSum);
        ii("array.setAllSumExact", filledSum == 3L * (49L * 50L / 2L) ? 1 : 0);
        ii("array.setAllLast", filled[49]);
        int[] mismatchA = {1, 2, 3, 4};
        int[] mismatchB = {1, 2, 9, 4};
        ii("array.mismatch", Arrays.mismatch(mismatchA, mismatchB));
        int[] mismatchSame = {1, 2, 3};
        ii("array.mismatchEqual", Arrays.mismatch(mismatchSame, mismatchSame.clone()));
    }
}