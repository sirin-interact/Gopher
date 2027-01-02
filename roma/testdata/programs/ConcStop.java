// Stopping threads: pools, cancellation, exception handlers, thread groups,
// daemon threads, shutdown hooks and the interrupt status after every kind of
// wait. Threads write into arrays that only they touch and the main thread
// prints them after join, so no line depends on scheduling.
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.List;
import java.util.concurrent.ArrayBlockingQueue;
import java.util.concurrent.BlockingQueue;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.RejectedExecutionHandler;
import java.util.concurrent.ScheduledFuture;
import java.util.concurrent.ScheduledThreadPoolExecutor;
import java.util.concurrent.ThreadPoolExecutor;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;

public class ConcStop {
    static final int HOOKS = 3;
    static final CountDownLatch hookReady = new CountDownLatch(HOOKS);
    static final CountDownLatch hooksDone = new CountDownLatch(HOOKS);
    static final boolean[] hookRan = new boolean[HOOKS];
    static final CountDownLatch hookPrinted = new CountDownLatch(1);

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

    interface ConcStopAction {
        long run() throws Exception;
    }

    // Some messages carry identity hash codes of tasks, so only the class is
    // printed for those.
    static void probeType(String label, ConcStopAction action) {
        try {
            ii(label, action.run());
        } catch (Throwable t) {
            str(label, t.getClass().getName());
        }
    }

    static void probe(String label, ConcStopAction action) {
        try {
            ii(label, action.run());
        } catch (Throwable t) {
            err(label, t);
        }
    }

    static String sortedStrings(List<String> values) {
        List<String> copy = new ArrayList<>(values);
        Collections.sort(copy);
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < copy.size(); i++) {
            if (i > 0) {
                sb.append(',');
            }
            sb.append(copy.get(i));
        }
        return sb.toString();
    }

    public static void main(String[] args) throws Exception {
        installHooks();
        shutdownBasics();
        shutdownNow();
        cancellations();
        uncaughtHandlers();
        threadGroups();
        daemonThreads();
        waitsAndInterrupts();
        monitorOwnerEnds();
    }

    static final class ConcStopHook extends Thread {
        private final int id;

        ConcStopHook(int id) {
            this.id = id;
        }

        public void run() {
            hookRan[id] = true;
            hookReady.countDown();
            try {
                hookReady.await();
            } catch (InterruptedException e) {
                // The status is printed by the main thread before the exit.
            }
            if (id == 0) {
                List<String> ran = new ArrayList<>();
                for (int i = 0; i < hookRan.length; i++) {
                    if (hookRan[i]) {
                        ran.add(String.valueOf(i));
                    }
                }
                str("hooks.ran", sortedStrings(ran));
                ii("hooks.count", ran.size());
            }
            hooksDone.countDown();
            try {
                hooksDone.await();
            } catch (InterruptedException e) {
                // nothing to report
            }
        }
    }

    static void installHooks() {
        for (int i = 0; i < HOOKS; i++) {
            Runtime.getRuntime().addShutdownHook(new ConcStopHook(i));
        }
    }

    static void shutdownBasics() throws Exception {
        ExecutorService pool = Executors.newFixedThreadPool(1);
        AtomicInteger ran = new AtomicInteger();
        CountDownLatch firstDone = new CountDownLatch(1);
        CountDownLatch secondRan = new CountDownLatch(1);
        Future<?> first = pool.submit(() -> {
            ran.incrementAndGet();
            firstDone.countDown();
            return null;
        });
        firstDone.await();
        Future<?> second = pool.submit(() -> {
            ran.incrementAndGet();
            secondRan.countDown();
            return null;
        });
        pool.shutdown();
        bl("shutdown.isShutdown", pool.isShutdown());
        bl("shutdown.isTerminatedWhileRunning", pool.isTerminated());
        bl("shutdown.awaitZero", pool.awaitTermination(0, TimeUnit.MILLISECONDS));
        first.get();
        bl("shutdown.secondFinished", secondRan.await(2, TimeUnit.SECONDS));
        bl("shutdown.awaitTermination", pool.awaitTermination(2, TimeUnit.SECONDS));
        bl("shutdown.isTerminated", pool.isTerminated());
        ii("shutdown.ranCount", ran.get());
        probeType("shutdown.submitAfterShutdown", () -> {
            pool.submit(() -> null);
            return 1L;
        });
        probeType("shutdown.executeAfterShutdown", () -> {
            pool.execute(() -> {
            });
            return 1L;
        });

        ExecutorService single = Executors.newSingleThreadExecutor();
        CountDownLatch ran2 = new CountDownLatch(1);
        single.submit(ran2::countDown);
        bl("single.isShutdownBeforeWork", single.isShutdown());
        bl("single.queuedTaskRan", ran2.await(2, TimeUnit.SECONDS));
        single.shutdownNow();
        bl("single.isTerminated", single.awaitTermination(2, TimeUnit.SECONDS));

        ThreadPoolExecutor pool2 = new ThreadPoolExecutor(1, 2, 1L, TimeUnit.SECONDS,
                new ArrayBlockingQueue<>(2));
        List<String> rejections = Collections.synchronizedList(new ArrayList<>());
        pool2.setRejectedExecutionHandler((RejectedExecutionHandler) (task, executor) ->
                rejections.add(executor.isShutdown() ? "shutdown" : "full"));
        CountDownLatch block = new CountDownLatch(1);
        CountDownLatch working = new CountDownLatch(1);
        pool2.submit(() -> {
            working.countDown();
            try {
                block.await();
            } catch (InterruptedException e) {
                // recorded below
            }
            return null;
        });
        working.await();
        pool2.submit(() -> null);
        pool2.submit(() -> null);
        pool2.submit(() -> null);
        bl("pool.rejected", rejections.size() > 0);
        str("pool.rejectionReason", rejections.isEmpty() ? "none" : rejections.get(0));
        ii("pool.corePoolSize", pool2.getCorePoolSize());
        pool2.prestartAllCoreThreads();
        ii("pool.poolSizeAfterPrestart", pool2.getPoolSize());
        block.countDown();
        pool2.shutdown();
        bl("pool.terminated", pool2.awaitTermination(2, TimeUnit.SECONDS));
        ii("pool.completedTaskCount", pool2.getCompletedTaskCount());
    }

    static void shutdownNow() throws Exception {
        ThreadPoolExecutor pool = new ThreadPoolExecutor(1, 1, 1L, TimeUnit.SECONDS,
                new ArrayBlockingQueue<>(4));
        CountDownLatch working = new CountDownLatch(1);
        CountDownLatch interrupted = new CountDownLatch(1);
        AtomicInteger started = new AtomicInteger();
        AtomicInteger finished = new AtomicInteger();
        Future<?> running = pool.submit(() -> {
            started.incrementAndGet();
            working.countDown();
            try {
                new CountDownLatch(1).await();
            } catch (InterruptedException e) {
                interrupted.countDown();
            }
            finished.incrementAndGet();
            return null;
        });
        working.await();
        for (int i = 0; i < 3; i++) {
            pool.submit(() -> null);
        }
        List<Runnable> dropped = pool.shutdownNow();
        ii("shutdownNow.droppedCount", dropped.size());
        bl("shutdownNow.isInterrupted", interrupted.await(2, TimeUnit.SECONDS));
        bl("shutdownNow.terminated", pool.awaitTermination(2, TimeUnit.SECONDS));
        bl("shutdownNow.runningCancelled", running.isCancelled() || running.isDone());
        ii("shutdownNow.started", started.get());
        ii("shutdownNow.finished", finished.get());
        bl("shutdownNow.isShutdown", pool.isShutdown());
        bl("shutdownNow.isTerminated", pool.isTerminated());
        probeType("shutdownNow.submitAfter", () -> {
            pool.submit(() -> null);
            return 1L;
        });
        pool.purge();
        ii("shutdownNow.queueSize", pool.getQueue().size());
    }

    static void cancellations() throws Exception {
        ScheduledThreadPoolExecutor pool = new ScheduledThreadPoolExecutor(1);
        AtomicInteger ran = new AtomicInteger();
        CountDownLatch gate = new CountDownLatch(1);
        Future<?> blocker = pool.submit(() -> {
            try {
                gate.await();
            } catch (InterruptedException e) {
                // the gate stays closed
            }
            return null;
        });
        ScheduledFuture<?> cancelled = pool.schedule(ran::incrementAndGet, 20L, TimeUnit.MILLISECONDS);
        bl("cancellation.isDoneBeforeCancel", cancelled.isDone());
        bl("cancellation.cancel", cancelled.cancel(false));
        bl("cancellation.isCancelled", cancelled.isCancelled());
        bl("cancellation.isDoneAfterCancel", cancelled.isDone());
        gate.countDown();
        blocker.get();
        ii("cancellation.ranCount", ran.get());
        pool.purge();
        ii("cancellation.queueAfterPurge", pool.getQueue().size());
        probe("cancellation.cancelAlreadyDone", () -> cancelled.cancel(true) ? 1L : 0L);

        ExecutorService plain = Executors.newFixedThreadPool(1);
        CountDownLatch slow = new CountDownLatch(1);
        Future<?> queued = plain.submit(() -> {
            try {
                slow.await();
            } catch (InterruptedException e) {
                // never started
            }
            return null;
        });
        Future<?> later = plain.submit(() -> {
            ran.incrementAndGet();
            return null;
        });
        later.cancel(true);
        bl("cancellation.futureCancelled", later.isCancelled());
        bl("cancellation.futureDone", later.isDone());
        slow.countDown();
        queued.get();
        ii("cancellation.cancelledNeverRan", ran.get());
        plain.shutdown();
        plain.awaitTermination(2, TimeUnit.SECONDS);
        // A non daemon worker thread would keep the program alive.
        pool.shutdownNow();
        bl("cancellation.poolTerminated", pool.awaitTermination(2, TimeUnit.SECONDS));
    }

    static void uncaughtHandlers() throws Exception {
        Thread.setDefaultUncaughtExceptionHandler((t, e) -> {
        });
        bl("defaultHandlerInstalled", Thread.getDefaultUncaughtExceptionHandler() != null);
        AtomicReference<String> seen = new AtomicReference<>("none");
        CountDownLatch handled = new CountDownLatch(1);
        Thread.setDefaultUncaughtExceptionHandler((t, e) -> {
            seen.set(e.getClass().getSimpleName() + "|" + e.getMessage());
            handled.countDown();
        });
        Thread thrower = new Thread(() -> {
            throw new IllegalArgumentException("thrown");
        });
        thrower.setUncaughtExceptionHandler((t, e) -> {
            seen.set("thread|" + e.getClass().getSimpleName() + "|" + e.getMessage());
            handled.countDown();
        });
        thrower.start();
        bl("uncaught.handled", handled.await(2, TimeUnit.SECONDS));
        thrower.join();
        str("uncaught.cause", seen.get());
        str("uncaught.state", String.valueOf(thrower.getState()));
        bl("uncaught.alive", thrower.isAlive());
        Thread.setDefaultUncaughtExceptionHandler((t, e) -> {
        });
        CountDownLatch inThread = new CountDownLatch(1);
        AtomicReference<Boolean> own = new AtomicReference<>(null);
        Thread selfHandling = new Thread(() -> {
            own.set(Thread.currentThread().getUncaughtExceptionHandler() != null);
            inThread.countDown();
        });
        selfHandling.start();
        inThread.await();
        selfHandling.join();
        bl("uncaught.threadHasHandler", own.get() != null && own.get());
        CountDownLatch thrown = new CountDownLatch(1);
        AtomicReference<String> viaDefault = new AtomicReference<>("none");
        Thread.setDefaultUncaughtExceptionHandler((t, e) -> {
            viaDefault.set(e.getClass().getSimpleName());
            thrown.countDown();
        });
        Thread plain = new Thread(() -> {
            throw new IllegalStateException("plain");
        });
        plain.start();
        bl("uncaught.defaultUsed", thrown.await(2, TimeUnit.SECONDS));
        plain.join();
        str("uncaught.defaultCause", viaDefault.get());
        Thread.setDefaultUncaughtExceptionHandler(null);
        bl("uncaught.handlerRemoved", Thread.getDefaultUncaughtExceptionHandler() == null);
    }

    static void threadGroups() throws Exception {
        ThreadGroup parent = Thread.currentThread().getThreadGroup();
        bl("group.parentIsMainThreadGroup", parent.getParent() == null);
        ThreadGroup group = new ThreadGroup("ConcStopGroup");
        bl("group.parent", group.getParent() == parent);
        bl("group.isDaemon", group.isDaemon());
        ii("group.maxPriority.initial", group.getMaxPriority());
        group.setMaxPriority(7);
        ii("group.maxPriority", group.getMaxPriority());
        ii("group.parentMaxPriority", group.getParent().getMaxPriority());
        bl("group.parentCapsChild", group.getParent().getMaxPriority() <= 7);
        ThreadGroup child = new ThreadGroup(group, "ConcStopChild");
        bl("group.childParent", child.getParent() == group);
        ii("group.childMaxPriority", child.getMaxPriority());
        ii("group.childActive", child.activeCount());
        CountDownLatch started = new CountDownLatch(1);
        AtomicReference<String> caught = new AtomicReference<>("none");
        Thread inGroup = new Thread(group, () -> {
            throw new IllegalStateException("grouped");
        });
        inGroup.setUncaughtExceptionHandler((t, e) -> {
            caught.set(e.getClass().getSimpleName() + "|" + e.getMessage());
            started.countDown();
        });
        inGroup.start();
        bl("group.handlerCalled", started.await(2, TimeUnit.SECONDS));
        inGroup.join();
        str("group.caught", caught.get());
        CountDownLatch parked = new CountDownLatch(1);
        CountDownLatch release = new CountDownLatch(1);
        Thread alive = new Thread(group, () -> {
            parked.countDown();
            try {
                release.await();
            } catch (InterruptedException e) {
                // stopped by the main thread
            }
        });
        alive.start();
        parked.await();
        ii("group.activeCountWhileParked", group.activeCount());
        ii("group.activeGroupCount", group.activeGroupCount());
        ii("group.enumerated", enumerate(group));
        alive.interrupt();
        alive.join();
        ii("group.activeCountAfterJoin", group.activeCount());
        release.countDown();
        bl("group.destroy", safeDestroy(group));
        ii("group.enumerateEmpty", group.enumerate(new Thread[0], true));
        ii("group.currentThreadGroup", enumerate(parent));
    }

    static int enumerate(ThreadGroup group) {
        Thread[] buffer = new Thread[16];
        int found = group.enumerate(buffer, true);
        return found;
    }

    static boolean safeDestroy(ThreadGroup group) {
        try {
            group.destroy();
            return true;
        } catch (Throwable t) {
            err("group.destroyError", t);
            return false;
        }
    }

    static void daemonThreads() throws Exception {
        bl("daemon.mainIsDaemon", Thread.currentThread().isDaemon());
        CountDownLatch running = new CountDownLatch(1);
        volatileFlag = false;
        Thread daemon = new Thread(() -> {
            running.countDown();
            long spins = 0;
            while (!volatileFlag) {
                spins++;
                Thread.onSpinWait();
            }
            loops[0] = spins > 0 ? 1 : 0;
        });
        daemon.setDaemon(true);
        bl("daemon.isDaemon", daemon.isDaemon());
        daemon.start();
        running.await();
        bl("daemon.aliveWhileRunning", daemon.isAlive());
        ii("daemon.priority", daemon.getPriority());
        bl("daemon.notDaemonPriority", daemon.getPriority() == Thread.NORM_PRIORITY);
        volatileFlag = true;
        daemon.join();
        bl("daemon.finished", !daemon.isAlive());
        ii("daemon.looped", loops[0]);
        CountDownLatch stays = new CountDownLatch(1);
        Thread forever = new Thread(() -> {
            stays.countDown();
            while (true) {
                Thread.onSpinWait();
            }
        });
        forever.setDaemon(true);
        forever.start();
        stays.await();
        bl("daemon.foreverAlive", forever.isAlive());
        ii("daemon.foreverState", forever.getState() == Thread.State.RUNNABLE ? 1 : 0);
        bl("daemon.foreverIsDaemon", forever.isDaemon());
        bl("daemon.daemonCount", Thread.activeCount() > 0);
        Thread[] active = new Thread[Thread.MIN_PRIORITY + 64];
        int found = Thread.enumerate(active);
        ii("daemon.enumeratedThreads", found);
        Arrays.sort(active, 0, found, (a, b) -> a.getPriority() - b.getPriority());
        bl("daemon.sortedByPriority", active[0].getPriority() <= active[found - 1].getPriority());
    }

    static volatile boolean volatileFlag;
    static final long[] loops = new long[1];

    interface ConcStopWait {
        void run() throws Exception;
    }

    // Starts a thread, interrupts it while it waits and reports both the
    // outcome and the interrupt status that is left behind.
    static void interruptWait(String label, ConcStopWait body) throws Exception {
        String[] result = new String[1];
        CountDownLatch entered = new CountDownLatch(1);
        Thread t = new Thread(() -> {
            entered.countDown();
            try {
                body.run();
                result[0] = "returned|" + Thread.currentThread().isInterrupted();
            } catch (InterruptedException e) {
                result[0] = "interrupted|" + Thread.currentThread().isInterrupted();
            } catch (Exception e) {
                result[0] = e.getClass().getSimpleName();
            }
        });
        t.start();
        entered.await();
        t.interrupt();
        t.join();
        str(label, result[0]);
    }

    static void waitsAndInterrupts() throws Exception {
        bl("interrupt.initialStatus", Thread.currentThread().isInterrupted());
        Object monitor = new Object();
        BlockingQueue<Integer> queue = new ArrayBlockingQueue<>(2);
        ExecutorService pool = Executors.newFixedThreadPool(1);
        interruptWait("interrupt.sleep", () -> Thread.sleep(2000));
        interruptWait("interrupt.wait", () -> {
            synchronized (monitor) {
                monitor.wait();
            }
        });
        interruptWait("interrupt.waitTimed", () -> {
            synchronized (monitor) {
                monitor.wait(2000);
            }
        });
        Thread never = new Thread(() -> {
            while (true) {
                Thread.onSpinWait();
            }
        });
        never.setDaemon(true);
        never.start();
        interruptWait("interrupt.join", () -> never.join());
        interruptWait("interrupt.joinTimed", () -> never.join(2000));
        interruptWait("interrupt.take", () -> queue.take());
        interruptWait("interrupt.poll", () -> queue.poll(2, TimeUnit.SECONDS));
        interruptWait("interrupt.park", () -> java.util.concurrent.locks.LockSupport.park());
        Future<?> pending = pool.submit(() -> {
            try {
                new CountDownLatch(1).await();
            } catch (InterruptedException e) {
                // stopped by the interrupt below
            }
            return null;
        });
        CountDownLatch enteredGet = new CountDownLatch(1);
        String[] futureResult = new String[1];
        Thread getter = new Thread(() -> {
            enteredGet.countDown();
            try {
                pending.get();
                futureResult[0] = "returned";
            } catch (InterruptedException e) {
                futureResult[0] = "interrupted|" + Thread.currentThread().isInterrupted();
            } catch (Exception e) {
                futureResult[0] = e.getClass().getSimpleName();
            }
        });
        getter.start();
        enteredGet.await();
        getter.interrupt();
        getter.join();
        str("interrupt.futureGet", futureResult[0]);

        CountDownLatch enteredJoin = new CountDownLatch(1);
        AtomicReference<Boolean> joinStatus = new AtomicReference<>(null);
        Thread joined = new Thread(() -> {
            enteredJoin.countDown();
            try {
                Thread.sleep(20);
            } catch (InterruptedException e) {
                // the wait finished through the interrupt
            }
            joinStatus.set(Thread.currentThread().isInterrupted());
        });
        joined.start();
        enteredJoin.await();
        joined.interrupt();
        joined.join();
        bl("interrupt.sleepKeepsStatus", joinStatus.get() != null && joinStatus.get());
        str("interrupt.joinedState", String.valueOf(joined.getState()));

        bl("interrupt.interruptedClears", Thread.interrupted());
        Thread.currentThread().interrupt();
        bl("interrupt.statusSet", Thread.currentThread().isInterrupted());
        bl("interrupt.interruptedAgain", Thread.interrupted());
        bl("interrupt.statusCleared", !Thread.currentThread().isInterrupted());
        Thread finished = new Thread(() -> {
        });
        finished.start();
        finished.join();
        finished.interrupt();
        bl("interrupt.interruptFinished", finished.getState() == Thread.State.TERMINATED);
        CountDownLatch waitState = new CountDownLatch(1);
        CountDownLatch release = new CountDownLatch(1);
        AtomicReference<String> state = new AtomicReference<>("none");
        Thread waiting = new Thread(() -> {
            waitState.countDown();
            synchronized (monitor) {
                try {
                    monitor.wait();
                } catch (InterruptedException e) {
                    // released below
                }
                state.set(String.valueOf(Thread.currentThread().getState()));
            }
            release.countDown();
        });
        waiting.start();
        waitState.await();
        do { // it may not wait yet
            synchronized (monitor) {
                monitor.notifyAll();
            }
        } while (!release.await(5, TimeUnit.MILLISECONDS));
        waiting.join();
        str("interrupt.waitedState", state.get());
        pool.shutdownNow();
        pool.awaitTermination(2, TimeUnit.SECONDS);
        never.interrupt();
    }

    static void monitorOwnerEnds() throws Exception {
        Object monitor = new Object();
        List<String> order = Collections.synchronizedList(new ArrayList<>());
        CountDownLatch ownerInside = new CountDownLatch(1);
        CountDownLatch release = new CountDownLatch(1);
        CountDownLatch joiner = new CountDownLatch(1);
        AtomicReference<String> blockedState = new AtomicReference<>("none");
        Thread owner = new Thread(() -> {
            synchronized (monitor) {
                order.add("owner");
                ownerInside.countDown();
                try {
                    release.await();
                } catch (InterruptedException e) {
                    // released by the main thread
                }
            }
            order.add("owner-left");
        });
        Thread second = new Thread(() -> {
            joiner.countDown();
            synchronized (monitor) {
                order.add("second");
            }
        });
        owner.start();
        ownerInside.await();
        second.start();
        joiner.await();
        while (second.getState() != Thread.State.BLOCKED) {
            Thread.yield();
        }
        blockedState.set(String.valueOf(second.getState()));
        release.countDown();
        owner.join();
        second.join();
        StringBuilder sb = new StringBuilder();
        for (String s : order) {
            sb.append(s).append(',');
        }
        str("monitor.order", sb.toString());
        str("monitor.blockedState", blockedState.get());
        bl("monitor.secondEnded", second.getState() == Thread.State.TERMINATED);

        Object other = new Object();
        AtomicReference<String> escaped = new AtomicReference<>("none");
        CountDownLatch died = new CountDownLatch(1);
        Thread dying = new Thread(() -> {
            synchronized (other) {
                throw new IllegalStateException("dies inside");
            }
        });
        dying.setUncaughtExceptionHandler((t, e) -> {
            escaped.set(e.getClass().getSimpleName() + "|" + e.getMessage());
            died.countDown();
        });
        dying.start();
        bl("monitor.exceptionHandled", died.await(2, TimeUnit.SECONDS));
        dying.join();
        str("monitor.escaped", escaped.get());
        AtomicReference<Boolean> reusable = new AtomicReference<>(null);
        Thread reuser = new Thread(() -> {
            synchronized (other) {
                reusable.set(true);
            }
        });
        reuser.start();
        reuser.join();
        bl("monitor.reusableAfterDeath", reusable.get() != null && reusable.get());

        Object lock = new Object();
        CountDownLatch held = new CountDownLatch(1);
        CountDownLatch letGo = new CountDownLatch(1);
        AtomicReference<String> holderState = new AtomicReference<>("none");
        Thread holder = new Thread(() -> {
            synchronized (lock) {
                held.countDown();
                try {
                    lock.wait(500);
                } catch (InterruptedException e) {
                    // stopped below
                }
                holderState.set(String.valueOf(Thread.currentThread().getState()));
            }
            letGo.countDown();
        });
        holder.start();
        held.await();
        AtomicReference<String> waitingState = new AtomicReference<>("none");
        Thread observer = new Thread(() -> {
            try {
                Thread.sleep(5);
            } catch (InterruptedException e) {
                // only a pause here
            }
            waitingState.set(String.valueOf(holder.getState()));
            try {
                letGo.await();
            } catch (InterruptedException e) {
                // the holder releases the monitor below
            }
        });
        observer.start();
        observer.join();
        holder.interrupt();
        holder.join();
        str("monitor.holderWhileWaiting", waitingState.get());
        str("monitor.holderStateAtEnd", holderState.get());
        bl("monitor.holderEnded", holder.getState() == Thread.State.TERMINATED);
    }
}