// Byte pipes, completable futures with timeouts and scheduled executors. The
// threads hand their results to arrays that only they write, and the main
// thread prints them after join, so the order of the lines never depends on
// scheduling.
import java.io.IOException;
import java.io.PipedInputStream;
import java.io.PipedOutputStream;
import java.nio.ByteBuffer;
import java.nio.channels.Pipe;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Flow;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.ScheduledFuture;
import java.util.concurrent.ScheduledThreadPoolExecutor;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.SubmissionPublisher;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;
import java.util.Timer;
import java.util.TimerTask;

public class ConcPipes {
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

    // The pipes throw checked exceptions, so a probe may throw anything.
    interface ConcPipesAction {
        long run() throws Exception;
    }

    interface ConcPipesString {
        String run() throws Exception;
    }

    static String probeString(ConcPipesString action) {
        try {
            return action.run();
        } catch (Throwable t) {
            return t.getClass().getSimpleName() + "|" + t.getMessage();
        }
    }

    static void probe(String label, ConcPipesAction action) {
        try {
            ii(label, action.run());
        } catch (Throwable t) {
            err(label, t);
        }
    }

    public static void main(String[] args) throws Exception {
        pipedStreams();
        nioPipes();
        futures();
        ExecutorService pool = Executors.newFixedThreadPool(2);
        try {
            publisher(pool);
        } finally {
            pool.shutdown();
        }
        schedules();
    }

    static void pipedStreams() throws Exception {
        PipedInputStream in = new PipedInputStream(64);
        PipedOutputStream out = new PipedOutputStream(in);
        byte[] payload = new byte[64];
        for (int i = 0; i < payload.length; i++) {
            payload[i] = (byte) (i % 127);
        }
        long[] readSum = new long[1];
        int[] readCount = new int[1];
        int[] firstByte = new int[1];
        int[] lastByte = new int[1];
        int[] availableAtEnd = new int[1];
        Thread.State[] readerState = new Thread.State[1];
        CountDownLatch started = new CountDownLatch(1);
        Thread reader = new Thread(() -> {
            started.countDown();
            try {
                int count = 0;
                long sum = 0;
                int b;
                while ((b = in.read()) != -1) {
                    if (count == 0) {
                        firstByte[0] = b;
                    }
                    lastByte[0] = b;
                    sum += b;
                    count++;
                }
                readSum[0] = sum;
                readCount[0] = count;
                availableAtEnd[0] = in.available();
            } catch (IOException e) {
                firstByte[0] = -1;
            }
        });
        reader.start();
        started.await();
        out.write(payload);
        out.close();
        reader.join();
        readerState[0] = reader.getState();
        ii("pipeStream.bytesRead", readCount[0]);
        ii("pipeStream.sum", readSum[0]);
        ii("pipeStream.firstByte", firstByte[0]);
        ii("pipeStream.lastByte", lastByte[0]);
        ii("pipeStream.availableAtEnd", availableAtEnd[0]);
        str("pipeStream.readerState", String.valueOf(readerState[0]));
        ii("pipeStream.readAfterEof", in.read());

        // A writer that arrives after the read end is gone gets an error.
        PipedInputStream dead = new PipedInputStream();
        PipedOutputStream deadOut = new PipedOutputStream(dead);
        dead.close();
        probe("pipeStream.writeAfterClose", () -> {
            deadOut.write(new byte[] {1, 2, 3});
            return 1L;
        });
        probe("pipeStream.readUnconnected", () -> (long) new PipedInputStream().read());
        probe("pipeStream.doubleConnect", () -> {
            PipedInputStream second = new PipedInputStream();
            second.connect(new PipedOutputStream());
            second.connect(new PipedOutputStream());
            return 1L;
        });
        probe("pipeStream.writeUnconnected", () -> {
            new PipedOutputStream().write(new byte[] {1});
            return 1L;
        });
        PipedInputStream shared = new PipedInputStream(16);
        PipedOutputStream a = new PipedOutputStream(shared);
        PipedOutputStream b = new PipedOutputStream();
        probe("pipeStream.secondConnect", () -> {
            b.connect(shared);
            return 1L;
        });
        a.write(new byte[] {5, 6});
        ii("pipeStream.availableBuffered", shared.available());
        shared.close();
        ii("pipeStream.availableClosed", shared.available());
    }

    static void nioPipes() throws Exception {
        Pipe pipe = Pipe.open();
        Pipe.SourceChannel source = pipe.source();
        Pipe.SinkChannel sink = pipe.sink();
        bl("pipe.sourceOpen", source.isOpen());
        bl("pipe.sinkOpen", sink.isOpen());
        int written = sink.write(ByteBuffer.wrap(new byte[] {10, 20, 30, 40}));
        ii("pipe.written", written);
        ByteBuffer buffer = ByteBuffer.allocate(8);
        int read = source.read(buffer);
        ii("pipe.read", read);
        buffer.flip();
        long sum = 0;
        List<Long> values = new ArrayList<>();
        while (buffer.hasRemaining()) {
            sum += buffer.get();
            values.add((long) buffer.position());
        }
        ii("pipe.sum", sum);
        Collections.sort(values);
        StringBuilder sb = new StringBuilder();
        for (long v : values) {
            sb.append(v);
        }
        str("pipe.positions", sb.toString());
        bl("pipe.sourceReadable", source.isOpen());
        sink.close();
        ii("pipe.readAfterClose", source.read(buffer.clear()));
        bl("pipe.sinkClosed", !sink.isOpen());
        probe("pipe.writeAfterClose", () -> {
            Pipe other = Pipe.open();
            other.sink().write(ByteBuffer.wrap(new byte[] {1}));
            other.sink().close();
            other.sink().write(ByteBuffer.wrap(new byte[] {2}));
            return 1L;
        });
        Pipe sized = Pipe.open();
        bl("pipe.sizedOpen", sized.source().isOpen());
        CountDownLatch wrote = new CountDownLatch(1);
        int[] delayedRead = new int[1];
        byte[] delayedValue = new byte[1];
        Thread reader = new Thread(() -> {
            ByteBuffer one = ByteBuffer.allocate(1);
            try {
                delayedRead[0] = sized.source().read(one);
                delayedValue[0] = one.array()[0];
            } catch (IOException e) {
                delayedRead[0] = -2;
            }
            wrote.countDown();
        });
        reader.start();
        sized.sink().write(ByteBuffer.wrap(new byte[] {77}));
        wrote.await();
        ii("pipe.delayedRead", delayedRead[0]);
        ii("pipe.delayedValue", delayedValue[0]);
        reader.join();
        str("pipe.readerState", String.valueOf(reader.getState()));
        sized.source().close();
        bl("pipe.sourceClosed", !sized.source().isOpen());
    }

    static void futures() throws Exception {
        CompletableFuture<String> done = CompletableFuture.completedFuture("value");
        str("future.completed", done.join());
        bl("future.isDone", done.isDone());
        bl("future.isCancelled", done.isCancelled());
        bl("future.orTimeoutAfterDone", done.orTimeout(50, TimeUnit.MILLISECONDS).isDone());
        str("future.completeOnTimeoutAfterDone",
                done.completeOnTimeout("other", 50, TimeUnit.MILLISECONDS).join());
        ii("future.thenApply", done.thenApply(String::length).join().longValue());
        str("future.thenCompose", done.thenCompose(v -> CompletableFuture.completedFuture(v + v)).join());
        str("future.thenCombine", done.thenCombine(done, (x, y) -> x + y).join());
        str("future.handle", done.handle((v, t) -> v == null ? "none" : v + "!").join());
        str("future.whenComplete", done.whenComplete((v, t) -> {
        }).join());
        str("future.exceptionally", done.exceptionally(t -> "failed").join());
        CompletableFuture<String> failed = new CompletableFuture<>();
        failed.completeExceptionally(new IllegalStateException("bad"));
        try {
            failed.join();
            str("future.joinFailed", "returned");
        } catch (Throwable t) {
            str("future.joinFailed", t.getClass().getSimpleName() + "|"
                    + (t.getCause() == null ? "none" : t.getCause().getMessage()));
        }
        str("future.exceptionallyFailed", failed.exceptionally(t -> t.getMessage()).join());
        try {
            failed.get();
            str("future.getFailed", "returned");
        } catch (Throwable t) {
            str("future.getFailed", t.getClass().getSimpleName() + "|"
                    + (t instanceof ExecutionException && t.getCause() != null
                            ? t.getCause().getMessage() : "none"));
        }
        str("future.completeOnFailed", probeString(() -> failed.completeOnTimeout("fill", 10, TimeUnit.MILLISECONDS).join()));
        CompletableFuture<String> slow = new CompletableFuture<>();
        probe("future.orTimeout", () -> {
            slow.orTimeout(20, TimeUnit.MILLISECONDS);
            slow.join();
            return 1L;
        });
        bl("future.orTimeoutCancelled", slow.isCancelled() || slow.isCompletedExceptionally());
        CompletableFuture<String> rescued = new CompletableFuture<>();
        str("future.completeOnTimeoutValue", rescued.completeOnTimeout("default", 20, TimeUnit.MILLISECONDS).join());
        str("future.completeOnTimeoutValue2", rescued.join());
        CompletableFuture<String> cancelled = new CompletableFuture<>();
        cancelled.cancel(true);
        bl("future.cancelled", cancelled.isCancelled());
        bl("future.cancelOnDone", done.cancel(true));
        CompletableFuture<Void> all = CompletableFuture.allOf(done.thenApply(v -> 1), done.thenApply(v -> 2));
        bl("future.allOfDone", all.isDone());
        CompletableFuture<Object> any = CompletableFuture.anyOf(done, cancelled);
        str("future.anyOfDone", String.valueOf(any.isDone()));
        str("future.anyOfValue", any.join() == null ? "null" : "set");
        CompletableFuture<String> async = CompletableFuture.supplyAsync(() -> "async");
        str("future.supplyAsync", async.join());
        CompletableFuture<String> upper = async.thenApplyAsync(String::toUpperCase);
        CompletableFuture<Integer> chain = upper.thenApply(String::length);
        ii("future.chainUpper", upper.join().length());
        ii("future.chainLength", chain.join().longValue());
        str("future.chainValue", upper.join());
        CompletableFuture<String> broken = CompletableFuture.supplyAsync(() -> {
            throw new IllegalArgumentException("inner");
        });
        CompletableFuture<String> nested = broken.thenApply(v -> v);
        str("future.nestedFailed", nested.exceptionally(t -> t.getMessage()).join());
        CompletableFuture<Void> run = CompletableFuture.runAsync(() -> {
        });
        run.join();
        bl("future.runAsyncDone", run.isDone());
        CompletableFuture<String[]> both = CompletableFuture.allOf(done, done)
                .thenApply(v -> new String[] {"both"});
        str("future.allOfValue", both.join()[0]);
    }

    // The publisher delivers on its own thread, so the collected values are
    // shared and read only after the close has been observed.
    static final class ConcPipesCollector implements Flow.Subscriber<Long> {
        final List<Long> values = Collections.synchronizedList(new ArrayList<>());
        final CountDownLatch done;
        final int limit;
        final AtomicInteger requests = new AtomicInteger();
        private Flow.Subscription subscription;

        ConcPipesCollector(CountDownLatch done, int limit) {
            this.done = done;
            this.limit = limit;
        }

        public void onSubscribe(Flow.Subscription subscription) {
            this.subscription = subscription;
            requests.incrementAndGet();
            subscription.request(Long.MAX_VALUE);
        }

        public void onNext(Long item) {
            if (values.size() < limit) {
                values.add(item);
            }
            requests.incrementAndGet();
            subscription.request(Long.MAX_VALUE);
        }

        public void onError(Throwable t) {
            done.countDown();
        }

        public void onComplete() {
            done.countDown();
        }

        long sum() {
            long total = 0;
            for (long v : values) {
                total += v;
            }
            return total;
        }
    }

    // A subscriber that cancels after the first item is removed from the
    // publisher, which is visible in the counts below.
    static final class ConcPipesCanceller implements Flow.Subscriber<String> {
        final AtomicInteger received = new AtomicInteger();
        final CountDownLatch finished = new CountDownLatch(1);
        private Flow.Subscription subscription;

        public void onSubscribe(Flow.Subscription subscription) {
            this.subscription = subscription;
            subscription.request(Long.MAX_VALUE);
        }

        public void onNext(String item) {
            received.incrementAndGet();
            subscription.cancel();
            finished.countDown();
        }

        public void onError(Throwable t) {
            finished.countDown();
        }

        public void onComplete() {
            finished.countDown();
        }
    }

    static void publisher(ExecutorService pool) throws Exception {
        SubmissionPublisher<Long> publisher = new SubmissionPublisher<>(pool, 4);
        bl("publisher.isClosed.initial", publisher.isClosed());
        CountDownLatch fastDone = new CountDownLatch(1);
        CountDownLatch slowDone = new CountDownLatch(1);
        ConcPipesCollector fast = new ConcPipesCollector(fastDone, Integer.MAX_VALUE);
        ConcPipesCollector slow = new ConcPipesCollector(slowDone, 40);
        publisher.subscribe(fast);
        publisher.subscribe(slow);
        int accepted = 0;
        for (int i = 0; i < 200; i++) {
            accepted += publisher.submit((long) i) > 0 ? 1 : 0;
        }
        publisher.close();
        fastDone.await();
        slowDone.await();
        ii("publisher.accepted", accepted);
        ii("publisher.fastReceived", fast.values.size());
        ii("publisher.fastSum", fast.sum());
        ii("publisher.fastFirst", fast.values.get(0));
        ii("publisher.fastLast", fast.values.get(fast.values.size() - 1));
        ii("publisher.fastRequests", fast.requests.get());
        ii("publisher.slowReceived", slow.values.size());
        ii("publisher.slowSum", slow.sum());
        ii("publisher.slowLast", slow.values.get(slow.values.size() - 1));
        ii("publisher.slowRequests", slow.requests.get());
        bl("publisher.isClosed", publisher.isClosed());

        SubmissionPublisher<String> cancelling = new SubmissionPublisher<>();
        ConcPipesCanceller canceller = new ConcPipesCanceller();
        cancelling.subscribe(canceller);
        bl("publisher.cancelAccepts", cancelling.submit("first") > 0);
        bl("publisher.cancelFinished", canceller.finished.await(2, TimeUnit.SECONDS));
        ii("publisher.cancelReceived", canceller.received.get());
        bl("publisher.cancelSecondRejected", cancelling.submit("second") == 0);
        cancelling.close();
        bl("publisher.cancelClosed", cancelling.isClosed());
        bl("publisher.completeSeen", canceller.finished.getCount() == 0);
    }

    static final class ConcPipesTimerTask extends TimerTask {
        private final AtomicInteger ticks;
        private final CountDownLatch latch;
        private final long[] times;

        ConcPipesTimerTask(AtomicInteger ticks, CountDownLatch latch, long[] times) {
            this.ticks = ticks;
            this.latch = latch;
            this.times = times;
        }

        public void run() {
            int n = ticks.incrementAndGet();
            if (n <= times.length) {
                times[n - 1] = scheduledExecutionTime();
            }
            if (n == 5) {
                // Cancelling the task stops the timer from running again, so
                // the printed count does not depend on when the main thread
                // wakes up.
                cancel();
                latch.countDown();
            }
        }
    }

    static void schedules() throws Exception {
        ScheduledThreadPoolExecutor exec = new ScheduledThreadPoolExecutor(1);
        AtomicInteger ticks = new AtomicInteger();
        CountDownLatch fifth = new CountDownLatch(1);
        AtomicReference<ScheduledFuture<?>> self = new AtomicReference<>();
        self.set(exec.scheduleAtFixedRate(() -> {
            if (ticks.incrementAndGet() == 5) {
                self.get().cancel(false);
                fifth.countDown();
            }
        }, 0L, 5L, TimeUnit.MILLISECONDS));
        fifth.await();
        ii("scheduled.ticks", ticks.get());
        bl("scheduled.isCancelled", self.get().isCancelled());
        bl("scheduled.isDone", self.get().isDone());
        ii("scheduled.queueAfterCancel", exec.getQueue().size());
        exec.setExecuteExistingDelayedTasksAfterShutdownPolicy(false);
        CountDownLatch lateRun = new CountDownLatch(1);
        ScheduledFuture<?> late = exec.schedule(lateRun::countDown, 500L, TimeUnit.MILLISECONDS);
        exec.shutdownNow();
        ii("scheduled.tasksDropped", late.cancel(false) ? 1 : 0);
        ii("scheduled.lateRan", lateRun.getCount());
        bl("scheduled.isShutdown", exec.isShutdown());
        exec.awaitTermination(5, TimeUnit.SECONDS);
        ii("scheduled.isTerminated", exec.isTerminated() ? 1 : 0);

        ScheduledThreadPoolExecutor fixed = new ScheduledThreadPoolExecutor(1);
        AtomicInteger counted = new AtomicInteger();
        CountDownLatch third = new CountDownLatch(1);
        ScheduledFuture<?>[] holder = new ScheduledFuture<?>[1];
        holder[0] = fixed.scheduleWithFixedDelay(() -> {
            if (counted.incrementAndGet() == 3) {
                while (holder[0] == null) Thread.onSpinWait(); // the other thread may not have it yet
                holder[0].cancel(false);
                third.countDown();
            }
        }, 0L, 2L, TimeUnit.MILLISECONDS);
        third.await();
        ii("scheduled.fixedCount", counted.get());
        bl("scheduled.fixedCancelled", holder[0].isCancelled());
        fixed.shutdownNow();

        Timer timer = new Timer();
        AtomicInteger timerTicks = new AtomicInteger();
        CountDownLatch timerLatch = new CountDownLatch(1);
        long[] scheduledTimes = new long[6];
        ConcPipesTimerTask task = new ConcPipesTimerTask(timerTicks, timerLatch, scheduledTimes);
        timer.schedule(task, 0L, 5L);
        timerLatch.await();
        ii("timer.ticks", timerTicks.get());
        // Only the order of the scheduled times is fixed, not their values,
        // because the timer drifts against the clock.
        bl("timer.firstBeforeSecond", scheduledTimes[0] <= scheduledTimes[1]);
        bl("timer.fourthBeforeFifth", scheduledTimes[3] <= scheduledTimes[4]);
        ii("timer.recordedRuns", scheduledTimes[5]);
        bl("timer.taskCancelledAgain", task.cancel());
        timer.cancel();
        ii("timer.purgeEmpty", timer.purge());
        Timer second = new Timer();
        CountDownLatch ran = new CountDownLatch(1);
        second.schedule(new ConcPipesOnceTask(ran), 300L);
        second.cancel();
        ii("timer.onceRan", ran.getCount());
        timer.purge();
        ii("timer.purgeAfterCancel", timer.purge());
    }

    static final class ConcPipesOnceTask extends TimerTask {
        private final CountDownLatch latch;

        ConcPipesOnceTask(CountDownLatch latch) {
            this.latch = latch;
        }

        public void run() {
            latch.countDown();
        }
    }
}