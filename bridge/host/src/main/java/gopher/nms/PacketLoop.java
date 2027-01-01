package gopher.nms;

import gopher.link.PacketPort;
import io.netty.channel.SingleThreadEventLoop;
import io.netty.util.concurrent.DefaultThreadFactory;
import java.io.IOException;
import java.util.concurrent.locks.LockSupport;
import java.util.logging.Level;
import java.util.logging.Logger;

/**
 * The thread that reads what the core sends and hands it to the threads of the players. To plugins it is the one of the
 * port of the server, where new connections come in. What the core sent before a plugin gave it work is always read before
 * that work.
 */
final class PacketLoop extends SingleThreadEventLoop {
    /** Who knows which thread a record of the core is for. */
    interface Sorter extends PacketPort.Receiver {
        /** Comes after some records, when the threads may begin with them. */
        void handOver();

        /** On the server thread it returns true, and that only when the core has sent everything that this thread made it send. */
        boolean settle();
    }

    static final int RECORDS_AT_ONCE = 256;
    private static final int TASKS_AT_ONCE = 256;
    private static final int SPINS = 1_000;
    private static final long PATIENT_AFTER = 2_000_000L;
    private static final long NAP = 100_000L;
    private static final long RECOVERY = 100_000_000L;
    /** Nobody waits longer for this thread, which plugins may hold up while somebody connects. */
    static final long LONGEST = 10_000_000_000L;

    private final PacketPort port;
    private final Sorter sorter;
    private final Logger logger;
    private boolean open;
    /** How much of what the core has sent the threads of the players have got. */
    private volatile long handed;

    PacketLoop(PacketPort port, Sorter sorter, Logger logger) {
        super(null, new DefaultThreadFactory("Netty Server IO", true), false);
        this.port = port;
        this.sorter = sorter;
        this.logger = logger;
    }

    /** Players may wait already. They are read once everything is there that they need. */
    void open() {
        super.execute(() -> open = true);
    }

    @Override
    public void execute(Runnable task) {
        super.execute(inOrder(PacketLine.placed(task)));
    }

    @Override
    public void lazyExecute(Runnable task) {
        super.lazyExecute(inOrder(PacketLine.placed(task)));
    }

    private Runnable inOrder(Runnable task) {
        if (inEventLoop()) {
            return task;
        }
        // New traffic must not move the finish line of a waiting plugin task.
        long through = sent();
        return () -> {
            while (handed - through < 0 && read()) {
                continue;
            }
            task.run();
        };
    }

    private boolean read() {
        if (!open) {
            return false;
        }
        try {
            return port.receive(sorter, RECORDS_AT_ONCE) > 0;
        } catch (IOException e) {
            throw new IllegalStateException("the core does not answer any more", e);
        } finally {
            // A failed record must not leave a partially filled worker batch
            // to be overrun on the next turn.
            sorter.handOver();
            handed = port.received();
        }
    }

    boolean settle() {
        return sorter.settle();
    }

    /** How much the core has sent. On any thread. */
    long sent() {
        return port.sent();
    }

    /** Where the record begins that this thread reads, or the next one. */
    long place() {
        return port.received();
    }

    void report(int thread, int given) {
        port.given(thread, given);
    }

    void tasks(int thread, int delta) {
        port.tasks(thread, delta);
    }

    void reportDone(int thread, int done) {
        port.done(thread, done);
    }

    /** Returns when the threads of the players have got this much of what the core has sent, or after a time. Not for this thread. */
    void catchUp(long sent, long limit) {
        if (handed - sent >= 0) {
            return;
        }
        long begin = System.nanoTime();
        for (int round = 0; handed - sent < 0 && !isShuttingDown(); round++) {
            long waited = System.nanoTime() - begin;
            if (round < SPINS) {
                Thread.onSpinWait();
            } else if (waited < PATIENT_AFTER) {
                Thread.yield();
            } else if (waited < limit) {
                LockSupport.parkNanos(NAP);
            } else {
                return;
            }
        }
    }

    @Override
    protected void run() {
        while (!isShuttingDown()) {
            try {
                boolean worked = read();
                worked |= runTasks();
                if (!worked) {
                    port.sleep(delayNanos(System.nanoTime()), this::hasTasks);
                }
            } catch (Throwable e) {
                logger.log(Level.SEVERE, "The network thread of the plugins failed", e);
                LockSupport.parkNanos(RECOVERY); // or what fails all the time fills the disk with this line
            }
        }
        while (!confirmShutdown()) {
            continue;
        }
    }

    private boolean runTasks() {
        long now = getCurrentTimeNanos();
        int timers = 0;
        for (Runnable due; timers < TASKS_AT_ONCE && (due = pollScheduledTask(now)) != null; timers++) {
            safeExecute(due);
        }
        int count = 0;
        for (Runnable task; count < TASKS_AT_ONCE && hasTasks() && (task = pollTask()) != null; count++) {
            safeExecute(task);
        }
        afterRunningAllTasks();
        updateLastExecutionTime();
        return count > 0 || timers > 0;
    }

    @Override
    protected void wakeup(boolean inEventLoop) {
        if (!inEventLoop) {
            port.wake();
        }
    }
}
