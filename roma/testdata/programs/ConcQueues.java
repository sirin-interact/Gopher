// Concurrent collections. Producers and consumers run at the same time, so
// every printed line is a sum, a count, a sorted order or a state that is read
// after the threads joined, never the order in which the work happened.
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.concurrent.ArrayBlockingQueue;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ConcurrentLinkedDeque;
import java.util.concurrent.DelayQueue;
import java.util.concurrent.Delayed;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.LinkedBlockingDeque;
import java.util.concurrent.LinkedTransferQueue;
import java.util.concurrent.PriorityBlockingQueue;
import java.util.concurrent.SynchronousQueue;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicLong;

public class ConcQueues {
    static final int PRODUCERS = 4;
    static final int PER_PRODUCER = 50;
    static final int CONSUMERS = 4;
    static final int ITEMS = PRODUCERS * PER_PRODUCER;
    // A value that no producer ever produces, so a consumer can tell the end.
    static final long POISON = Long.MIN_VALUE;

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

    // A value that only depends on its position, so main can compute the sums
    // that every interleaving has to reach.
    static long valueOf(int producer, int index) {
        return ((long) producer * 1009L + index) % 999983L;
    }

    // A queue without its own type, so one producer/consumer test drives all of
    // them. take returns a value, never a marker.
    interface ConcQueuesSink {
        void put(long value) throws InterruptedException;

        long take() throws InterruptedException;
    }

    public static void main(String[] args) throws Exception {
        arrayBlockingQueue();
        linkedBlockingDeque();
        priorityBlockingQueue();
        delayQueue();
        synchronousQueue();
        linkedTransferQueue();
        concurrentLinkedDeque();
        poisonPills();
        interruptedConsumer();
        multiProducerQueue();
    }

    static void multiProducerQueue() throws Exception {
        ArrayBlockingQueue<Long> queue = new ArrayBlockingQueue<>(8);
        ConcQueuesSink sink = new ConcQueuesSink() {
            public void put(long value) throws InterruptedException {
                queue.put(value);
            }

            public long take() throws InterruptedException {
                return queue.take();
            }
        };
        produceAndConsume(sink, "multi.abq");
        LinkedBlockingDeque<Long> deque = new LinkedBlockingDeque<>(8);
        produceAndConsume(new ConcQueuesSink() {
            public void put(long value) throws InterruptedException {
                deque.putLast(value);
            }

            public long take() throws InterruptedException {
                return deque.takeFirst();
            }
        }, "multi.deque");
        LinkedTransferQueue<Long> transfer = new LinkedTransferQueue<>();
        produceAndConsume(new ConcQueuesSink() {
            public void put(long value) throws InterruptedException {
                transfer.put(value);
            }

            public long take() throws InterruptedException {
                return transfer.take();
            }
        }, "multi.transfer");
        ConcurrentLinkedDeque<Long> shared = new ConcurrentLinkedDeque<>();
        produceAndConsume(new ConcQueuesSink() {
            public void put(long value) throws InterruptedException {
                shared.addLast(value);
            }

            public long take() throws InterruptedException {
                // ConcurrentLinkedDeque has no blocking take, so the consumer
                // waits for an element instead of failing on an empty one.
                Long v;
                while ((v = shared.pollFirst()) == null) {
                    Thread.onSpinWait();
                }
                return v;
            }
        }, "multi.cld");
    }

    // Four producers fill the queue, four consumers each take a fixed number of
    // items. The counts and the sums do not depend on who met whom.
    static void produceAndConsume(ConcQueuesSink sink, String prefix) throws Exception {
        long[] sums = new long[CONSUMERS];
        long[] xors = new long[CONSUMERS];
        int[] counts = new int[CONSUMERS];
        boolean[] interrupted = new boolean[CONSUMERS];
        ExecutorService pool = Executors.newFixedThreadPool(PRODUCERS + CONSUMERS);
        List<Future<Object>> jobs = new ArrayList<>();
        for (int p = 0; p < PRODUCERS; p++) {
            final int id = p;
            jobs.add(pool.submit(() -> {
                for (int i = 0; i < PER_PRODUCER; i++) {
                    sink.put(valueOf(id, i));
                }
                return null;
            }));
        }
        int per = ITEMS / CONSUMERS;
        for (int c = 0; c < CONSUMERS; c++) {
            final int slot = c;
            jobs.add(pool.submit(() -> {
                long sum = 0;
                long xor = 0;
                int count = 0;
                try {
                    for (int i = 0; i < per; i++) {
                        long v = sink.take();
                        sum += v;
                        xor ^= v;
                        count++;
                    }
                } catch (InterruptedException e) {
                    interrupted[slot] = true;
                }
                sums[slot] = sum;
                xors[slot] = xor;
                counts[slot] = count;
                return null;
            }));
        }
        for (Future<Object> j : jobs) {
            j.get();
        }
        pool.shutdown();
        long totalSum = 0;
        long totalXor = 0;
        int totalCount = 0;
        int interruptedCount = 0;
        for (int c = 0; c < CONSUMERS; c++) {
            totalSum += sums[c];
            totalXor ^= xors[c];
            totalCount += counts[c];
            if (interrupted[c]) {
                interruptedCount++;
            }
        }
        long expected = 0;
        long expectedXor = 0;
        for (int p = 0; p < PRODUCERS; p++) {
            for (int i = 0; i < PER_PRODUCER; i++) {
                expected += valueOf(p, i);
                expectedXor ^= valueOf(p, i);
            }
        }
        ii(prefix + ".count", totalCount);
        ii(prefix + ".countExact", totalCount == ITEMS ? 1 : 0);
        ii(prefix + ".sum", totalSum);
        ii(prefix + ".sumExact", totalSum == expected ? 1 : 0);
        ii(prefix + ".xor", totalXor);
        ii(prefix + ".xorExact", totalXor == expectedXor ? 1 : 0);
        ii(prefix + ".interrupted", interruptedCount);
    }

    static void arrayBlockingQueue() throws Exception {
        ArrayBlockingQueue<Integer> q = new ArrayBlockingQueue<>(4);
        ii("abq.capacity", q.remainingCapacity());
        bl("abq.empty", q.isEmpty());
        bl("abq.offer.0", q.offer(1));
        bl("abq.offer.1", q.offer(2));
        bl("abq.offer.2", q.offer(3));
        bl("abq.offer.3", q.offer(4));
        bl("abq.offer.full", q.offer(5));
        ii("abq.size", q.size());
        ii("abq.remaining", q.remainingCapacity());
        ii("abq.peek", q.peek());
        ii("abq.element", q.element());
        try {
            q.add(5);
            str("abq.add.full", "no exception");
        } catch (IllegalStateException e) {
            err("abq.add.full", e);
        }
        bl("abq.offerTimeout.full", q.offer(5, 20, TimeUnit.MILLISECONDS));
        str("abq.pollTimeout.empty", String.valueOf(q.poll(10, TimeUnit.NANOSECONDS)));
        // One producer keeps the order of a FIFO queue free of interference.
        bl("abq.addFirstAfterDrain", q.offer(9));
        List<Integer> drained = new ArrayList<>();
        int partial = q.drainTo(drained, 2);
        str("abq.drainTo.partial", drained.toString());
        ii("abq.drainTo.partialCount", partial);
        int rest = q.drainTo(drained);
        str("abq.drainTo.rest", drained.toString());
        ii("abq.drainTo.restCount", rest);
        bl("abq.emptyAfterDrain", q.isEmpty());
        bl("abq.removeDrained", q.remove(9));
        bl("abq.remove.missing", q.remove(7));
        try {
            q.element();
            str("abq.element.empty", "no exception");
        } catch (java.util.NoSuchElementException e) {
            err("abq.element.empty", e);
        }
        q.put(-1);
        bl("abq.containsNeg", q.contains(-1));
        bl("abq.containsOther", q.contains(-2));
        q.clear();
        ii("abq.sizeAfterClear", q.size());
        bl("abq.emptyAfterClear", q.isEmpty());
        ArrayBlockingQueue<Integer> neg = new ArrayBlockingQueue<>(4);
        try {
            new ArrayBlockingQueue<>(0);
            str("abq.zeroCapacity", "no exception");
        } catch (IllegalArgumentException e) {
            err("abq.zeroCapacity", e);
        }
        bl("abq.negativePut", neg.offer(-5));
        ii("abq.negativePeek", neg.peek());
    }

    static void linkedBlockingDeque() throws Exception {
        LinkedBlockingDeque<Integer> d = new LinkedBlockingDeque<>(3);
        ii("ldq.capacity", d.remainingCapacity());
        bl("ldq.offerFirst.a", d.offerFirst(1));
        bl("ldq.offerFirst.b", d.offerFirst(2));
        bl("ldq.offerLast.a", d.offerLast(3));
        bl("ldq.offerLast.full", d.offerLast(4));
        bl("ldq.offerFirst.full", d.offerFirst(4, 20, TimeUnit.MILLISECONDS));
        try {
            d.addFirst(4);
            str("ldq.addFirst.full", "no exception");
        } catch (IllegalStateException e) {
            err("ldq.addFirst.full", e);
        }
        ii("ldq.size", d.size());
        ii("ldq.peekFirst", d.peekFirst());
        ii("ldq.peekLast", d.peekLast());
        str("ldq.snapshot", d.toString());
        ii("ldq.pollLast", d.pollLast());
        ii("ldq.pollFirst", d.pollFirst());
        ii("ldq.sizeAfterPoll", d.size());
        ii("ldq.remainingAfterPoll", d.remainingCapacity());
        bl("ldq.offerFirstFree", d.offerFirst(7));
        ii("ldq.pollFirstWithTimeout", d.pollFirst(1, TimeUnit.SECONDS));
        List<Integer> head = new ArrayList<>();
        int n = d.drainTo(head);
        str("ldq.drainTo", head.toString());
        ii("ldq.drainCount", n);
        bl("ldq.emptyAfterDrain", d.isEmpty());
        // A single thread gives a deterministic double ended order, so a fresh
        // deque with room for all four elements is used.
        LinkedBlockingDeque<Integer> order = new LinkedBlockingDeque<>(8);
        order.push(1);
        order.push(2);
        order.addLast(3);
        order.addLast(4);
        str("ldq.pushedSnapshot", order.toString());
        ii("ldq.pop", order.pop());
        ii("ldq.removeLast", order.removeLast());
        bl("ldq.removeFirstOccurrence", order.removeFirstOccurrence(3));
        bl("ldq.removeMissingOccurrence", order.removeFirstOccurrence(99));
        str("ldq.remaining", order.toString());
        ii("ldq.remainingSize", order.size());
        List<Integer> backwards = new ArrayList<>();
        for (Integer v : order) {
            backwards.add(v);
        }
        str("ldq.iteratorForward", backwards.toString());
        List<Integer> reversed = new ArrayList<>();
        for (java.util.Iterator<Integer> it = order.descendingIterator(); it.hasNext(); ) {
            reversed.add(it.next());
        }
        str("ldq.iteratorBackward", reversed.toString());
        LinkedBlockingDeque<Integer> unbounded = new LinkedBlockingDeque<>();
        for (int i = 0; i < 10; i++) {
            unbounded.add(i);
        }
        ii("ldq.unboundedSize", unbounded.size());
        bl("ldq.unboundedOfferFree", unbounded.offer(10));
        int drainedAll = unbounded.drainTo(backwards);
        ii("ldq.unboundedDrainCount", drainedAll);
        ii("ldq.unboundedDrainedTotal", listSum(backwards));
        bl("ldq.unboundedEmpty", unbounded.isEmpty());
    }

    // A job whose order is fixed by two fields, so the poll order does not
    // depend on hashing or on thread scheduling.
    static final class ConcQueuesJob implements Comparable<ConcQueuesJob> {
        final int priority;
        final int seq;

        ConcQueuesJob(int priority, int seq) {
            this.priority = priority;
            this.seq = seq;
        }

        public int compareTo(ConcQueuesJob other) {
            if (priority != other.priority) {
                return Integer.compare(other.priority, priority);
            }
            return Integer.compare(seq, other.seq);
        }

        public String toString() {
            return "Job(" + priority + "," + seq + ")";
        }
    }

    static void priorityBlockingQueue() throws Exception {
        PriorityBlockingQueue<Integer> pq = new PriorityBlockingQueue<>();
        ii("pbq.sizeEmpty", pq.size());
        str("pbq.pollEmpty", String.valueOf(pq.poll()));
        int[] added = {42, -7, 0, 100, 7, -7, 42, 9999};
        for (int v : added) {
            bl("pbq.offer", pq.offer(v));
        }
        ii("pbq.size", pq.size());
        ii("pbq.peek", pq.peek());
        List<Integer> order = new ArrayList<>();
        while (!pq.isEmpty()) {
            order.add(pq.poll());
        }
        str("pbq.sorted", order.toString());
        List<Integer> expected = new ArrayList<>();
        for (int v : added) {
            expected.add(v);
        }
        Collections.sort(expected);
        str("pbq.expected", expected.toString());
        bl("pbq.sortedExact", order.equals(expected));
        for (int v : added) {
            pq.add(v);
        }
        ii("pbq.sizeRefilled", pq.size());
        List<Integer> sorted = new ArrayList<>();
        pq.drainTo(sorted);
        str("pbq.drainTo", sorted.toString());
        ii("pbq.drainCount", sorted.size());
        ii("pbq.drainSum", listSum(sorted));
        bl("pbq.emptyAfterDrain", pq.isEmpty());
        List<Integer> refill = new ArrayList<>();
        for (int v : added) {
            refill.add(v);
        }
        bl("pbq.addAll", pq.addAll(refill));
        ii("pbq.contains", pq.contains(7) ? 1 : 0);
        ii("pbq.containsMissing", pq.contains(5) ? 1 : 0);
        bl("pbq.removeObject", pq.remove(0));
        ii("pbq.sizeAfterRemove", pq.size());
        bl("pbq.removeAll", pq.removeAll(sorted));
        ii("pbq.sizeAfterRemoveAll", pq.size());
        ii("pbq.sizeAfterRemoveAll", pq.size());
        List<String> words = new ArrayList<>();
        for (int i = 0; i < 6; i++) {
            words.add("word" + (5 - i));
        }
        Collections.sort(words, String.CASE_INSENSITIVE_ORDER);
        words.add("Word0");
        Collections.sort(words, String.CASE_INSENSITIVE_ORDER);
        PriorityBlockingQueue<String> byName =
                new PriorityBlockingQueue<>(2, String.CASE_INSENSITIVE_ORDER);
        for (String w : words) {
            byName.add(w);
        }
        List<String> nameOrder = new ArrayList<>();
        byName.drainTo(nameOrder);
        str("pbq.comparatorOrder", nameOrder.toString());
        str("pbq.comparatorExpected", words.toString());
        bl("pbq.comparatorExact", nameOrder.equals(words));
        PriorityBlockingQueue<ConcQueuesJob> jobs = new PriorityBlockingQueue<>();
        int[][] pairs = {{3, 1}, {5, 2}, {3, 4}, {5, 0}, {1, 9}, {5, 2}};
        for (int[] p : pairs) {
            jobs.add(new ConcQueuesJob(p[0], p[1]));
        }
        List<String> jobOrder = new ArrayList<>();
        while (!jobs.isEmpty()) {
            jobOrder.add(String.valueOf(jobs.poll()));
        }
        str("pbq.jobs", jobOrder.toString());
        List<String> jobExpected = new ArrayList<>();
        jobExpected.add("Job(5,0)");
        jobExpected.add("Job(5,2)");
        jobExpected.add("Job(5,2)");
        jobExpected.add("Job(3,1)");
        jobExpected.add("Job(3,4)");
        jobExpected.add("Job(1,9)");
        bl("pbq.jobsExact", jobOrder.equals(jobExpected));
    }

    static final class ConcQueuesDelay implements Delayed {
        final long deadline;
        final long id;

        ConcQueuesDelay(long deadline, long id) {
            this.deadline = deadline;
            this.id = id;
        }

        public long getDelay(TimeUnit unit) {
            return unit.convert(deadline - System.nanoTime(), TimeUnit.NANOSECONDS);
        }

        public int compareTo(Delayed other) {
            long diff = getDelay(TimeUnit.NANOSECONDS) - ((ConcQueuesDelay) other).getDelay(TimeUnit.NANOSECONDS);
            return Long.compare(diff, 0);
        }

        public String toString() {
            return "Delay(" + id + ")";
        }
    }

    static void delayQueue() throws Exception {
        long now = System.nanoTime();
        // Elements that are already past their deadline are ordered by the
        // sequence in which they entered the queue.
        DelayQueue<ConcQueuesDelay> expired = new DelayQueue<>();
        for (int i = 0; i < 4; i++) {
            expired.add(new ConcQueuesDelay(now - TimeUnit.MILLISECONDS.toNanos(5), i));
        }
        ii("dq.size", expired.size());
        ii("dq.peekIsExpired", expired.peek().getDelay(TimeUnit.MILLISECONDS) <= 0 ? 1 : 0);
        List<String> order = new ArrayList<>();
        while (!expired.isEmpty()) {
            order.add(String.valueOf(expired.poll()));
        }
        str("dq.expiredOrder", order.toString());
        List<String> expected = new ArrayList<>();
        for (int i = 0; i < 4; i++) {
            expected.add("Delay(" + i + ")");
        }
        bl("dq.expiredOrderExact", order.equals(expected));
        ConcQueuesDelay future = new ConcQueuesDelay(
                now + TimeUnit.MILLISECONDS.toNanos(500), 42);
        bl("dq.notExpired", future.getDelay(TimeUnit.MILLISECONDS) > 0);
        DelayQueue<ConcQueuesDelay> timed = new DelayQueue<>();
        timed.add(future);
        ii("dq.sizeBeforeTimeout", timed.size());
        str("dq.takeTimeout", String.valueOf(timed.poll(10, TimeUnit.MILLISECONDS)));
        ii("dq.sizeAfterTimeout", timed.size());
        str("dq.takeAfterDelay", String.valueOf(timed.poll(2, TimeUnit.SECONDS)));
        bl("dq.emptyAfterTake", timed.isEmpty());
        // A consumer thread waits for elements that only become ready one after
        // another. Only counts and sums are printed.
        int count = 8;
        DelayQueue<ConcQueuesDelay> queue = new DelayQueue<>();
        int[] delays = {8, 3, 6, 1, 7, 2, 5, 4};
        long[] ids = new long[count];
        for (int i = 0; i < count; i++) {
            ids[i] = i;
            queue.add(new ConcQueuesDelay(
                    System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(delays[i]), i));
        }
        long[] sums = new long[1];
        long[] xors = new long[1];
        int[] seen = new int[1];
        Thread consumer = new Thread(() -> {
            try {
                for (int i = 0; i < count; i++) {
                    ConcQueuesDelay item = queue.take();
                    sums[0] += item.id;
                    xors[0] ^= item.id;
                    seen[0]++;
                }
            } catch (InterruptedException e) {
                seen[0] = -1;
            }
        });
        consumer.start();
        consumer.join(5000);
        ii("dq.consumed", seen[0]);
        ii("dq.consumedExact", seen[0] == count ? 1 : 0);
        ii("dq.idSum", sums[0]);
        ii("dq.idSumExact", sums[0] == 28 ? 1 : 0);
        ii("dq.idXor", xors[0]);
        ii("dq.idXorExact", xors[0] == 0 ? 1 : 0);
        bl("dq.emptyAfterConsume", queue.isEmpty());
        bl("dq.consumerAlive", consumer.isAlive());
    }

    static void synchronousQueue() throws Exception {
        SynchronousQueue<Long> sq = new SynchronousQueue<>();
        bl("sq.empty", sq.isEmpty());
        ii("sq.size", sq.size());
        ii("sq.remainingCapacity", sq.remainingCapacity());
        bl("sq.iteratorEmpty", !sq.iterator().hasNext());
        bl("sq.offerNoTaker", sq.offer(1L));
        bl("sq.pollNoPutter", sq.poll() == null);
        bl("sq.offerTimeoutNoTaker", sq.offer(1L, 20, TimeUnit.MILLISECONDS));
        bl("sq.offerTimeoutNoTaker2", sq.offer(1L, 20, TimeUnit.NANOSECONDS));
        int rounds = 20;
        long[] sum = new long[1];
        long[] xor = new long[1];
        int[] count = new int[1];
        Thread putter = new Thread(() -> {
            try {
                for (int i = 0; i < rounds; i++) {
                    sq.put(valueOf(1, i));
                }
            } catch (InterruptedException e) {
                count[0] = -1;
            }
        });
        putter.start();
        long local = 0;
        long localXor = 0;
        for (int i = 0; i < rounds; i++) {
            long v = sq.take();
            local += v;
            localXor ^= v;
        }
        putter.join(5000);
        sum[0] = local;
        xor[0] = localXor;
        count[0] = rounds;
        long expected = 0;
        long expectedXor = 0;
        for (int i = 0; i < rounds; i++) {
            expected += valueOf(1, i);
            expectedXor ^= valueOf(1, i);
        }
        ii("sq.taken", count[0]);
        ii("sq.sum", sum[0]);
        ii("sq.sumExact", sum[0] == expected ? 1 : 0);
        ii("sq.xor", xor[0]);
        ii("sq.xorExact", xor[0] == expectedXor ? 1 : 0);
        bl("sq.emptyAfterTake", sq.isEmpty());
        bl("sq.putterAlive", putter.isAlive());
        // Eight threads hand one value each to main, so only the totals can be
        // checked.
        int handers = 8;
        ExecutorService pool = Executors.newFixedThreadPool(handers);
        List<Future<Object>> jobs = new ArrayList<>();
        for (int h = 0; h < handers; h++) {
            final int id = h;
            jobs.add(pool.submit(() -> {
                sq.put(valueOf(id, 7));
                return null;
            }));
        }
        long total = 0;
        long totalXor = 0;
        int taken = 0;
        for (int h = 0; h < handers; h++) {
            long v = sq.take();
            total += v;
            totalXor ^= v;
            taken++;
        }
        for (Future<Object> j : jobs) {
            j.get();
        }
        pool.shutdown();
        long expectedTotal = 0;
        long expectedTotalXor = 0;
        for (int h = 0; h < handers; h++) {
            expectedTotal += valueOf(h, 7);
            expectedTotalXor ^= valueOf(h, 7);
        }
        ii("sq.handed", taken);
        ii("sq.handedTotal", total);
        ii("sq.handedTotalExact", total == expectedTotal ? 1 : 0);
        ii("sq.handedXorExact", totalXor == expectedTotalXor ? 1 : 0);
    }

    static void linkedTransferQueue() throws Exception {
        LinkedTransferQueue<Long> ltq = new LinkedTransferQueue<>();
        bl("ltq.empty", ltq.isEmpty());
        ii("ltq.size", ltq.size());
        bl("ltq.hasNoWaitingConsumer", !ltq.hasWaitingConsumer());
        bl("ltq.tryTransferNoConsumer", ltq.tryTransfer(1L));
        ltq.add(2L);
        ltq.put(3L);
        ii("ltq.sizeAfterAdds", ltq.size());
        bl("ltq.containsTwo", ltq.contains(2L));
        bl("ltq.containsMissing", ltq.contains(9L));
        bl("ltq.removeTwo", ltq.remove(2L));
        bl("ltq.removeThree", ltq.remove(3L));
        ii("ltq.sizeAfterRemove", ltq.size());
        // A consumer waits, then the producer transfers to it directly.
        long[] sum = new long[1];
        int[] count = new int[1];
        boolean[] timedOut = new boolean[1];
        CountDownLatch waiting = new CountDownLatch(1);
        Thread consumer = new Thread(() -> {
            try {
                waiting.countDown();
                long v = ltq.take();
                sum[0] = v;
                count[0] = 1;
                long second = ltq.poll(2, TimeUnit.SECONDS);
                sum[0] += second;
                count[0] = 2;
            } catch (InterruptedException e) {
                timedOut[0] = true;
            }
        });
        consumer.start();
        waiting.await(5, TimeUnit.SECONDS);
        bl("ltq.firstTransferred", ltq.tryTransfer(10L, 2, TimeUnit.SECONDS));
        ltq.transfer(20L);
        consumer.join(5000);
        ii("ltq.transferred", count[0]);
        ii("ltq.transferredSum", sum[0]);
        ii("ltq.transferredSumExact", sum[0] == 30 ? 1 : 0);
        bl("ltq.consumerAlive", consumer.isAlive());
        bl("ltq.emptyAfterTransfer", ltq.isEmpty());
        // Elements that were put by a single producer stay in the queue until a
        // consumer drains them, so the totals are exact.
        LinkedTransferQueue<Long> buffered = new LinkedTransferQueue<>();
        for (int i = 0; i < 12; i++) {
            buffered.put(valueOf(2, i));
        }
        ii("ltq.bufferedSize", buffered.size());
        List<Long> drained = new ArrayList<>();
        int drainedCount = buffered.drainTo(drained);
        ii("ltq.bufferedDrainCount", drainedCount);
        ii("ltq.bufferedDrainSum", listSum(drained));
        long expectedBuffered = 0;
        for (int i = 0; i < 12; i++) {
            expectedBuffered += valueOf(2, i);
        }
        ii("ltq.bufferedDrainSumExact", listSum(drained) == expectedBuffered ? 1 : 0);
        bl("ltq.bufferedEmpty", buffered.isEmpty());
    }

    static void concurrentLinkedDeque() throws Exception {
        ConcurrentLinkedDeque<Long> clq = new ConcurrentLinkedDeque<>();
        bl("clq.empty", clq.isEmpty());
        bl("clq.addFirst", clq.offerFirst(1L));
        clq.addFirst(2L);
        clq.addLast(3L);
        clq.push(4L);
        ii("clq.size", clq.size());
        ii("clq.peekFirst", clq.peekFirst());
        ii("clq.peekLast", clq.peekLast());
        clq.pollFirst();
        clq.pollLast();
        ii("clq.sizeAfterPolls", clq.size());
        clq.remove(3L);
        ii("clq.sizeAfterRemove", clq.size());
        clq.clear();
        bl("clq.emptyAfterClear", clq.isEmpty());
        // A scanner runs next to the producers. Its iterator is weakly
        // consistent, so only the range of the count and the origin of the
        // values can be checked.
        int scanners = 2;
        long[] scanned = new long[scanners];
        long[] known = new long[scanners];
        int producers = 4;
        int per = 50;
        ExecutorService pool = Executors.newFixedThreadPool(producers + scanners);
        List<Future<Object>> jobs = new ArrayList<>();
        for (int p = 0; p < producers; p++) {
            final int id = p;
            jobs.add(pool.submit(() -> {
                for (int i = 0; i < per; i++) {
                    clq.addLast(valueOf(id, i));
                }
                return null;
            }));
        }
        for (int s = 0; s < scanners; s++) {
            final int slot = s;
            jobs.add(pool.submit(() -> {
                long count = 0;
                long ok = 0;
                for (Long v : clq) {
                    count++;
                    if (isKnownValue(v)) {
                        ok++;
                    }
                }
                scanned[slot] = count;
                known[slot] = ok;
                return null;
            }));
        }
        for (Future<Object> j : jobs) {
            j.get();
        }
        pool.shutdown();
        for (int s = 0; s < scanners; s++) {
            ii("clq.scan" + s + ".count", scanned[s]);
            ii("clq.scan" + s + ".countInRange",
                    scanned[s] >= 0 && scanned[s] <= producers * per ? 1 : 0);
            ii("clq.scan" + s + ".known", known[s]);
            bl("clq.scan" + s + ".allKnown", known[s] == scanned[s]);
        }
        // ConcurrentLinkedDeque has no drainTo, so the rest is polled out.
        List<Long> all = new ArrayList<>();
        Long value;
        while ((value = clq.pollFirst()) != null) {
            all.add(value);
        }
        ii("clq.drainedCount", all.size());
        ii("clq.drainedCountExact", all.size() == producers * per ? 1 : 0);
        long sum = listSum(all);
        long xor = listXor(all);
        ii("clq.drainedSum", sum);
        long expected = 0;
        long expectedXor = 0;
        for (int p = 0; p < producers; p++) {
            for (int i = 0; i < per; i++) {
                expected += valueOf(p, i);
                expectedXor ^= valueOf(p, i);
            }
        }
        ii("clq.drainedSumExact", sum == expected ? 1 : 0);
        ii("clq.drainedXorExact", xor == expectedXor ? 1 : 0);
        List<Long> sorted = new ArrayList<>(all);
        Collections.sort(sorted);
        boolean ascending = true;
        for (int i = 1; i < sorted.size(); i++) {
            if (sorted.get(i - 1) > sorted.get(i)) {
                ascending = false;
            }
        }
        bl("clq.sortedAscending", ascending);
        ii("clq.sortedFirst", sorted.isEmpty() ? -1 : sorted.get(0));
        ii("clq.sortedLast", sorted.isEmpty() ? -1 : sorted.get(sorted.size() - 1));
        bl("clq.emptyAfterDrain", clq.isEmpty());
    }

    static boolean isKnownValue(long v) {
        for (int p = 0; p < 4; p++) {
            for (int i = 0; i < 50; i++) {
                if (valueOf(p, i) == v) {
                    return true;
                }
            }
        }
        return false;
    }

    static void poisonPills() throws Exception {
        ArrayBlockingQueue<Long> queue = new ArrayBlockingQueue<>(8);
        int items = 30;
        Thread producer = new Thread(() -> {
            try {
                for (int i = 0; i < items; i++) {
                    queue.put(valueOf(3, i));
                }
                queue.put(POISON);
            } catch (InterruptedException e) {
                // The consumer stops first, the queue stays full.
            }
        });
        long[] sum = new long[1];
        int[] count = new int[1];
        boolean[] pill = new boolean[1];
        Thread consumer = new Thread(() -> {
            try {
                long local = 0;
                int seen = 0;
                while (true) {
                    long v = queue.take();
                    if (v == POISON) {
                        pill[0] = true;
                        break;
                    }
                    local += v;
                    seen++;
                }
                sum[0] = local;
                count[0] = seen;
            } catch (InterruptedException e) {
                count[0] = -1;
            }
        });
        producer.start();
        consumer.start();
        producer.join(5000);
        consumer.join(5000);
        long expected = 0;
        for (int i = 0; i < items; i++) {
            expected += valueOf(3, i);
        }
        ii("pp.items", count[0]);
        ii("pp.itemsExact", count[0] == items ? 1 : 0);
        ii("pp.sum", sum[0]);
        ii("pp.sumExact", sum[0] == expected ? 1 : 0);
        bl("pp.pillSeen", pill[0]);
        bl("pp.producerAlive", producer.isAlive());
        bl("pp.consumerAlive", consumer.isAlive());
        bl("pp.emptyAfterPill", queue.isEmpty());
        // The same test with a deque and a poison pill at both ends.
        LinkedBlockingDeque<Long> deque = new LinkedBlockingDeque<>();
        int dequeItems = 20;
        for (int i = 0; i < dequeItems; i++) {
            deque.addLast(valueOf(4, i));
        }
        deque.addLast(POISON);
        long[] dSum = new long[1];
        int[] dCount = new int[1];
        boolean[] dPill = new boolean[1];
        while (true) {
            long v = deque.takeFirst();
            if (v == POISON) {
                dPill[0] = true;
                break;
            }
            dSum[0] += v;
            dCount[0]++;
        }
        long expectedDeque = 0;
        for (int i = 0; i < dequeItems; i++) {
            expectedDeque += valueOf(4, i);
        }
        ii("pp.dequeItems", dCount[0]);
        ii("pp.dequeSumExact", dSum[0] == expectedDeque ? 1 : 0);
        bl("pp.dequePillSeen", dPill[0]);
        bl("pp.dequeEmpty", deque.isEmpty());
    }

    static void interruptedConsumer() throws Exception {
        ArrayBlockingQueue<Long> queue = new ArrayBlockingQueue<>(8);
        int items = 3;
        for (int i = 0; i < items; i++) {
            queue.add(valueOf(5, i));
        }
        CountDownLatch taking = new CountDownLatch(1);
        CountDownLatch waiting = new CountDownLatch(1);
        int[] taken = new int[1];
        boolean[] interrupted = new boolean[1];
        String[] message = new String[1];
        // The consumer takes everything that is there and then waits in take,
        // which main interrupts. The interruption is the subject of the test.
        Thread consumer = new Thread(() -> {
            try {
                while (true) {
                    queue.take();
                    taken[0]++;
                    if (taken[0] == items) {
                        taking.countDown();
                        waiting.await(5, TimeUnit.SECONDS);
                    }
                }
            } catch (InterruptedException e) {
                interrupted[0] = true;
                message[0] = e.getMessage();
            }
        });
        consumer.setDaemon(true);
        consumer.start();
        taking.await(5, TimeUnit.SECONDS);
        consumer.interrupt();
        consumer.join(5000);
        ii("ic.taken", taken[0]);
        ii("ic.takenExact", taken[0] == items ? 1 : 0);
        bl("ic.interrupted", interrupted[0]);
        str("ic.interruptMessage", String.valueOf(message[0]));
        bl("ic.threadStopped", !consumer.isAlive());
        bl("ic.emptyAfterInterrupt", queue.isEmpty());
        // Thread.interrupted reads and clears the flag, so the rest of the
        // program does not see the interruption of this section.
        bl("ic.mainInterruptedBefore", Thread.interrupted());
        Thread.currentThread().interrupt();
        bl("ic.mainInterruptedAfter", Thread.interrupted());
        bl("ic.mainClean", !Thread.currentThread().isInterrupted());
    }

    static long listSum(List<? extends Number> values) {
        long sum = 0;
        for (Number v : values) {
            sum += v.longValue();
        }
        return sum;
    }

    static long listXor(List<? extends Number> values) {
        long xor = 0;
        for (Number v : values) {
            xor ^= v.longValue();
        }
        return xor;
    }
}