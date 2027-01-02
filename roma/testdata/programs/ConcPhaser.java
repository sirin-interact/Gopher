// Latches, barriers, semaphores, exchangers and phasers. Threads wait for each
// other, so the printed lines are per thread slots, sums and states that are
// read after every thread joined, never the order in which threads were
// scheduled.
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.concurrent.BrokenBarrierException;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.CyclicBarrier;
import java.util.concurrent.Exchanger;
import java.util.concurrent.Phaser;
import java.util.concurrent.Semaphore;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;
import java.util.concurrent.atomic.AtomicInteger;

public class ConcPhaser {
    static final int WORKERS = 8;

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

    static long valueOf(int id, int round) {
        return ((long) id * 31L + round) % 999983L;
    }

    static void joinAll(Thread[] threads) throws InterruptedException {
        for (Thread t : threads) {
            t.join(5000);
        }
    }

    public static void main(String[] args) throws Exception {
        countDownLatch();
        cyclicBarrier();
        brokenBarrier();
        barrierActionFails();
        semaphoreState();
        semaphoreContended(true, "semfair");
        semaphoreContended(false, "semunfair");
        exchanger();
        phaserRounds(2, 3);
        phaserRounds(8, 5);
        phaserLeaving(6, 4);
        phaserTerminates();
    }

    static void countDownLatch() throws Exception {
        CountDownLatch ready = new CountDownLatch(3);
        CountDownLatch gate = new CountDownLatch(1);
        CountDownLatch done = new CountDownLatch(3);
        CountDownLatch never = new CountDownLatch(1);
        int[] seen = new int[WORKERS];
        int[] passed = new int[WORKERS];
        int[] failed = new int[WORKERS];
        Thread[] threads = new Thread[WORKERS];
        for (int id = 0; id < WORKERS; id++) {
            final int index = id;
            threads[id] = new Thread(() -> {
                try {
                    seen[index] = index;
                    ready.countDown();
                    gate.await(5, TimeUnit.SECONDS);
                    passed[index] = index;
                    done.countDown();
                } catch (InterruptedException e) {
                    failed[index] = index;
                }
            });
        }
        for (Thread t : threads) {
            t.start();
        }
        boolean readyInTime = ready.await(5, TimeUnit.SECONDS);
        bl("cll.readyInTime", readyInTime);
        ii("cll.readyCount", ready.getCount());
        ii("cll.doneCountBeforeGate", done.getCount());
        bl("cll.neverCountDown", never.await(20, TimeUnit.MILLISECONDS));
        ii("cll.neverCount", never.getCount());
        gate.countDown();
        gate.countDown();
        bl("cll.doneInTime", done.await(5, TimeUnit.SECONDS));
        joinAll(threads);
        ii("cll.doneCount", done.getCount());
        int seenCount = 0;
        int passedCount = 0;
        int failedCount = 0;
        List<Integer> order = new ArrayList<>();
        for (int i = 0; i < WORKERS; i++) {
            if (seen[i] == i) {
                seenCount++;
            }
            if (passed[i] == i) {
                passedCount++;
            }
            if (failed[i] == i) {
                failedCount++;
            }
        }
        for (int i = 0; i < WORKERS; i++) {
            if (passed[i] == i) {
                order.add(i);
            }
        }
        ii("cll.seen", seenCount);
        ii("cll.passed", passedCount);
        ii("cll.passedExact", passedCount == WORKERS ? 1 : 0);
        ii("cll.failed", failedCount);
        str("cll.order", order.toString());
        // A latch counts down to zero once, extra countDown calls change
        // nothing.
        CountDownLatch single = new CountDownLatch(1);
        single.countDown();
        single.countDown();
        ii("cll.singleCount", single.getCount());
        bl("cll.singleAwait", single.await(20, TimeUnit.MILLISECONDS));
    }

    static void cyclicBarrier() throws Exception {
        int parties = 4;
        int generations = 3;
        AtomicInteger actions = new AtomicInteger();
        CyclicBarrier barrier = new CyclicBarrier(parties, actions::incrementAndGet);
        int[] visits = new int[parties];
        long[] sums = new long[parties];
        int[] failed = new int[parties];
        Thread[] threads = new Thread[parties];
        for (int id = 0; id < parties; id++) {
            final int index = id;
            threads[id] = new Thread(() -> {
                for (int g = 0; g < generations; g++) {
                    try {
                        barrier.await(5, TimeUnit.SECONDS);
                        visits[index]++;
                        sums[index] += index * 10 + g;
                    } catch (InterruptedException e) {
                        failed[index]++;
                    } catch (BrokenBarrierException e) {
                        failed[index] += 10;
                    } catch (TimeoutException e) {
                        failed[index] += 100;
                    }
                }
            });
        }
        for (Thread t : threads) {
            t.start();
        }
        joinAll(threads);
        ii("cbl.parties", barrier.getParties());
        ii("cbl.generations", generations);
        int visitTotal = 0;
        int failTotal = 0;
        long sumTotal = 0;
        for (int id = 0; id < parties; id++) {
            visitTotal += visits[id];
            failTotal += failed[id];
            sumTotal += sums[id];
        }
        for (int id = 0; id < parties; id++) {
            ii("cbl.visits." + id, visits[id]);
            ii("cbl.sum." + id, sums[id]);
        }
        ii("cbl.visitTotal", visitTotal);
        ii("cbl.visitTotalExact", visitTotal == parties * generations ? 1 : 0);
        ii("cbl.failTotal", failTotal);
        ii("cbl.sumTotal", sumTotal);
        long expected = 0;
        for (int id = 0; id < parties; id++) {
            for (int g = 0; g < generations; g++) {
                expected += id * 10 + g;
            }
        }
        ii("cbl.sumExact", sumTotal == expected ? 1 : 0);
        ii("cbl.actionCount", actions.get());
        ii("cbl.actionCountExact", actions.get() == generations ? 1 : 0);
        bl("cbl.broken", barrier.isBroken());
        ii("cbl.waitingAfterJoin", barrier.getNumberWaiting());
    }

    static void brokenBarrier() throws Exception {
        CyclicBarrier barrier = new CyclicBarrier(2);
        bl("cbb.notBroken", !barrier.isBroken());
        ii("cbb.parties", barrier.getParties());
        ii("cbb.waitingNone", barrier.getNumberWaiting());
        // A barrier that never fills up breaks itself when the await times
        // out, so the exception is the subject here.
        try {
            barrier.await(20, TimeUnit.MILLISECONDS);
            str("cbb.awaitAlone", "no exception");
        } catch (TimeoutException e) {
            err("cbb.awaitAlone", e);
        } catch (BrokenBarrierException e) {
            err("cbb.awaitAlone", e);
        }
        bl("cbb.brokenAfterTimeout", barrier.isBroken());
        try {
            barrier.await(20, TimeUnit.MILLISECONDS);
            str("cbb.awaitAfterTimeout", "no exception");
        } catch (BrokenBarrierException e) {
            err("cbb.awaitAfterTimeout", e);
        } catch (TimeoutException e) {
            err("cbb.awaitAfterTimeout", e);
        }
        barrier.reset();
        bl("cbb.resetClearsBroken", !barrier.isBroken());
        ii("cbb.partiesAfterReset", barrier.getParties());
        // Two threads wait on one barrier, one of them gives up early. The
        // barrier breaks, so the other one sees a BrokenBarrierException.
        CyclicBarrier twoParties = new CyclicBarrier(2);
        String[] first = new String[1];
        String[] second = new String[1];
        Thread early = new Thread(() -> {
            try {
                twoParties.await(20, TimeUnit.MILLISECONDS);
                first[0] = "returned";
            } catch (TimeoutException e) {
                first[0] = e.getClass().getName();
            } catch (InterruptedException e) {
                first[0] = e.getClass().getName();
            } catch (BrokenBarrierException e) {
                first[0] = e.getClass().getName();
            }
        });
        Thread late = new Thread(() -> {
            try {
                twoParties.await(5, TimeUnit.SECONDS);
                second[0] = "returned";
            } catch (TimeoutException e) {
                second[0] = e.getClass().getName();
            } catch (InterruptedException e) {
                second[0] = e.getClass().getName();
            } catch (BrokenBarrierException e) {
                second[0] = e.getClass().getName();
            }
        });
        early.start();
        late.start();
        early.join(5000);
        late.join(5000);
        str("cbb.earlyParty", String.valueOf(first[0]));
        str("cbb.lateParty", String.valueOf(second[0]));
        bl("cbb.brokenByTimeout", twoParties.isBroken());
        CyclicBarrier withAction = new CyclicBarrier(3, () -> {
        });
        try {
            withAction.await(20, TimeUnit.MILLISECONDS);
            str("cbb.awaitWithAction", "no exception");
        } catch (TimeoutException e) {
            err("cbb.awaitWithAction", e);
        } catch (BrokenBarrierException e) {
            err("cbb.awaitWithAction", e);
        }
        bl("cbb.actionBarrierBroken", withAction.isBroken());
    }

    static void barrierActionFails() throws Exception {
        int parties = 3;
        AtomicInteger actionRuns = new AtomicInteger();
        CyclicBarrier barrier = new CyclicBarrier(parties, () -> {
            actionRuns.incrementAndGet();
            throw new IllegalStateException("action failed");
        });
        String[] caught = new String[parties];
        Thread[] threads = new Thread[parties];
        for (int id = 0; id < parties; id++) {
            final int index = id;
            threads[id] = new Thread(() -> {
                try {
                    barrier.await(5, TimeUnit.SECONDS);
                    caught[index] = "returned";
                } catch (Exception e) {
                    caught[index] = e.getClass().getName() + " " + e.getMessage();
                }
            });
        }
        for (Thread t : threads) {
            t.start();
        }
        joinAll(threads);
        // The party that runs the action sees its exception, the other parties
        // see a BrokenBarrierException. Which party runs it is not known, so
        // the results are counted and sorted instead of printed per index.
        int brokenCount = 0;
        int actionFailures = 0;
        List<String> seen = new ArrayList<>();
        for (int id = 0; id < parties; id++) {
            seen.add(String.valueOf(caught[id]));
            if (caught[id] != null
                    && caught[id].startsWith("java.util.concurrent.BrokenBarrierException")) {
                brokenCount++;
            }
            if (caught[id] != null && caught[id].startsWith("java.lang.IllegalStateException")) {
                actionFailures++;
            }
        }
        Collections.sort(seen);
        str("cba.caughtSorted", seen.toString());
        ii("cba.brokenCount", brokenCount);
        ii("cba.brokenCountExact", brokenCount == parties - 1 ? 1 : 0);
        ii("cba.actionFailures", actionFailures);
        ii("cba.actionFailuresExact", actionFailures == 1 ? 1 : 0);
        ii("cba.actionRuns", actionRuns.get());
        bl("cba.isBroken", barrier.isBroken());
    }

    static void semaphoreState() throws InterruptedException {
        Semaphore semaphore = new Semaphore(2, true);
        bl("sem.isFair", semaphore.isFair());
        ii("sem.available", semaphore.availablePermits());
        bl("sem.tryAcquireFirst", semaphore.tryAcquire());
        bl("sem.tryAcquireSecond", semaphore.tryAcquire());
        bl("sem.tryAcquireThird", semaphore.tryAcquire());
        bl("sem.tryAcquireTimeout", semaphore.tryAcquire(1, 20, TimeUnit.MILLISECONDS));
        ii("sem.availableAfterFail", semaphore.availablePermits());
        semaphore.release();
        semaphore.release();
        semaphore.release();
        ii("sem.availableAfterRelease", semaphore.availablePermits());
        ConcPhaserSemaphore reducing = new ConcPhaserSemaphore(4);
        reducing.shrink(2);
        ii("sem.availableAfterReduce", reducing.availablePermits());
        semaphore.acquireUninterruptibly();
        ii("sem.availableAfterAcquire", semaphore.availablePermits());
        bl("sem.hasQueuedThreads", semaphore.hasQueuedThreads());
        int drained = semaphore.drainPermits();
        ii("sem.drained", drained);
        ii("sem.availableAfterDrain", semaphore.availablePermits());
        semaphore.release(5);
        ii("sem.availableAfterBulkRelease", semaphore.availablePermits());
        bl("sem.hasQueuedAfterBulk", semaphore.hasQueuedThreads());
        ConcPhaserUnfair.run();
        bl("sem.unfairIsFair", ConcPhaserUnfair.create().isFair());
    }

    // A small holder that builds a semaphore, so the unfair case can be checked
    // without a second class in the file.
    // reducePermits is protected, so a subclass of the JDK class exposes it for
    // the test.
    static final class ConcPhaserSemaphore extends Semaphore {
        ConcPhaserSemaphore(int permits) {
            super(permits);
        }

        void shrink(int n) {
            reducePermits(n);
        }
    }

    static final class ConcPhaserUnfair {
        static Semaphore create() {
            return new Semaphore(4, false);
        }

        static void run() {
            Semaphore s = create();
            s.acquireUninterruptibly(3);
            ii("sem.unfairHeld", 4 - s.availablePermits());
            s.release(3);
        }
    }

    static void semaphoreContended(boolean fair, String label) throws Exception {
        int permits = 3;
        int rounds = 40;
        Semaphore semaphore = new Semaphore(permits, fair);
        int[] holds = new int[WORKERS];
        long[] sums = new long[WORKERS];
        int[] failures = new int[WORKERS];
        AtomicInteger acquired = new AtomicInteger();
        Thread[] threads = new Thread[WORKERS];
        for (int id = 0; id < WORKERS; id++) {
            final int index = id;
            threads[id] = new Thread(() -> {
                for (int r = 0; r < rounds; r++) {
                    try {
                        semaphore.acquire();
                        acquired.incrementAndGet();
                        holds[index]++;
                        sums[index] += valueOf(index, r);
                        long v = valueOf(index, r) * 3L;
                        semaphore.release();
                        if (v % 7 == 0) {
                            failures[index]++;
                        }
                    } catch (InterruptedException e) {
                        failures[index] += 100;
                    }
                }
            });
        }
        for (Thread t : threads) {
            t.start();
        }
        joinAll(threads);
        int holdTotal = 0;
        long sumTotal = 0;
        int failTotal = 0;
        List<Integer> order = new ArrayList<>();
        for (int id = 0; id < WORKERS; id++) {
            holdTotal += holds[id];
            sumTotal += sums[id];
            failTotal += failures[id];
        }
        for (int id = 0; id < WORKERS; id++) {
            if (holds[id] == rounds) {
                order.add(id);
            }
        }
        ii(label + ".acquired", acquired.get());
        ii(label + ".acquiredExact", acquired.get() == WORKERS * rounds ? 1 : 0);
        ii(label + ".holdTotal", holdTotal);
        ii(label + ".holdTotalExact", holdTotal == WORKERS * rounds ? 1 : 0);
        ii(label + ".sum", sumTotal);
        long expected = 0;
        for (int id = 0; id < WORKERS; id++) {
            for (int r = 0; r < rounds; r++) {
                expected += valueOf(id, r);
            }
        }
        ii(label + ".sumExact", sumTotal == expected ? 1 : 0);
        ii(label + ".failTotal", failTotal);
        ii(label + ".availablePermits", semaphore.availablePermits());
        ii(label + ".availableExact", semaphore.availablePermits() == permits ? 1 : 0);
        ii(label + ".queueLength", semaphore.getQueueLength());
        bl(label + ".noQueuedThreads", !semaphore.hasQueuedThreads());
        bl(label + ".fair", semaphore.isFair() == fair);
        str(label + ".completedThreads", order.toString());
        int drained = semaphore.drainPermits();
        ii(label + ".drained", drained);
        ii(label + ".availableAfterDrain", semaphore.availablePermits());
    }

    static void exchanger() throws Exception {
        Exchanger<Long> exchange = new Exchanger<>();
        int rounds = 20;
        long[] sentA = new long[1];
        long[] receivedA = new long[1];
        long[] sentB = new long[1];
        long[] receivedB = new long[1];
        int[] failures = new int[2];
        Thread a = new Thread(() -> {
            long sent = 0;
            long received = 0;
            try {
                for (int r = 0; r < rounds; r++) {
                    long mine = valueOf(0, r);
                    long theirs = exchange.exchange(mine, 5, TimeUnit.SECONDS);
                    sent += mine;
                    received += theirs;
                }
            } catch (InterruptedException e) {
                failures[0]++;
            } catch (TimeoutException e) {
                failures[0] += 100;
            }
            sentA[0] = sent;
            receivedA[0] = received;
        });
        Thread b = new Thread(() -> {
            long sent = 0;
            long received = 0;
            try {
                for (int r = 0; r < rounds; r++) {
                    long mine = valueOf(1, r);
                    long theirs = exchange.exchange(mine, 5, TimeUnit.SECONDS);
                    sent += mine;
                    received += theirs;
                }
            } catch (InterruptedException e) {
                failures[1]++;
            } catch (TimeoutException e) {
                failures[1] += 100;
            }
            sentB[0] = sent;
            receivedB[0] = received;
        });
        a.start();
        b.start();
        joinAll(new Thread[] {a, b});
        long expectedA = 0;
        long expectedB = 0;
        for (int r = 0; r < rounds; r++) {
            expectedA += valueOf(1, r);
            expectedB += valueOf(0, r);
        }
        ii("exc.aSent", sentA[0]);
        ii("exc.aReceived", receivedA[0]);
        ii("exc.aReceivedExact", receivedA[0] == expectedA ? 1 : 0);
        ii("exc.bSent", sentB[0]);
        ii("exc.bReceived", receivedB[0]);
        ii("exc.bReceivedExact", receivedB[0] == expectedB ? 1 : 0);
        ii("exc.failures", failures[0] + failures[1]);
        bl("exc.noFailures", failures[0] + failures[1] == 0);
        bl("exc.sentMatchReceived", sentA[0] == receivedB[0] && sentB[0] == receivedA[0]);
        // One thread alone waits in an exchange and gives up.
        Exchanger<Object> single = new Exchanger<>();
        try {
            single.exchange("value", 20, TimeUnit.MILLISECONDS);
            str("exc.timeout", "no exception");
        } catch (TimeoutException e) {
            err("exc.timeout", e);
        } catch (InterruptedException e) {
            err("exc.timeout", e);
        }
        // The two parties exchange values of different types.
        Exchanger<Object> mixed = new Exchanger<>();
        Object[] gotA = new Object[1];
        Object[] gotB = new Object[1];
        Thread mixedA = new Thread(() -> {
            try {
                gotA[0] = mixed.exchange(42L);
            } catch (InterruptedException e) {
                gotA[0] = "interrupted";
            }
        });
        Thread mixedB = new Thread(() -> {
            try {
                gotB[0] = mixed.exchange("text");
            } catch (InterruptedException e) {
                gotB[0] = "interrupted";
            }
        });
        mixedA.start();
        mixedB.start();
        joinAll(new Thread[] {mixedA, mixedB});
        str("exc.mixedFromA", String.valueOf(gotA[0]));
        str("exc.mixedFromB", String.valueOf(gotB[0]));
        bl("exc.mixedTypes", gotA[0] instanceof Long && "text".equals(gotB[0]));
    }

    static void phaserRounds(int parties, int rounds) throws Exception {
        Phaser phaser = new Phaser(parties);
        ii("phs" + parties + ".initialParties", phaser.getRegisteredParties());
        int[][] phases = new int[parties][rounds];
        long[] sums = new long[parties];
        int[] bad = new int[parties];
        Thread[] threads = new Thread[parties];
        for (int id = 0; id < parties; id++) {
            final int index = id;
            threads[id] = new Thread(() -> {
                for (int r = 0; r < rounds; r++) {
                    int phase = phaser.arriveAndAwaitAdvance();
                    phases[index][r] = phase;
                    sums[index] += valueOf(index, r);
                    if (phase != r) {
                        bad[index]++;
                    }
                }
                phaser.arriveAndDeregister();
            });
        }
        for (Thread t : threads) {
            t.start();
        }
        joinAll(threads);
        int badTotal = 0;
        long sumTotal = 0;
        for (int id = 0; id < parties; id++) {
            badTotal += bad[id];
            sumTotal += sums[id];
            ii("phs" + parties + ".sum." + id, sums[id]);
        }
        long expected = 0;
        for (int id = 0; id < parties; id++) {
            for (int r = 0; r < rounds; r++) {
                expected += valueOf(id, r);
            }
        }
        ii("phs" + parties + ".bad", badTotal);
        ii("phs" + parties + ".badExact", badTotal == 0 ? 1 : 0);
        ii("phs" + parties + ".sum", sumTotal);
        ii("phs" + parties + ".sumExact", sumTotal == expected ? 1 : 0);
        ii("phs" + parties + ".phase", phaser.getPhase());
        ii("phs" + parties + ".phaseExact", phaser.getPhase() == rounds ? 1 : 0);
        ii("phs" + parties + ".registeredAfter", phaser.getRegisteredParties());
        bl("phs" + parties + ".terminated", phaser.isTerminated());
    }

    // Workers leave the phaser at different times, so the registered parties
    // shrink while the rounds go on. Every worker still sees the same phase
    // indexes, because a phase only ends when the parties that are left arrive.
    static void phaserLeaving(int workers, int rounds) throws Exception {
        Phaser phaser = new Phaser(workers);
        int[][] phases = new int[workers][rounds];
        int[] roundsRun = new int[workers];
        long[] sums = new long[workers];
        int[] bad = new int[workers];
        Thread[] threads = new Thread[workers];
        for (int id = 0; id < workers; id++) {
            final int index = id;
            final int own = rounds - index % 3;
            threads[id] = new Thread(() -> {
                for (int r = 0; r < own; r++) {
                    int phase = phaser.arriveAndAwaitAdvance();
                    phases[index][r] = phase;
                    roundsRun[index] = r + 1;
                    sums[index] += valueOf(index, r);
                    if (phase != r) {
                        bad[index]++;
                    }
                }
                phaser.arriveAndDeregister();
            });
        }
        for (Thread t : threads) {
            t.start();
        }
        joinAll(threads);
        int badTotal = 0;
        long sumTotal = 0;
        int runTotal = 0;
        for (int id = 0; id < workers; id++) {
            badTotal += bad[id];
            sumTotal += sums[id];
            runTotal += roundsRun[id];
            ii("phl.rounds." + id, roundsRun[id]);
        }
        for (int id = 0; id < workers; id++) {
            long expected = 0;
            for (int r = 0; r < roundsRun[id]; r++) {
                expected += valueOf(id, r);
            }
            ii("phl.sum." + id, sums[id]);
            ii("phl.sumExact." + id, sums[id] == expected ? 1 : 0);
        }
        ii("phl.roundsTotal", runTotal);
        ii("phl.bad", badTotal);
        ii("phl.badExact", badTotal == 0 ? 1 : 0);
        ii("phl.sum", sumTotal);
        ii("phl.registeredAfter", phaser.getRegisteredParties());
        bl("phl.terminated", phaser.isTerminated());
        ii("phl.phase", phaser.getPhase());
    }

    static final class ConcPhaserStopping extends Phaser {
        static final int STOP_PHASE = 2;
        final AtomicInteger onAdvanceCalls = new AtomicInteger();

        ConcPhaserStopping(int parties) {
            super(parties);
        }

        protected boolean onAdvance(int phase, int registeredParties) {
            onAdvanceCalls.incrementAndGet();
            return phase + 1 >= STOP_PHASE;
        }
    }

    static void phaserTerminates() throws Exception {
        ConcPhaserStopping stopping = new ConcPhaserStopping(3);
        int[] seen = new int[3];
        Thread[] threads = new Thread[2];
        for (int id = 0; id < 2; id++) {
            final int index = id;
            threads[id] = new Thread(() -> {
                for (int r = 0; r < 5; r++) {
                    seen[index] = stopping.arriveAndAwaitAdvance();
                }
            });
        }
        for (Thread t : threads) {
            t.start();
        }
        for (int r = 0; r < 5; r++) {
            seen[2] = stopping.arriveAndAwaitAdvance();
        }
        joinAll(threads);
        ii("pha.onAdvanceCalls", stopping.onAdvanceCalls.get());
        ii("pha.phase", stopping.getPhase());
        bl("pha.terminated", stopping.isTerminated());
        int afterTermination = stopping.arrive();
        ii("pha.arriveAfterTerminate", afterTermination);
        for (int id = 0; id < 3; id++) {
            ii("pha.stoppingSeen." + id, seen[id]);
        }
        Phaser single = new Phaser(1);
        for (int i = 0; i < 4; i++) {
            ii("pha.arrive" + i, single.arrive());
        }
        ii("pha.singlePhase", single.getPhase());
        bl("pha.singleTerminated", single.isTerminated());
        single.register();
        ii("pha.afterRegister", single.getRegisteredParties());
        ii("pha.arriveAfterRegister", single.arrive());
        single.arriveAndDeregister();
        single.arriveAndDeregister();
        bl("pha.terminatedAfterDeregister", single.isTerminated());
        Phaser bulk = new Phaser(2);
        ii("pha.bulkFirstIndex", bulk.bulkRegister(5));
        ii("pha.bulkParties", bulk.getRegisteredParties());
        for (int i = 0; i < 7; i++) {
            bulk.arriveAndDeregister();
        }
        ii("pha.bulkRegisteredAfter", bulk.getRegisteredParties());
        bl("pha.bulkTerminated", bulk.isTerminated());
        Phaser arrived = new Phaser(2);
        int[] arrivals = new int[4];
        for (int i = 0; i < 4; i++) {
            arrivals[i] = arrived.arrive();
        }
        for (int i = 0; i < 4; i++) {
            ii("pha.arrivals." + i, arrivals[i]);
        }
        ii("pha.arrivedPhase", arrived.getPhase());
        ii("pha.arrivedParties", arrived.getRegisteredParties());
        ii("pha.arrivedArrived", arrived.getArrivedParties());
        ii("pha.arrivedUnarrived", arrived.getUnarrivedParties());
        ii("pha.arrivedArrive", arrived.arrive());
        arrived.arriveAndDeregister();
        arrived.arriveAndDeregister();
        bl("pha.arrivedTerminated", arrived.isTerminated());
    }
}