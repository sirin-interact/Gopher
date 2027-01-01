// Threads: start and join, daemons, interrupts, wait, handlers and groups.
import java.util.Locale;

public class Threads {
    static final int WORKERS = 8;

    static void p(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void pf(String label, long value) {
        System.out.println(String.format(Locale.ROOT, "%s: %d", label, value));
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    // Slots are written by index, so main can print in a fixed order after joining.
    static final class ThreadsWorker implements Runnable {
        final long[] slots;
        final int index;

        ThreadsWorker(long[] slots, int index) {
            this.slots = slots;
            this.index = index;
        }

        @Override
        public void run() {
            long sum = 0;
            for (int k = 1; k <= index; k++) {
                sum += (long) k * k;
            }
            slots[index] = sum;
        }
    }

    static final class ThreadsChain extends Thread {
        final StringBuilder seq;
        final String step;

        ThreadsChain(StringBuilder seq, String step) {
            this.seq = seq;
            this.step = step;
        }

        @Override
        public void run() {
            synchronized (seq) {
                seq.append(step);
            }
        }
    }

    static final class ThreadsSleeper extends Thread {
        String failureClass;
        String failureMessage = "(none)";
        boolean flagAfterSleep;

        @Override
        public void run() {
            try {
                Thread.sleep(60_000);
                failureMessage = "not interrupted";
            } catch (InterruptedException e) {
                failureClass = e.getClass().getName();
                failureMessage = String.valueOf(e.getMessage());
                flagAfterSleep = Thread.currentThread().isInterrupted();
            }
        }
    }

    static final class ThreadsFlagged extends Thread {
        boolean flagBeforeSleep;

        ThreadsFlagged() {
            interrupt();
        }

        @Override
        public void run() {
            flagBeforeSleep = Thread.currentThread().isInterrupted();
            try {
                Thread.sleep(60_000);
            } catch (InterruptedException e) {
                // The pending interrupt is delivered through the sleep below.
            }
        }
    }

    static final class ThreadsWaiter extends Thread {
        final Object lock;
        volatile boolean open;
        int wakes;
        boolean seenOpen;

        ThreadsWaiter(Object lock) {
            this.lock = lock;
        }

        @Override
        public void run() {
            synchronized (lock) {
                while (!open) {
                    try {
                        lock.wait();
                    } catch (InterruptedException e) {
                        wakes = -1;
                    }
                }
                wakes = 1;
                seenOpen = open;
            }
        }
    }

    static final class ThreadsRecorder implements Thread.UncaughtExceptionHandler {
        final String[] entries;
        final int base;
        int count;

        ThreadsRecorder(String[] entries, int base) {
            this.entries = entries;
            this.base = base;
        }

        @Override
        public void uncaughtException(Thread t, Throwable e) {
            synchronized (entries) {
                if (count < 4) {
                    entries[base + count] = e.getClass().getName() + " " + e.getMessage();
                }
                count++;
            }
        }
    }

    static final class ThreadsCrash extends Thread {
        ThreadsCrash() {
            super();
        }

        ThreadsCrash(ThreadGroup group) {
            super(group, (Runnable) null);
        }

        @Override
        public void run() {
            throw new IllegalStateException("boom");
        }
    }

    static final class ThreadsGroupWorker extends Thread {
        // The gate keeps every worker inside run, so activeCount is stable.
        static final Object GATE = new Object();
        static boolean open;
        boolean self;

        ThreadsGroupWorker(ThreadGroup group, Runnable target) {
            super(group, target);
        }

        @Override
        public void run() {
            self = this == Thread.currentThread();
            synchronized (GATE) {
                while (!open) {
                    try {
                        GATE.wait();
                    } catch (InterruptedException e) {
                        return;
                    }
                }
            }
        }
    }

    static final class ThreadsJoiner extends Thread {
        final Thread target;
        Thread.State stateAfterJoin = Thread.State.NEW;

        ThreadsJoiner(Thread target) {
            this.target = target;
        }

        @Override
        public void run() {
            try {
                target.join(60_000);
            } catch (InterruptedException e) {
                // The target runs one short worker round, so this never fires.
            }
            stateAfterJoin = target.getState();
        }
    }

    public static void main(String[] args) throws InterruptedException {
        startAndJoin();
        orderChain();
        daemonFlags();
        interruptSleep();
        waitNotifyJoin();
        uncaughtHandlers();
        threadGroups();
    }

    static void startAndJoin() throws InterruptedException {
        long[] slots = new long[WORKERS];
        Thread[] threads = new Thread[WORKERS];
        for (int k = 0; k < WORKERS; k++) {
            threads[k] = new Thread(new ThreadsWorker(slots, k));
            threads[k].start();
        }
        for (int k = 0; k < WORKERS; k++) {
            threads[k].join();
            pf("join.slot." + k, slots[k]);
            p("join.alive." + k, threads[k].isAlive());
            p("join.state." + k, threads[k].getState() == Thread.State.TERMINATED);
            p("join.daemon." + k, threads[k].isDaemon());
            p("join.priority." + k, threads[k].getPriority() == Thread.NORM_PRIORITY);
        }
        // Joining a thread that already terminated returns at once.
        threads[0].join();
        p("join.again.state", threads[0].getState() == Thread.State.TERMINATED);
    }

    static void orderChain() throws InterruptedException {
        StringBuilder seq = new StringBuilder();
        for (String step : new String[] { "a", "b", "c", "d" }) {
            Thread t = new ThreadsChain(seq, step);
            t.start();
            t.join();
        }
        p("chain.sequence", seq.toString());
        p("chain.length", seq.length());
    }

    static void daemonFlags() throws InterruptedException {
        Thread plain = new Thread(new ThreadsWorker(new long[1], 0));
        p("daemon.default", plain.isDaemon());
        plain.start();
        plain.join();
        ThreadsWorker worker = new ThreadsWorker(new long[1], 0);
        Thread daemon = new Thread(worker);
        daemon.setDaemon(true);
        p("daemon.set", daemon.isDaemon());
        daemon.start();
        daemon.join();
        p("daemon.main", Thread.currentThread().isDaemon());
        Thread started = new Thread(new ThreadsWorker(new long[1], 0));
        started.start();
        try {
            started.setDaemon(true);
            p("daemon.late", false);
        } catch (IllegalThreadStateException e) {
            err("daemon.late", e);
        }
        started.join();
    }

    static void interruptSleep() throws InterruptedException {
        ThreadsSleeper sleeper = new ThreadsSleeper();
        sleeper.start();
        Thread.sleep(20);
        sleeper.interrupt();
        sleeper.join();
        p("interrupt.caught", sleeper.failureClass);
        p("interrupt.message", sleeper.failureMessage);
        p("interrupt.flag.cleared", !sleeper.flagAfterSleep);

        ThreadsFlagged flagged = new ThreadsFlagged();
        p("interrupt.flag.before.start", flagged.isInterrupted());
        flagged.start();
        Thread.sleep(20);
        p("interrupt.flag.running", flagged.isInterrupted());
        flagged.interrupt();
        flagged.join();
        p("interrupt.flag.pending.in.run", flagged.flagBeforeSleep);

        Thread done = new Thread(new ThreadsWorker(new long[1], 1));
        done.start();
        done.join();
        done.interrupt();
        p("interrupt.dead.ok", !done.isInterrupted());
    }

    static void waitNotifyJoin() throws InterruptedException {
        Object lock = new Object();
        ThreadsWaiter waiter = new ThreadsWaiter(lock);
        waiter.start();
        Thread.sleep(20);
        synchronized (lock) {
            waiter.open = true;
            lock.notifyAll();
        }
        waiter.join();
        p("wait.wakes", waiter.wakes);
        p("wait.seen.open", waiter.seenOpen);

        Thread shortLived = new ThreadsSleeper();
        shortLived.start();
        shortLived.interrupt();
        shortLived.join(60_000);
        p("wait.join.timeout.done", !shortLived.isAlive());

        Thread joined = new Thread(new ThreadsWorker(new long[1], 4));
        joined.start();
        ThreadsJoiner joiner = new ThreadsJoiner(joined);
        joiner.start();
        joiner.join();
        p("wait.joiner.joined", !joined.isAlive());
        p("wait.joiner.state", joiner.stateAfterJoin == Thread.State.TERMINATED);

        Thread timed = new Thread(new ThreadsWorker(new long[1], 3));
        timed.start();
        timed.join(60_000);
        p("wait.join.done", !timed.isAlive());
        p("wait.join.timeout.state", timed.getState() == Thread.State.TERMINATED);
    }

    static void uncaughtHandlers() throws InterruptedException {
        String[] entries = new String[4];
        ThreadsRecorder own = new ThreadsRecorder(entries, 0);
        ThreadsRecorder group = new ThreadsRecorder(entries, 2);

        ThreadsCrash direct = new ThreadsCrash();
        direct.setUncaughtExceptionHandler(own);
        p("handler.direct", direct.getUncaughtExceptionHandler() == own);
        p("handler.plain.default", new ThreadsCrash().getUncaughtExceptionHandler() != null);

        ThreadsCrash viaGroup = new ThreadsCrash();
        viaGroup.setUncaughtExceptionHandler(group);
        direct.start();
        viaGroup.start();
        direct.join();
        viaGroup.join();

        p("handler.count", own.count + group.count);
        p("handler.first", entries[0]);
        p("handler.second", entries[1]);
        p("handler.third", entries[2]);
        p("handler.fourth", entries[3]);
        p("handler.main.unhandled",
                Thread.currentThread().getUncaughtExceptionHandler() != null);
    }

    static void threadGroups() throws InterruptedException {
        ThreadGroup main = Thread.currentThread().getThreadGroup();
        ThreadGroup parent = main.getParent();
        p("group.parent.exists", parent != null);
        p("group.main.daemon", main.isDaemon());
        p("group.main.priority", main.getMaxPriority() == Thread.MAX_PRIORITY);

        ThreadGroup workers = new ThreadGroup(main, "workers");
        p("group.parent.is.main", workers.getParent() == main);
        p("group.max.default", workers.getMaxPriority() == Thread.MAX_PRIORITY);
        workers.setMaxPriority(7);
        pf("group.max.after", workers.getMaxPriority());
        ThreadGroup sub = new ThreadGroup(workers, "sub");
        p("group.sub.max", sub.getMaxPriority() == 7);
        p("group.activeGroups", workers.activeGroupCount() == 1);
        p("group.isDaemon", workers.isDaemon());

        ThreadsGroupWorker inGroup = new ThreadsGroupWorker(workers, null);
        p("group.thread.group", inGroup.getThreadGroup() == workers);
        p("group.thread.parent", inGroup.getThreadGroup().getParent() == main);
        p("group.default.priority", inGroup.getPriority() == Thread.NORM_PRIORITY);
        inGroup.setPriority(9);
        pf("group.priority.clamped", inGroup.getPriority());

        ThreadsGroupWorker[] many = new ThreadsGroupWorker[6];
        many[0] = inGroup;
        for (int k = 1; k < many.length; k++) {
            many[k] = new ThreadsGroupWorker(workers, null);
        }
        for (ThreadsGroupWorker w : many) {
            w.start();
        }
        Thread.sleep(20);
        pf("group.active.running", workers.activeCount());
        synchronized (ThreadsGroupWorker.GATE) {
            ThreadsGroupWorker.open = true;
            ThreadsGroupWorker.GATE.notifyAll();
        }
        for (ThreadsGroupWorker w : many) {
            w.join(60_000);
        }
        pf("group.active.after", workers.activeCount());
        p("group.self", inGroup.self);
        p("group.thread.state", inGroup.getState() == Thread.State.TERMINATED);
    }
}