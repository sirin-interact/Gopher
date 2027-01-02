// Locks, conditions and synchronizers. Threads communicate through futures so
// that the printed order never depends on scheduling.
import java.util.Arrays;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.CyclicBarrier;
import java.util.concurrent.Exchanger;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.Phaser;
import java.util.concurrent.Semaphore;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.locks.Condition;
import java.util.concurrent.locks.ReentrantLock;
import java.util.concurrent.locks.ReentrantReadWriteLock;
import java.util.concurrent.locks.StampedLock;

public class Locks {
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

    public static void main(String[] args) throws Exception {
        ExecutorService pool = Executors.newFixedThreadPool(3);
        try {
            reentrantBasics();
            conditionHandoff(pool);
            interruptedLock(pool);
            readWriteLocks();
            stampedLocks();
            semaphores();
            latchesAndBarriers(pool);
            phasers();
            exchangers(pool);
        } finally {
            pool.shutdown();
        }
    }

    static void reentrantBasics() {
        ReentrantLock fair = new ReentrantLock(true);
        ReentrantLock plain = new ReentrantLock(false);
        bl("lock.fair.isFair", fair.isFair());
        bl("lock.plain.isFair", plain.isFair());
        bl("lock.isLocked.initial", plain.isLocked());
        plain.lock();
        plain.lock();
        ii("lock.holdCount", plain.getHoldCount());
        bl("lock.heldByThread", plain.isHeldByCurrentThread());
        bl("lock.isLocked", plain.isLocked());
        bl("lock.tryLock.held", plain.tryLock());
        plain.unlock();
        plain.unlock();
        bl("lock.isLocked.after", plain.isLocked());
        bl("lock.heldByThread.after", plain.isHeldByCurrentThread());
    }

    // Producer and consumer share one slot; both partial sums are fixed even
    // though the handovers may happen in any order.
    static void conditionHandoff(ExecutorService pool) throws Exception {
        ReentrantLock lock = new ReentrantLock();
        Condition notEmpty = lock.newCondition();
        int[] slot = {-1};
        boolean[] filled = {false};
        int[] produceSum = new int[1];
        int[] consumeSum = new int[1];
        int[] produceCount = new int[1];
        int[] consumeCount = new int[1];
        Future<String> consumer = pool.submit(() -> {
            lock.lock();
            try {
                for (int i = 0; i < 5; i++) {
                    while (!filled[0]) {
                        notEmpty.await();
                    }
                    consumeSum[0] += slot[0];
                    consumeCount[0]++;
                    slot[0] = -1;
                    filled[0] = false;
                    notEmpty.signal();
                }
                return "consumer done";
            } finally {
                lock.unlock();
            }
        });
        // Give the consumer time to park before producing, otherwise signalAll
        // could be missed. Both outcomes are still correct because the loop
        // rechecks the predicate.
        Future<String> producer = pool.submit(() -> {
            lock.lock();
            try {
                for (int v = 0; v < 5; v++) {
                    while (filled[0]) {
                        notEmpty.await();
                    }
                    slot[0] = v;
                    filled[0] = true;
                    produceSum[0] += v;
                    produceCount[0]++;
                    notEmpty.signalAll();
                }
                return "producer done";
            } finally {
                lock.unlock();
            }
        });
        str("cond.consumer", consumer.get());
        str("cond.producer", producer.get());
        ii("cond.produceSum", produceSum[0]);
        ii("cond.consumeSum", consumeSum[0]);
        ii("cond.produceCount", produceCount[0]);
        ii("cond.consumeCount", consumeCount[0]);

        ReentrantLock cl = new ReentrantLock();
        Condition c = cl.newCondition();
        int[] seen = new int[2];
        Future<String> waiter = pool.submit(() -> {
            cl.lock();
            try {
                while (seen[0] == 0) {
                    c.awaitUninterruptibly();
                }
                seen[1] = 7;
                return "waiter saw " + seen[0];
            } finally {
                cl.unlock();
            }
        });
        Future<String> nuder = pool.submit(() -> {
            cl.lock();
            try {
                seen[0] = 5;
                c.signalAll();
                return "nuder set " + seen[0];
            } finally {
                cl.unlock();
            }
        });
        str("cond.nuder", nuder.get());
        str("cond.waiter", waiter.get());
        ii("cond.waiterValue", seen[1]);
    }

    static void interruptedLock(ExecutorService pool) throws Exception {
        ReentrantLock lock = new ReentrantLock();
        lock.lock();
        Future<String> f = pool.submit(() -> {
            // The interrupt flag is set before the lock is attempted, so
            // lockInterruptibly must throw without blocking.
            Thread.currentThread().interrupt();
            try {
                lock.lockInterruptibly();
                return "locked";
            } catch (InterruptedException e) {
                return e.getClass().getName() + " " + e.getMessage();
            }
        });
        str("lock.interruptibly", f.get());
        lock.unlock();
    }

    static void readWriteLocks() {
        ReentrantReadWriteLock rw = new ReentrantReadWriteLock();
        ReentrantReadWriteLock fair = new ReentrantReadWriteLock(true);
        bl("rw.unfair.isFair", rw.isFair());
        bl("rw.fair.isFair", fair.isFair());
        rw.readLock().lock();
        rw.readLock().lock();
        ii("rw.readHoldCount", rw.getReadHoldCount());
        ii("rw.readLockCount", rw.getReadLockCount());
        bl("rw.isWriteLocked", rw.isWriteLocked());
        rw.readLock().unlock();
        rw.readLock().unlock();
        ii("rw.readLockCount.after", rw.getReadLockCount());
        rw.writeLock().lock();
        rw.readLock().lock();
        bl("rw.writeHeldWhileRead", rw.isWriteLocked());
        ii("rw.writeHoldCount", rw.getWriteHoldCount());
        bl("rw.tryWriteLock.reentrant", rw.writeLock().tryLock());
        rw.writeLock().unlock();
        rw.readLock().unlock();
        rw.writeLock().lock();
        bl("rw.upgradeFromWrite", rw.writeLock().tryLock());
        rw.writeLock().unlock();
        rw.writeLock().lock();
        rw.readLock().lock();
        rw.writeLock().unlock();
        bl("rw.writeReleasedAfterDowngrade", !rw.isWriteLocked());
        ii("rw.readHeldAfterDowngrade", rw.getReadLockCount());
        rw.readLock().unlock();
    }

    static void stampedLocks() {
        StampedLock sl = new StampedLock();
        long optimistic = sl.tryOptimisticRead();
        ii("stamped.optimisticNonzero", optimistic != 0 ? 1 : 0);
        bl("stamped.validate.clean", sl.validate(optimistic));
        sl.writeLock();
        bl("stamped.tryUnlockWrite", sl.tryUnlockWrite());
        bl("stamped.tryUnlockWrite.again", sl.tryUnlockWrite());
        long read = sl.readLock();
        long converted = sl.tryConvertToWriteLock(read);
        bl("stamped.convertFromRead", converted != 0);
        sl.unlockWrite(converted);
        bl("stamped.tryConvertFromFree", sl.tryConvertToWriteLock(0) != 0);
        long read2 = sl.readLock();
        long toRead = sl.tryConvertToReadLock(read2);
        bl("stamped.convertReadToRead", toRead != 0);
        sl.unlockRead(toRead);
        long r3 = sl.readLock();
        bl("stamped.tryUnlockRead", sl.tryUnlockRead());
        bl("stamped.tryUnlockRead.again", sl.tryUnlockRead());
        long optimistic2 = sl.tryOptimisticRead();
        bl("stamped.validateAfterWrites", sl.validate(optimistic2));
    }

    // reducePermits is protected, so a subclass exposes it.
    static final class LocksSemaphore extends Semaphore {
        LocksSemaphore(int permits) {
            super(permits);
        }

        // reducePermits returns void here, so the effect is read back.
        boolean tryReduce(int reduction) {
            int before = availablePermits();
            reducePermits(reduction);
            return availablePermits() == Math.max(0, before - reduction);
        }
    }

    static void semaphores() throws Exception {
        LocksSemaphore sem = new LocksSemaphore(2);
        ii("sem.available.initial", sem.availablePermits());
        sem.acquire();
        ii("sem.available.one", sem.availablePermits());
        sem.acquire();
        ii("sem.available.zero", sem.availablePermits());
        bl("sem.tryAcquire.empty", sem.tryAcquire());
        bl("sem.tryAcquireTimeout.empty", sem.tryAcquire(50, TimeUnit.MILLISECONDS));
        bl("sem.reduce.beyond", sem.tryReduce(5));
        ii("sem.available.stillZero", sem.availablePermits());
        sem.release();
        sem.release();
        ii("sem.released", sem.availablePermits());
        int drained = sem.drainPermits();
        ii("sem.drained", drained);
        ii("sem.available.drained", sem.availablePermits());
        bl("sem.reduce.one", sem.tryReduce(1));
        ii("sem.available.reduced", sem.availablePermits());
        Semaphore fair = new Semaphore(1, true);
        bl("sem.fair.isFair", fair.isFair());
        bl("sem.fair.tryAcquire", fair.tryAcquire());
        fair.release();
    }

    static void latchesAndBarriers(ExecutorService pool) throws Exception {
        CountDownLatch latch = new CountDownLatch(2);
        ii("latch.count", latch.getCount());
        bl("latch.await.timeoutZero", latch.await(0, TimeUnit.MILLISECONDS));
        CountDownLatch work = new CountDownLatch(2);
        Future<String>[] dec = new Future[2];
        for (int t = 0; t < 2; t++) {
            final int id = t;
            dec[t] = pool.submit(() -> {
                work.countDown();
                return "worker" + id + " down";
            });
        }
        str("latch.worker0", dec[0].get());
        str("latch.worker1", dec[1].get());
        bl("latch.await.done", work.await(5, TimeUnit.SECONDS));
        ii("latch.countAfter", work.getCount());
        work.await();
        bl("latch.awaitAgainOnEmpty", work.getCount() == 0);

        AtomicInteger actions = new AtomicInteger();
        CyclicBarrier barrier = new CyclicBarrier(3, actions::incrementAndGet);
        ii("barrier.parties", barrier.getParties());
        int[] arrival = new int[3];
        Future<String>[] jobs = new Future[3];
        for (int t = 0; t < 3; t++) {
            final int id = t;
            jobs[t] = pool.submit(() -> {
                arrival[id] = barrier.await();
                return "arrived" + id;
            });
        }
        for (Future<String> j : jobs) {
            str("barrier.thread", j.get());
        }
        Arrays.sort(arrival);
        ii("barrier.arrivalSum", arrival[0] + arrival[1] + arrival[2]);
        ii("barrier.waitingAfterCycle", barrier.getNumberWaiting());
        ii("barrier.actions", actions.get());
        int[] second = new int[3];
        for (int t = 0; t < 3; t++) {
            final int id = t;
            jobs[t] = pool.submit(() -> {
                second[id] = barrier.await();
                return "arrived2";
            });
        }
        for (Future<String> j : jobs) {
            j.get();
        }
        Arrays.sort(second);
        ii("barrier.secondCycleSum", second[0] + second[1] + second[2]);
        ii("barrier.actionsTotal", actions.get());

        // Two of three parties arrive, so the main thread must time out and
        // break the barrier, and the parked thread must see the break.
        CyclicBarrier broken = new CyclicBarrier(3);
        Future<String> parked = pool.submit(() -> {
            try {
                broken.await();
                return "passed";
            } catch (Throwable t) {
                return t.getClass().getName() + " " + t.getMessage();
            }
        });
        try {
            broken.await(100, TimeUnit.MILLISECONDS);
            str("barrier.brokenAwait", "no exception");
        } catch (Throwable t) {
            err("barrier.brokenAwait", t);
        }
        str("barrier.parkedAfterBreak", parked.get());
        bl("barrier.isBroken", broken.isBroken());
        broken.reset();
        bl("barrier.afterReset", broken.isBroken());
        try {
            broken.await(100, TimeUnit.MILLISECONDS);
            str("barrier.timeoutAwait", "no exception");
        } catch (Throwable t) {
            err("barrier.timeoutAwait", t);
        }
    }

    static void phasers() {
        Phaser ph = new Phaser(1);
        ii("phaser.phase.initial", ph.getPhase());
        ii("phaser.parties.initial", ph.getRegisteredParties());
        ph.register();
        ph.register();
        ii("phaser.parties", ph.getRegisteredParties());
        ii("phaser.arriveAndDeregisterPhase", ph.arriveAndDeregister());
        ii("phaser.arrivedAfterDeregister", ph.getArrivedParties());
        ph.arrive();
        ph.arrive();
        ii("phaser.phaseAfterArrivals", ph.getPhase());
        ph.bulkRegister(3);
        ii("phaser.partiesAfterBulk", ph.getRegisteredParties());
        for (int i = 0; i < 5; i++) {
            ph.arrive();
        }
        ii("phaser.phaseAfterBulkArrivals", ph.getPhase());
        for (int i = 0; i < 5; i++) {
            ph.arriveAndDeregister();
        }
        bl("phaser.terminated", ph.isTerminated());
        ii("phaser.afterTerminated", ph.arriveAndDeregister());

        LocksPhaser custom = new LocksPhaser(1);
        ii("phaser.onAdvanceResult", custom.arriveAndAwaitAdvance());
        bl("phaser.customTerminated", custom.isTerminated());
        ii("phaser.afterTerminated", custom.arriveAndDeregister());
    }

    // Ends every phase at once, which makes the return values deterministic.
    static final class LocksPhaser extends Phaser {
        LocksPhaser(int parties) {
            super(parties);
        }

        @Override
        protected boolean onAdvance(int phase, int registeredParties) {
            return registeredParties == 1;
        }
    }

    static void exchangers(ExecutorService pool) throws Exception {
        Exchanger<String> ex = new Exchanger<>();
        String[] received = new String[2];
        @SuppressWarnings("unchecked")
        Future<String>[] jobs = new Future[2];
        for (int t = 0; t < 2; t++) {
            final int id = t;
            jobs[t] = pool.submit(() -> {
                received[id] = ex.exchange("from" + id);
                return "sent" + id;
            });
        }
        str("ex.sent0", jobs[0].get());
        str("ex.sent1", jobs[1].get());
        str("ex.received0", received[0]);
        str("ex.received1", received[1]);
        Exchanger<String> solo = new Exchanger<>();
        try {
            str("ex.timeoutAlone", String.valueOf(solo.exchange("alone", 50, TimeUnit.MILLISECONDS)));
        } catch (Throwable t) {
            err("ex.timeoutAlone", t);
        }
        try {
            str("ex.timeoutAgain", String.valueOf(solo.exchange("again", 50, TimeUnit.MILLISECONDS)));
        } catch (Throwable t) {
            err("ex.timeoutAgain", t);
        }
    }
}