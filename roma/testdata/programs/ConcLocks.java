// Locks, conditions, monitors and interrupts under several threads. Values are
// written by their owner thread and printed by the main thread after join, so
// no line depends on scheduling.
import java.util.Arrays;
import java.util.Locale;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.locks.Condition;
import java.util.concurrent.locks.LockSupport;
import java.util.concurrent.locks.ReentrantLock;
import java.util.concurrent.locks.ReentrantReadWriteLock;
import java.util.concurrent.locks.StampedLock;

public class ConcLocks {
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

    // Which thread took a lock first is not fixed, but their sum is.
    static long sumOf(long[] values) {
        long total = 0;
        for (long v : values) {
            total += v;
        }
        return total;
    }

    static void sum(String label, long[] values) {
        ii(label, sumOf(values));
    }

    static void sorted(String label, long[] values) {
        long[] copy = values.clone();
        Arrays.sort(copy);
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < copy.length; i++) {
            if (i > 0) {
                sb.append(' ');
            }
            sb.append(String.format(Locale.ROOT, "%d", copy[i]));
        }
        str(label, sb.toString());
    }

    public static void main(String[] args) throws Exception {
        ExecutorService pool = Executors.newFixedThreadPool(4);
        try {
            fairOrder();
            tryLocks(pool);
            interruptibly(pool);
            readWriteDowngrade();
            stampedLock();
            parking();
            syncRecursion();
            waitsAndNotify();
            illegalMonitorState();
        } finally {
            pool.shutdown();
        }
    }

    // Two producers fill a bounded buffer that two consumers drain. Values and
    // counts are fixed even though the handovers may interleave.
    static void conditions(ExecutorService pool) throws Exception {
        ReentrantLock lock = new ReentrantLock();
        Condition notEmpty = lock.newCondition();
        Condition notFull = lock.newCondition();
        // Buffer indices are written by whichever thread holds the lock.
        int[] buffer = new int[4];
        int[] head = {0};
        int[] tail = {0};
        int[] size = {0};
        long[] produced = new long[2];
        long[] consumed = new long[2];
        long[] made = new long[2];
        long[] taken = new long[2];
        Future<?>[] jobs = new Future<?>[4];
        for (int p = 0; p < 2; p++) {
            final int id = p;
            jobs[p] = pool.submit(() -> {
                for (int n = 0; n < 20; n++) {
                    int v = id * 20 + n;
                    lock.lock();
                    try {
                        while (size[0] == buffer.length) {
                            notFull.await();
                        }
                        buffer[tail[0]] = v;
                        tail[0] = (tail[0] + 1) % buffer.length;
                        size[0]++;
                        produced[id] += v;
                        made[id]++;
                        notEmpty.signalAll();
                    } finally {
                        lock.unlock();
                    }
                }
                return null;
            });
        }
        for (int c = 0; c < 2; c++) {
            final int id = c;
            jobs[2 + c] = pool.submit(() -> {
                for (int n = 0; n < 20; n++) {
                    lock.lock();
                    try {
                        while (size[0] == 0) {
                            notEmpty.await();
                        }
                        consumed[id] += buffer[head[0]];
                        head[0] = (head[0] + 1) % buffer.length;
                        size[0]--;
                        taken[id]++;
                        notFull.signalAll();
                    } finally {
                        lock.unlock();
                    }
                }
                return null;
            });
        }
        for (Future<?> j : jobs) {
            j.get();
        }
        sum("cond.producedSum", produced);
        sum("cond.consumedSum", consumed);
        sum("cond.producedCount", made);
        sum("cond.consumedCount", taken);
        bl("cond.producedEqualsConsumed", sumOf(produced) == sumOf(consumed));
        ii("cond.bufferLeft", size[0]);
    }

    static void fairness(ExecutorService pool) throws Exception {
        ReentrantLock fair = new ReentrantLock(true);
        ReentrantLock unfair = new ReentrantLock(false);
        bl("fair.isFair", fair.isFair());
        bl("unfair.isFair", unfair.isFair());
        long[] work = new long[4];
        long[] queueLengths = new long[4];
        CountDownLatch ready = new CountDownLatch(4);
        AtomicInteger acquisitions = new AtomicInteger();
        Future<?>[] jobs = new Future<?>[4];
        for (int id = 0; id < 4; id++) {
            final int i = id;
            jobs[id] = pool.submit(() -> {
                ReentrantLock lock = i % 2 == 0 ? fair : unfair;
                ready.countDown();
                for (int round = 0; round < 40; round++) {
                    lock.lock();
                    try {
                        if (round == 0) {
                            queueLengths[i] = lock.getQueueLength();
                        }
                        acquisitions.incrementAndGet();
                        for (int k = 0; k < 20; k++) {
                            work[i] += k;
                        }
                    } finally {
                        lock.unlock();
                    }
                }
                return null;
            });
        }
        ready.await();
        ii("fair.readyCount", ready.getCount());
        for (Future<?> j : jobs) {
            j.get();
        }
        sum("fair.workSum", work);
        sum("fair.queueLengthsSum", queueLengths);
        ii("fair.acquisitions", acquisitions.get());
        bl("fair.idleQueueEmpty", !fair.hasQueuedThreads());
        bl("unfair.idleQueueEmpty", !unfair.hasQueuedThreads());
        Condition probe = fair.newCondition();
        fair.lock();
        bl("fair.hasWaiters", fair.hasWaiters(probe));
        fair.unlock();
    }

    static void tryLocks(ExecutorService pool) throws Exception {
        ReentrantLock lock = new ReentrantLock();
        lock.lock();
        lock.lock();
        ii("trylock.holdCount", lock.getHoldCount());
        bl("trylock.heldByCurrent", lock.isHeldByCurrentThread());
        bl("trylock.isLocked", lock.isLocked());
        Future<String> f = pool.submit(() -> {
            StringBuilder sb = new StringBuilder();
            sb.append("plain=").append(lock.tryLock());
            sb.append(",timeout=").append(lock.tryLock(50, TimeUnit.MILLISECONDS));
            return sb.toString();
        });
        str("trylock.worker", f.get());
        lock.unlock();
        lock.unlock();
        Future<String> released = pool.submit(() -> {
            try {
                lock.lockInterruptibly();
                lock.unlock();
                return "taken";
            } catch (InterruptedException e) {
                return e.getClass().getSimpleName();
            }
        });
        str("trylock.interruptibly", released.get());
        bl("trylock.freeAfter", !lock.isLocked());
        Future<String> free = pool.submit(() -> {
            boolean got = lock.tryLock();
            lock.unlock();
            return got ? "taken" : "refused";
        });
        str("trylock.freeWorker", free.get());
        lock.lock();
        lock.lock();
        lock.unlock();
        ii("trylock.holdCountAfterOne", lock.getHoldCount());
        lock.unlock();
        bl("trylock.selfQueued", lock.hasQueuedThread(Thread.currentThread()));
    }

    static void interruptibly(ExecutorService pool) throws Exception {
        ReentrantLock lock = new ReentrantLock();
        lock.lock();
        Future<String> preSet = pool.submit(() -> {
            Thread.currentThread().interrupt();
            try {
                lock.lockInterruptibly();
                return "acquired";
            } catch (InterruptedException e) {
                return e.getClass().getName() + "|" + Thread.currentThread().isInterrupted();
            }
        });
        str("interruptibly.preSet", preSet.get());
        CountDownLatch aboutToLock = new CountDownLatch(1);
        String[] parked = new String[1];
        Thread worker = new Thread(() -> {
            aboutToLock.countDown();
            try {
                lock.lockInterruptibly();
                parked[0] = "acquired";
                lock.unlock();
            } catch (InterruptedException e) {
                parked[0] = e.getClass().getName() + "|" + Thread.currentThread().isInterrupted();
            }
        });
        worker.start();
        aboutToLock.await();
        // The main thread holds the lock, so the worker can only queue, and an
        // interrupt of a queued thread must throw.
        while (!lock.hasQueuedThreads()) {
            Thread.yield();
        }
        ii("interruptibly.queuedLength", lock.getQueueLength());
        worker.interrupt();
        worker.join();
        str("interruptibly.parked", parked[0]);
        lock.unlock();
        lock.lock();
        lock.lockInterruptibly();
        ii("interruptibly.reentrant", lock.getHoldCount());
        lock.unlock();
        lock.unlock();
    }

    static void readWriteDowngrade() {
        ReentrantReadWriteLock rw = new ReentrantReadWriteLock();
        bl("rw.isFair", rw.isFair());
        bl("rw.writeHeld.none", rw.isWriteLocked());
        rw.writeLock().lock();
        bl("rw.writeHeld", rw.isWriteLocked());
        bl("rw.writeHeldByCurrent", rw.isWriteLockedByCurrentThread());
        ii("rw.writeHoldCount", rw.getWriteHoldCount());
        rw.readLock().lock();
        rw.readLock().lock();
        ii("rw.readLockCount.whileWrite", rw.getReadLockCount());
        ii("rw.readHoldCount", rw.getReadHoldCount());
        rw.writeLock().unlock();
        ii("rw.readLockCount.downgraded", rw.getReadLockCount());
        bl("rw.writeReleased", !rw.isWriteLocked());
        // The read locks are still held, so the upgrade must be refused and
        // the write lock stays free.
        boolean upgraded = rw.writeLock().tryLock();
        bl("rw.writeTryLock.downgraded", upgraded);
        if (upgraded) {
            rw.writeLock().unlock();
        }
        rw.readLock().unlock();
        rw.readLock().unlock();
        ii("rw.readLockCount.after", rw.getReadLockCount());
        rw.writeLock().lock();
        rw.writeLock().lock();
        ii("rw.writeHoldCount.reentrant", rw.getWriteHoldCount());
        rw.writeLock().unlock();
        rw.writeLock().unlock();
        bl("rw.writeTryLockFree", rw.writeLock().tryLock());
        rw.writeLock().unlock();
        ReentrantReadWriteLock fairRw = new ReentrantReadWriteLock(true);
        bl("rw.fairFlag", fairRw.isFair());
        fairRw.readLock().lock();
        ii("rw.fairReadCount", fairRw.getReadLockCount());
        fairRw.readLock().unlock();
        ii("rw.fairReadCountAfter", fairRw.getReadLockCount());
    }

    static void stampedLock() {
        StampedLock sl = new StampedLock();
        long[] value = {0};
        long optimistic = sl.tryOptimisticRead();
        long readValue = value[0];
        bl("stamped.validateInitial", sl.validate(optimistic));
        ii("stamped.initialValue", readValue);
        long stale = sl.tryOptimisticRead();
        long beforeWrite = value[0];
        long writeStamp = sl.writeLock();
        value[0] = 5;
        sl.unlockWrite(writeStamp);
        bl("stamped.validateAfterWrite", sl.validate(stale));
        ii("stamped.staleRead", beforeWrite);
        long fresh = sl.tryOptimisticRead();
        bl("stamped.validateFresh", sl.validate(fresh));
        long asWrite = sl.tryConvertToWriteLock(fresh);
        bl("stamped.convertOptimistic", asWrite != 0);
        sl.unlockWrite(asWrite);
        ii("stamped.afterConvert", value[0]);
        bl("stamped.validateAfterConvert", sl.validate(fresh));
        long read = sl.readLock();
        bl("stamped.readStampNonzero", read != 0);
        long upgraded = sl.tryConvertToWriteLock(read);
        bl("stamped.readToWrite", upgraded != 0);
        sl.unlockWrite(upgraded);
        bl("stamped.tryUnlockWrite", sl.tryUnlockWrite());
        bl("stamped.tryUnlockWrite.again", sl.tryUnlockWrite());
        long r1 = sl.readLock();
        long r2 = sl.readLock();
        long r3 = sl.readLock();
        ii("stamped.readLockCount", sl.getReadLockCount());
        sl.unlockRead(r3);
        sl.unlockRead(r2);
        sl.unlockRead(r1);
        ii("stamped.readLockCountAfter", sl.getReadLockCount());
        bl("stamped.tryUnlockRead.idle", !sl.tryUnlockRead());
        long again = sl.tryOptimisticRead();
        bl("stamped.validateWhenIdle", sl.validate(again));
        bl("stamped.tryLockWhenIdle", sl.tryOptimisticRead() != 0);
    }

    static void parking() throws Exception {
        int[] result = new int[2];
        int[] status = new int[2];
        Thread early = new Thread(() -> {
            LockSupport.park();
            result[0] = 1;
            Thread.currentThread().interrupt();
            LockSupport.park();
            result[1] = Thread.currentThread().isInterrupted() ? 1 : 0;
        });
        Thread interrupted = new Thread(() -> {
            Thread.currentThread().interrupt();
            LockSupport.park();
            status[0] = Thread.currentThread().isInterrupted() ? 1 : 0;
            LockSupport.parkNanos(200000L);
            status[1] = Thread.currentThread().isInterrupted() ? 1 : 0;
        });
        early.start();
        interrupted.start();
        // unpark before the thread parks still leaves one permit behind.
        LockSupport.unpark(early);
        early.join();
        interrupted.join();
        ii("park.earlyReturned", result[0]);
        ii("park.interruptStatusAfterPark", result[1]);
        ii("park.statusClearedByPark", status[0]);
        ii("park.parkNanosStatus", status[1]);
        LockSupport.unpark(Thread.currentThread());
        LockSupport.park(Thread.currentThread());
        bl("park.unparkSelfReturned", true);
        int[] block = new int[1];
        Thread blocked = new Thread(() -> {
            LockSupport.park();
            block[0] = 1;
        });
        blocked.start();
        blocked.interrupt();
        blocked.join();
        ii("park.interruptedWhileParked", block[0]);

        CountDownLatch waiting = new CountDownLatch(1);
        Thread.State[] observed = new Thread.State[1];
        long[] unparked = new long[2];
        Thread[] two = new Thread[2];
        for (int i = 0; i < 2; i++) {
            final int id = i;
            two[i] = new Thread(() -> {
                waiting.countDown();
                LockSupport.park();
                unparked[id] = 1;
            });
        }
        for (Thread t : two) {
            t.start();
        }
        waiting.await();
        // The threads counted down before parking, so they are parked once they
        // left the runnable state.
        while (two[0].getState() == Thread.State.RUNNABLE) {
            Thread.yield();
        }
        observed[0] = two[0].getState();
        for (Thread t : two) {
            LockSupport.unpark(t);
        }
        for (Thread t : two) {
            t.join();
        }
        str("park.parkedState", String.valueOf(observed[0]));
        sum("park.unparkedBoth", unparked);
    }

    // A fair lock serves queued threads first, so the order in which the three
    // threads below take the lock is fixed.
    static void fairOrder() throws Exception {
        ReentrantLock lock = new ReentrantLock(true);
        String[] log = new String[3];
        Thread first = new Thread(() -> {
            lock.lock();
            try {
                log[0] = "first";
            } finally {
                lock.unlock();
            }
        });
        Thread second = new Thread(() -> {
            lock.lock();
            try {
                log[1] = "second";
            } finally {
                lock.unlock();
            }
        });
        lock.lock();
        first.start();
        while (lock.getQueueLength() < 1) {
            Thread.yield();
        }
        ii("fairOrder.queuedFirst", lock.getQueueLength());
        second.start();
        while (lock.getQueueLength() < 2) {
            Thread.yield();
        }
        ii("fairOrder.queuedBoth", lock.getQueueLength());
        lock.unlock();
        lock.lock();
        log[2] = "main";
        lock.unlock();
        first.join();
        second.join();
        str("fairOrder.order", log[0] + "/" + log[1] + "/" + log[2]);
        ii("fairOrder.holdCount", lock.getHoldCount());
    }

    static final class ConcLocksCounter {
        long seen;

        synchronized long recurse(int depth) {
            long v = depth;
            if (depth > 0) {
                v += recurse(depth - 1);
            }
            return v;
        }

        synchronized long nested(Object other, int depth) {
            if (depth == 0) {
                return seen;
            }
            synchronized (other) {
                return nested(other, depth - 1) + depth;
            }
        }
    }

    static void syncRecursion() {
        ConcLocksCounter counter = new ConcLocksCounter();
        counter.seen = 3;
        ii("sync.depth", 4000);
        ii("sync.recurseSum", counter.recurse(4000));
        ii("sync.recurseSum.again", counter.recurse(2000));
        ii("sync.nestedSum", counter.nested(new Object(), 300));
        ii("sync.seenKept", counter.seen);
        ReentrantLock lock = new ReentrantLock();
        lock.lock();
        lock.lock();
        lock.lock();
        ii("holdCount.depth", lock.getHoldCount());
        lock.unlock();
        lock.unlock();
        lock.unlock();
        ii("holdCount.after", lock.getHoldCount());
        bl("holdCount.idle", !lock.isLocked());
    }

    static void waitsAndNotify() throws Exception {
        Object mon = new Object();
        long[] seen = {0};
        long[] observed = new long[3];
        Thread[] waiters = new Thread[3];
        for (int i = 0; i < 3; i++) {
            final int id = i;
            waiters[i] = new Thread(() -> {
                synchronized (mon) {
                    while (seen[0] == 0) {
                        try {
                            mon.wait();
                        } catch (InterruptedException e) {
                            observed[id] = -1;
                        }
                    }
                    observed[id] = seen[0];
                }
            });
        }
        for (Thread t : waiters) {
            t.start();
        }
        Thread notifier = new Thread(() -> {
            synchronized (mon) {
                seen[0] = 17;
                mon.notifyAll();
            }
        });
        notifier.start();
        notifier.join();
        for (Thread t : waiters) {
            t.join();
        }
        sum("wait.observedSum", observed);
        sorted("wait.observed", observed);

        Object timed = new Object();
        long[] timedResult = new long[1];
        long[] timedStatus = new long[1];
        Thread timedThread = new Thread(() -> {
            synchronized (timed) {
                try {
                    timed.wait(20);
                } catch (InterruptedException e) {
                    timedResult[0] = -1;
                }
                timedResult[0] = 0;
                timedStatus[0] = Thread.currentThread().isInterrupted() ? 1 : 0;
            }
        });
        timedThread.start();
        timedThread.join();
        ii("wait.timeoutUnnotified", timedResult[0]);
        ii("wait.timeoutStatus", timedStatus[0]);

        Object interruptMe = new Object();
        CountDownLatch inside = new CountDownLatch(1);
        long[] interruptResult = new long[1];
        long[] interruptStatus = new long[1];
        Thread w = new Thread(() -> {
            synchronized (interruptMe) {
                inside.countDown();
                try {
                    interruptMe.wait();
                    interruptResult[0] = 1;
                } catch (InterruptedException e) {
                    interruptResult[0] = 2;
                }
                interruptStatus[0] = Thread.currentThread().isInterrupted() ? 1 : 0;
            }
        });
        w.start();
        inside.await();
        w.interrupt();
        w.join();
        ii("wait.interruptResult", interruptResult[0]);
        ii("wait.interruptStatus", interruptStatus[0]);
    }

    static void illegalMonitorState() {
        Object mon = new Object();
        try {
            mon.wait();
            str("imm.waitOutside", "returned");
        } catch (Throwable t) {
            err("imm.waitOutside", t);
        }
        try {
            mon.notify();
            str("imm.notifyOutside", "returned");
        } catch (Throwable t) {
            err("imm.notifyOutside", t);
        }
        ReentrantLock lock = new ReentrantLock();
        try {
            lock.unlock();
            str("imm.unlockUnheld", "returned");
        } catch (Throwable t) {
            err("imm.unlockUnheld", t);
        }
        Condition cond = lock.newCondition();
        try {
            cond.await();
            str("imm.awaitUnlocked", "returned");
        } catch (Throwable t) {
            err("imm.awaitUnlocked", t);
        }
        try {
            cond.signal();
            str("imm.signalUnlocked", "returned");
        } catch (Throwable t) {
            err("imm.signalUnlocked", t);
        }
        lock.lock();
        lock.lock();
        lock.unlock();
        lock.unlock();
        try {
            lock.unlock();
            str("imm.unlockTooMany", "returned");
        } catch (Throwable t) {
            err("imm.unlockTooMany", t);
        }
        try {
            cond.awaitNanos(1000L);
            str("imm.awaitNanosUnlocked", "returned");
        } catch (Throwable t) {
            err("imm.awaitNanosUnlocked", t);
        }
        ReentrantReadWriteLock rw = new ReentrantReadWriteLock();
        try {
            rw.readLock().unlock();
            str("imm.readUnlockUnheld", "returned");
        } catch (Throwable t) {
            err("imm.readUnlockUnheld", t);
        }
        rw.writeLock().lock();
        try {
            rw.readLock().unlock();
            str("imm.readUnlockNotHeld", "returned");
        } catch (Throwable t) {
            err("imm.readUnlockNotHeld", t);
        }
        rw.writeLock().unlock();
        StampedLock sl = new StampedLock();
        try {
            sl.unlockWrite(0L);
            str("imm.unlockWriteNoStamp", "returned");
        } catch (Throwable t) {
            err("imm.unlockWriteNoStamp", t);
        }
        try {
            sl.unlockRead(sl.tryOptimisticRead());
            str("imm.unlockReadWithStamp", "returned");
        } catch (Throwable t) {
            err("imm.unlockReadWithStamp", t);
        }
    }
}
