// Monitors: synchronized code, re-entry, wait and notify, lock release on
// exceptions and shared counters under many threads.
import java.util.Locale;

public class Monitors {
    static final int PRODUCERS_ITEMS = 40;
    static final int COUNTER_THREADS = 8;
    static final int COUNTER_ROUNDS = 10_000;

    static void p(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void pf(String label, long value) {
        System.out.println(String.format(Locale.ROOT, "%s: %d", label, value));
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    static final class MonitorsCounter {
        long count;

        synchronized void inc() {
            count++;
        }

        synchronized long get() {
            return count;
        }

        synchronized boolean holdsOwnLock() {
            return Thread.holdsLock(this);
        }

        static synchronized long bumpStatic(long value) {
            return value + 1;
        }
    }

    // depth records how far a re-entered synchronized call chain reaches.
    static final class MonitorsRecursive {
        final StringBuilder trail = new StringBuilder();

        synchronized int depth(int left) {
            trail.append(left).append(',');
            if (left == 0) {
                return 0;
            }
            return 1 + depth(left - 1);
        }
    }

    // A bounded FIFO buffer where put and take wait on the monitor.
    static final class MonitorsBuffer {
        final int capacity;
        final int[] items;
        int head;
        int size;

        MonitorsBuffer(int capacity) {
            this.capacity = capacity;
            this.items = new int[capacity];
        }

        synchronized void put(int value) throws InterruptedException {
            while (size == capacity) {
                wait();
            }
            items[(head + size) % capacity] = value;
            size++;
            notifyAll();
        }

        synchronized int take() throws InterruptedException {
            while (size == 0) {
                wait();
            }
            int value = items[head];
            items[head] = 0;
            head = (head + 1) % capacity;
            size--;
            notifyAll();
            return value;
        }

        synchronized int size() {
            return size;
        }
    }

    static final class MonitorsProducer extends Thread {
        final MonitorsBuffer buffer;

        MonitorsProducer(MonitorsBuffer buffer) {
            this.buffer = buffer;
        }

        @Override
        public void run() {
            try {
                for (int k = 0; k < PRODUCERS_ITEMS; k++) {
                    buffer.put(k * 7);
                }
            } catch (InterruptedException e) {
                // Nothing interrupts the producer below.
            }
        }
    }

    static final class MonitorsConsumer extends Thread {
        final MonitorsBuffer buffer;
        final int[] slots;

        MonitorsConsumer(MonitorsBuffer buffer, int[] slots) {
            this.buffer = buffer;
            this.slots = slots;
        }

        @Override
        public void run() {
            try {
                for (int k = 0; k < slots.length; k++) {
                    slots[k] = buffer.take();
                }
            } catch (InterruptedException e) {
                // Nothing interrupts the consumer below.
            }
        }
    }

    static final class MonitorsWaiter extends Thread {
        final Object lock;
        final int index;
        final int[] wakes;
        volatile boolean open;

        MonitorsWaiter(Object lock, int index, int[] wakes) {
            this.lock = lock;
            this.index = index;
            this.wakes = wakes;
        }

        @Override
        public void run() {
            synchronized (lock) {
                while (!open) {
                    try {
                        lock.wait();
                    } catch (InterruptedException e) {
                        wakes[index] = -1;
                        return;
                    }
                }
                wakes[index] = 1;
            }
        }
    }

    // awaitGate can only be opened from openGate while a waiter sits inside
    // the monitor, which proves that wait released the lock.
    static final class MonitorsGate {
        boolean open;
        int waits;
        int opened;

        synchronized void awaitGate() {
            while (!open) {
                try {
                    wait();
                } catch (InterruptedException e) {
                    return;
                }
            }
            waits++;
        }

        synchronized void openGate() {
            open = true;
            notifyAll();
            opened++;
        }
    }

    static final class MonitorsProbe {
        int hits;

        synchronized void hit() {
            hits++;
        }

        synchronized void thrower() {
            throw new IllegalStateException("in sync");
        }
    }

    static final class MonitorsBumper extends Thread {
        final Object lock;
        final MonitorsCounter own;

        MonitorsBumper(Object lock, MonitorsCounter own) {
            this.lock = lock;
            this.own = own;
        }

        @Override
        public void run() {
            for (int k = 0; k < COUNTER_ROUNDS; k++) {
                synchronized (lock) {
                    own.inc();
                }
            }
        }
    }

    static final class MonitorsSharedBumper extends Thread {
        final MonitorsCounter shared;

        MonitorsSharedBumper(MonitorsCounter shared) {
            this.shared = shared;
        }

        @Override
        public void run() {
            for (int k = 0; k < COUNTER_ROUNDS; k++) {
                shared.inc();
            }
        }
    }

    public static void main(String[] args) throws InterruptedException {
        monitorMethods();
        reEntry();
        monitorBlocks();
        producerConsumer();
        waitNotifyAll();
        illegalMonitorState();
        exceptionRelease();
        sharedCounters();
    }

    static void monitorMethods() {
        MonitorsCounter counter = new MonitorsCounter();
        for (int k = 0; k < 5; k++) {
            counter.inc();
        }
        pf("counter.value", counter.get());
        p("counter.holds.lock", counter.holdsOwnLock());
        long staticValue = 41;
        for (int k = 0; k < 3; k++) {
            staticValue = MonitorsCounter.bumpStatic(staticValue);
        }
        pf("counter.static", staticValue);
        p("counter.holds.outside", counter.holdsOwnLock() == false);
        synchronized (counter) {
            p("counter.holds.in.block", counter.holdsOwnLock());
            p("counter.holds.in.block.again",
                    Thread.holdsLock(counter) && counter.holdsOwnLock());
        }
    }

    static void reEntry() {
        MonitorsRecursive recursion = new MonitorsRecursive();
        int result = recursion.depth(4);
        pf("reentry.result", result);
        p("reentry.trail", recursion.trail.toString());
        p("reentry.holds", Thread.holdsLock(recursion));
    }

    static void monitorBlocks() {
        Object lock = new Object();
        boolean[] seen = new boolean[4];
        synchronized (lock) {
            seen[0] = Thread.holdsLock(lock);
            synchronized (lock) {
                seen[1] = Thread.holdsLock(lock);
            }
        }
        seen[2] = Thread.holdsLock(lock);
        synchronized (Monitors.class) {
            seen[3] = Thread.holdsLock(Monitors.class);
        }
        p("block.holds.nested", seen[0] && seen[1]);
        p("block.holds.after", !seen[2]);
        p("block.holds.class", seen[3]);
        MonitorsCounter probe = new MonitorsCounter();
        synchronized (probe) {
            p("block.holds.other.lock", Thread.holdsLock(probe));
            p("block.holds.foreign", Thread.holdsLock(new MonitorsCounter()));
        }
    }

    static void producerConsumer() throws InterruptedException {
        MonitorsBuffer buffer = new MonitorsBuffer(3);
        int[] slots = new int[PRODUCERS_ITEMS];
        MonitorsConsumer consumer = new MonitorsConsumer(buffer, slots);
        MonitorsProducer producer = new MonitorsProducer(buffer);
        consumer.start();
        producer.start();
        producer.join();
        consumer.join();
        long sum = 0;
        for (int k = 0; k < slots.length; k++) {
            pf("buffer.item." + k, slots[k]);
            sum += slots[k];
        }
        pf("buffer.sum", sum);
        pf("buffer.size", buffer.size());

        // A buffer of one slot forces a hand-over for every single item.
        MonitorsBuffer single = new MonitorsBuffer(1);
        int[] oneSlot = new int[10];
        for (int k = 0; k < oneSlot.length; k++) {
            oneSlot[k] = k * 3;
        }
        MonitorsConsumer tight = new MonitorsConsumer(single, oneSlot);
        Thread filler = new Thread(() -> {
            try {
                for (int k = 0; k < 10; k++) {
                    single.put(oneSlot[k]);
                }
            } catch (InterruptedException e) {
                // Nothing interrupts the filler below.
            }
        });
        tight.start();
        filler.start();
        filler.join();
        tight.join();
        long singleSum = 0;
        for (int value : oneSlot) {
            singleSum += value;
        }
        pf("buffer.single.sum", singleSum);
        pf("buffer.single.size", single.size());
    }

    static void waitNotifyAll() throws InterruptedException {
        Object lock = new Object();
        int[] wakes = new int[3];
        MonitorsWaiter[] waiters = new MonitorsWaiter[wakes.length];
        for (int k = 0; k < waiters.length; k++) {
            waiters[k] = new MonitorsWaiter(lock, k, wakes);
            waiters[k].start();
        }
        Thread.sleep(20);
        synchronized (lock) {
            for (MonitorsWaiter w : waiters) {
                w.open = true;
            }
            lock.notifyAll();
        }
        for (MonitorsWaiter w : waiters) {
            w.join();
        }
        pf("notify.count", wakes.length);
        for (int k = 0; k < wakes.length; k++) {
            pf("notify.wake." + k, wakes[k]);
        }

        MonitorsGate gate = new MonitorsGate();
        Thread gated = new Thread(gate::awaitGate);
        gated.start();
        Thread.sleep(20);
        gate.openGate();
        gated.join();
        pf("gate.waits", gate.waits);
        pf("gate.opened", gate.opened);

        // A second waiter wakes only after the first left the monitor.
        MonitorsGate second = new MonitorsGate();
        Thread[] two = new Thread[2];
        for (int k = 0; k < two.length; k++) {
            two[k] = new Thread(second::awaitGate);
            two[k].start();
        }
        Thread.sleep(20);
        second.openGate();
        for (Thread t : two) {
            t.join();
        }
        pf("gate.two.waits", second.waits);
    }

    static void illegalMonitorState() {
        Object plain = new Object();
        try {
            plain.wait();
            p("imse.wait", false);
        } catch (InterruptedException e) {
            err("imse.wait", e);
        } catch (IllegalMonitorStateException e) {
            err("imse.wait", e);
        }
        try {
            plain.notify();
            p("imse.notify", false);
        } catch (IllegalMonitorStateException e) {
            err("imse.notify", e);
        }
        try {
            plain.notifyAll();
            p("imse.notifyall", false);
        } catch (IllegalMonitorStateException e) {
            err("imse.notifyall", e);
        }
        try {
            plain.wait(1000);
            p("imse.wait.timeout", false);
        } catch (InterruptedException e) {
            err("imse.wait.timeout", e);
        } catch (IllegalMonitorStateException e) {
            err("imse.wait.timeout", e);
        }
        synchronized (plain) {
            p("imse.holds", Thread.holdsLock(plain));
        }
    }

    static void exceptionRelease() {
        MonitorsProbe probe = new MonitorsProbe();
        try {
            probe.thrower();
            p("release.threw", false);
        } catch (IllegalStateException e) {
            err("release.caught", e);
        }
        // The monitor is free again, so hit can enter right after the failure.
        probe.hit();
        probe.hit();
        p("release.hits", probe.hits);
        p("release.reenter", entersAgain(probe));
    }

    static boolean entersAgain(MonitorsProbe probe) {
        synchronized (probe) {
            return Thread.holdsLock(probe);
        }
    }

    static void sharedCounters() throws InterruptedException {
        MonitorsCounter shared = new MonitorsCounter();
        Thread[] bumpers = new Thread[COUNTER_THREADS];
        for (int k = 0; k < bumpers.length; k++) {
            bumpers[k] = new MonitorsSharedBumper(shared);
            bumpers[k].start();
        }
        for (Thread t : bumpers) {
            t.join();
        }
        pf("shared.total", shared.get());
        pf("shared.expected", (long) COUNTER_THREADS * COUNTER_ROUNDS);

        Object lock = new Object();
        Thread[] perThread = new Thread[COUNTER_THREADS];
        MonitorsCounter[] own = new MonitorsCounter[COUNTER_THREADS];
        for (int k = 0; k < perThread.length; k++) {
            own[k] = new MonitorsCounter();
            perThread[k] = new MonitorsBumper(lock, own[k]);
            perThread[k].start();
        }
        for (Thread t : perThread) {
            t.join();
        }
        long ownSum = 0;
        for (int k = 0; k < own.length; k++) {
            ownSum += own[k].get();
        }
        pf("perthread.total", ownSum);
        for (int k = 0; k < own.length; k++) {
            pf("perthread.value." + k, own[k].get());
        }
    }
}