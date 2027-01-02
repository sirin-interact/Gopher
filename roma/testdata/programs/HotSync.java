// Monitors that compiled code enters inside loops: synchronized methods and
// blocks, nesting, exceptions that leave a monitor, and threads that hand work
// between each other. Everything that is printed after the threads is joined,
// so that the order of the output never depends on the scheduler.
public class HotSync {
    static int calls = 28000;
    static int late = 15000;
    static int turns = 5000;

    static final Object LEFT = new Object();
    static final Object RIGHT = new Object();
    static int leftCount = 0;
    static int rightCount = 0;
    static volatile int flagA = 0;
    static volatile boolean flagOn = true;
    static volatile long flagAcc = 0;

    static class HotSyncCounter {
        private long total;
        private long mix;
        private int hits;

        // A sum and an exclusive or do not depend on the order in which the
        // threads arrive, so both stay the same in every run.
        synchronized void add() {
            int i = hits;
            hits++;
            total += i;
            mix ^= Long.rotateLeft(i, i & 31);
        }

        synchronized long snapshot() {
            return total * 31 + mix + hits;
        }
    }

    static class HotSyncAdder implements Runnable {
        final HotSyncCounter counter;
        final int rounds;

        HotSyncAdder(HotSyncCounter counter, int rounds) {
            this.counter = counter;
            this.rounds = rounds;
        }

        public void run() {
            for (int i = 0; i < rounds; i++) {
                counter.add();
            }
        }
    }

    static class HotSyncShared {
        long seen;
        int hits;

        synchronized long visit(int call) {
            hits++;
            seen = seen * 31 + call;
            if (call >= late) {
                return nested(call); // re-enters the monitor from inside
            }
            return seen;
        }

        synchronized long nested(int call) {
            return seen * 31 + hits;
        }
    }

    static class HotSyncNode {
        final int value;
        HotSyncNode next;

        HotSyncNode(int value, HotSyncNode next) {
            this.value = value;
            this.next = next;
        }
    }

    static class HotSyncList {
        HotSyncNode head;
        long checksum;

        synchronized long push(int value) {
            head = new HotSyncNode(value, head);
            checksum = checksum * 31 + value;
            return checksum;
        }

        synchronized long drain() {
            long h = 0;
            HotSyncNode n = head;
            while (n != null) {
                h = h * 31 + n.value;
                n = n.next;
            }
            head = null;
            return h;
        }

        synchronized int size() {
            int n = 0;
            for (HotSyncNode cur = head; cur != null; cur = cur.next) {
                n++;
            }
            return n;
        }
    }

    // One turn of the ping-pong, guarded by its own instance.
    static class HotSyncToken {
        int owner = 0;
        long value = 0;
        long seen = 0;
        int handoffs = 0;
    }

    static class HotSyncWorker implements Runnable {
        volatile boolean done = false;
        volatile int rounds = 0;
        volatile long acc = 0;

        public void run() {
            for (int i = 0; i < 200000; i++) {
                rounds++; // a volatile write on every round
                acc = acc * 31 + i;
            }
            done = true;
        }
    }

    static final HotSyncShared SHARED = new HotSyncShared();
    static final HotSyncList LIST = new HotSyncList();

    static void out(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void text(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    interface Body {
        long run(int arg);
    }

    // Drives one monitor method through the calls where a compiler rebuilds it
    // and prints the checksum in steps of 4000 calls.
    static void drive(String label, Body body) {
        long h = 0;
        for (int call = 0; call < calls; call++) {
            h = h * 31 + body.run(call);
            if (call % 4000 == 0) {
                out(label, h);
            }
        }
        out(label + ".final", h);
    }

    public static void main(String[] args) throws InterruptedException {
        drive("hotsync.method", HotSync::syncMethod);
        drive("hotsync.block", HotSync::syncBlock);
        drive("hotsync.nested", HotSync::nestedBlocks);
        drive("hotsync.exception", HotSync::exceptionInBlock);
        drive("hotsync.flags", HotSync::volatileFlags);
        drive("hotsync.list", HotSync::listUnderLock);
        counters();
        guardedList();
        badMonitor();
        twoThreads();
        pingPong();
        volatileWorker();
        System.out.println("hotsync.done: 1");
    }

    // A synchronized method called many times, re-entered from inside once the
    // counters are warm.
    static long syncMethod(int call) {
        return SHARED.visit(call) + SHARED.visit(call * 2 + 1);
    }

    // The same work through a synchronized block on the same object.
    static long syncBlock(int call) {
        synchronized (SHARED) {
            SHARED.hits++;
            SHARED.seen = SHARED.seen * 31 + call;
            return SHARED.hits + SHARED.seen;
        }
    }

    // Two monitors taken in a fixed order, and the outer one taken again from
    // inside the inner one.
    static long nestedBlocks(int call) {
        long h = 0;
        synchronized (LEFT) {
            leftCount++;
            h = h * 31 + leftCount;
            synchronized (RIGHT) {
                rightCount++;
                h = h * 31 + rightCount;
                synchronized (LEFT) {
                    h = h * 31 + leftCount * 2;
                }
                if (call >= late) {
                    h = h * 31 + rightCount * 3;
                }
            }
        }
        return h;
    }

    // An exception leaves the monitor, and the catch outside sees it free.
    static long exceptionInBlock(int call) {
        long h = 0;
        for (int i = 0; i < 4; i++) {
            try {
                synchronized (LEFT) {
                    leftCount++;
                    h = h * 31 + i;
                    if (i == 2) {
                        throw new IllegalStateException("left " + i);
                    }
                    if (call >= late) {
                        throw new ArithmeticException("late " + i);
                    }
                }
            } catch (IllegalStateException e) {
                synchronized (LEFT) {
                    h = h * 31 + leftCount;
                }
                h = h * 31 + e.getMessage().length();
            } catch (ArithmeticException e) {
                h = h * 31 + e.getMessage().length() + 1;
            }
        }
        return h;
    }

    // A loop that reads and writes volatile flags, which turn over late.
    static long volatileFlags(int call) {
        if (flagOn) {
            flagA = flagA + 1;
        } else {
            flagA = flagA - 1;
        }
        flagAcc = flagAcc * 31 + flagA;
        if (call >= late) {
            flagOn = !flagOn; // only main thread runs, so this cannot race
        }
        return flagAcc + (flagOn ? 1 : 0);
    }

    // Builds a list under a lock and returns its checksum.
    static long listUnderLock(int call) {
        long h = 0;
        for (int i = 0; i < 5; i++) {
            h = h * 31 + LIST.push(call * 5 + i);
        }
        if (call % 10 == 0) {
            h = h * 31 + LIST.drain();
        }
        return h * 31 + LIST.size();
    }

    static void counters() {
        out("hotsync.count.left", leftCount);
        out("hotsync.count.right", rightCount);
        out("hotsync.count.hits", SHARED.hits);
        out("hotsync.count.seen", SHARED.seen);
        out("hotsync.count.listHits", SHARED.hits * 2 + LIST.size());
        out("hotsync.count.flagA", flagA);
        out("hotsync.count.flagAcc", flagAcc);
        text("hotsync.count.flagOn", String.valueOf(flagOn));
    }

    static void guardedList() {
        out("hotsync.list.size", LIST.size());
        out("hotsync.list.drained", LIST.drain());
        out("hotsync.list.sizeAfter", LIST.size());
        long checksum = 0;
        for (int i = 0; i < 200; i++) {
            synchronized (LIST) {
                LIST.head = new HotSyncNode(i, LIST.head);
            }
            checksum = checksum * 31 + i;
        }
        out("hotsync.list.sizeBuilt", LIST.size());
        out("hotsync.list.walk", walk(LIST.head));
        out("hotsync.list.checksum", checksum);
        out("hotsync.list.emptied", LIST.drain());
        out("hotsync.list.headNull", LIST.head == null ? 1 : 0);
    }

    // Walks the list outside the monitor, which holds because nothing else
    // touches it here.
    static long walk(HotSyncNode head) {
        long h = 0;
        int n = 0;
        for (HotSyncNode cur = head; cur != null; cur = cur.next) {
            h = h * 31 + cur.value;
            n++;
        }
        return h * 31 + n;
    }

    // Monitor operations that fail, where the message is part of the result.
    static void badMonitor() {
        try {
            LEFT.notify();
        } catch (IllegalMonitorStateException e) {
            err("hotsync.monitor.notify", e);
        }
        try {
            LEFT.wait(0);
        } catch (IllegalMonitorStateException | InterruptedException e) {
            err("hotsync.monitor.wait", e);
        }
        Object nothing = null;
        try {
            synchronized (nothing) {
                out("hotsync.monitor.null", 1);
            }
        } catch (NullPointerException e) {
            err("hotsync.monitor.null", e);
        }
        // Both monitors still work after the operations that failed.
        synchronized (LEFT) {
            leftCount++;
        }
        synchronized (RIGHT) {
            rightCount += 2;
        }
        out("hotsync.monitor.leftAfter", leftCount);
        out("hotsync.monitor.rightAfter", rightCount);
    }

    // Two threads that add to the same counter and are joined before anything
    // about them is printed.
    static void twoThreads() throws InterruptedException {
        HotSyncCounter shared = new HotSyncCounter();
        HotSyncCounter alone = new HotSyncCounter();
        Thread first = new Thread(new HotSyncAdder(shared, calls));
        Thread second = new Thread(new HotSyncAdder(shared, calls));
        Thread solo = new Thread(new HotSyncAdder(alone, calls * 2));
        first.start();
        second.start();
        solo.start();
        first.join();
        second.join();
        solo.join();
        out("hotsync.threads.hits", shared.snapshot());
        out("hotsync.threads.soloHits", alone.snapshot());
        out("hotsync.threads.same", shared.snapshot() == alone.snapshot() ? 1 : 0);
        out("hotsync.threads.alive", (first.isAlive() || second.isAlive()) ? 1 : 0);
    }

    // A token that two threads pass back and forth, waiting for the other one.
    static void pingPong() throws InterruptedException {
        HotSyncToken token = new HotSyncToken();
        Thread even = new Thread(() -> send(token));
        Thread odd = new Thread(() -> receive(token));
        even.start();
        odd.start();
        even.join();
        odd.join();
        out("hotsync.pingpong.handoffs", token.handoffs);
        out("hotsync.pingpong.value", token.value);
        out("hotsync.pingpong.seen", token.seen);
        out("hotsync.pingpong.owner", token.owner);
    }

    static void send(HotSyncToken token) {
        for (int i = 0; i < turns; i++) {
            synchronized (token) {
                while (token.owner != 0) {
                    waitOn(token);
                }
                token.value = i * 2;
                token.owner = 1;
                token.handoffs++;
                token.notifyAll();
            }
        }
    }

    static void receive(HotSyncToken token) {
        for (int i = 0; i < turns; i++) {
            synchronized (token) {
                while (token.owner != 1) {
                    waitOn(token);
                }
                token.value = token.value + i * 3;
                token.seen = token.seen + token.value;
                token.owner = 0;
                token.handoffs++;
                token.notifyAll();
            }
        }
    }

    // Waits on a monitor that the caller holds, from a method of its own.
    static void waitOn(Object monitor) {
        try {
            monitor.wait();
        } catch (InterruptedException e) {
            // The threads are only joined, so this cannot happen.
        }
    }

    // A worker that writes volatile fields while this thread reads one of them.
    static void volatileWorker() throws InterruptedException {
        HotSyncWorker worker = new HotSyncWorker();
        Thread t = new Thread(worker);
        t.start();
        int guard = 0;
        while (!worker.done && guard < 500000) {
            guard++; // reads the volatile flag on every round
        }
        t.join();
        out("hotsync.worker.done", worker.done ? 1 : 0);
        out("hotsync.worker.rounds", worker.rounds);
        out("hotsync.worker.acc", worker.acc);
        out("hotsync.worker.alive", t.isAlive() ? 1 : 0);
        text("hotsync.worker.flag", String.valueOf(worker.done));
    }
}