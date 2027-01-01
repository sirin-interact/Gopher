package gopher.nms;

import io.netty.channel.DefaultEventLoop;
import io.netty.channel.EventLoopGroup;
import java.util.Arrays;
import java.util.Queue;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.concurrent.Executor;
import java.util.logging.Level;
import java.util.logging.Logger;

/**
 * One of the threads that plugins know as the network threads of the server. It runs the pipelines of its players, so that
 * a plugin that takes its time with the packet of one of them holds up only those. On a real server the packets of the game
 * and those of plugins come from the server thread, so here, too, what that thread sends in both ways keeps its order.
 */
final class PacketWorker extends DefaultEventLoop {
    /** One publication per hand-over. A server-thread barrier may split it at any record. */
    private sealed interface Delivery {}

    private record Single(long place, Runnable work) implements Delivery {}

    private record Batch(long[] places, Runnable[] work) implements Delivery {}

    private final int number;
    private final PacketLoop reader;
    /** Serialises only task publication with this reader, never execution or ring I/O. */
    private final Object publication = new Object();
    private final Logger logger;
    /** What the reading thread has for this one, and only that thread uses. */
    private final long[] places = new long[PacketLoop.RECORDS_AT_ONCE];
    private final Runnable[] next = new Runnable[PacketLoop.RECORDS_AT_ONCE];
    private int count;
    private int given;
    private final Queue<Delivery> sent = new ConcurrentLinkedQueue<>();
    /** Only this worker advances the cursor. */
    private int cursor;
    private int done;
    /** How far the core had come at each piece of work from the server thread that still waits. */
    private final Queue<Long> marks = new ConcurrentLinkedQueue<>();

    PacketWorker(EventLoopGroup crew, Executor executor, int number, PacketLoop reader, Logger logger) {
        super(crew, executor);
        this.number = number;
        this.reader = reader;
        this.logger = logger;
    }

    int number() {
        return number;
    }

    /** Netty's own loop would end with the first task of a plugin that fails, and nobody on this thread could play any more. */
    @Override
    protected void run() {
        do {
            Runnable task = takeTask();
            if (task != null) {
                safeExecute(task);
                updateLastExecutionTime();
            }
        } while (!confirmShutdown());
    }

    @Override
    public void execute(Runnable task) {
        enqueue(PacketLine.placed(task, this), false);
    }

    @Override
    public void lazyExecute(Runnable task) {
        enqueue(PacketLine.placed(task, this), true);
    }

    private void enqueue(Runnable task, boolean lazy) {
        reader.tasks(number, 1);
        boolean accepted = false;
        try {
            if (inEventLoop()) {
                // A handler can defer a write past the mark being processed
                // now. Keep its place visible to direct packets as well.
                publish(counted(task), lazy);
            } else if (reader.settle()) {
                // No later batch can slip between sampling the server's
                // position and appending its task to the event loop.
                synchronized (publication) {
                    publish(counted(inOrder(task)), lazy);
                }
            } else {
                publish(counted(() -> late(task)), lazy);
            }
            accepted = true;
        } finally {
            if (!accepted) {
                reader.tasks(number, -1);
            }
        }
    }

    private void publish(Runnable task, boolean lazy) {
        if (lazy) {
            super.lazyExecute(task);
        } else {
            super.execute(task);
        }
    }

    private Runnable counted(Runnable task) {
        return () -> {
            try {
                task.run();
            } finally {
                reader.tasks(number, -1);
            }
        };
    }

    /** Work of the server thread goes behind what the core has sent by now, which may not have been read yet, and before all that follows. */
    private Runnable inOrder(Runnable task) {
        long now = reader.sent();
        marks.add(now);
        return () -> {
            marks.remove();
            followAll(now);
            task.run();
        };
    }

    /** Other threads do not know whether the core has done what they told it to do. So their work waits for whatever is there. */
    private void late(Runnable task) {
        long now = reader.sent();
        Long mark = marks.peek();
        followAll(mark != null && mark - now < 0 ? mark : now);
        task.run();
    }

    private void followAll(long end) {
        reader.catchUp(end, PacketLoop.LONGEST);
        follow(end);
    }

    /** Takes what a record of the core means for a connection of this thread. Only the reading thread calls it. */
    void take(Runnable record) {
        places[count] = reader.place();
        next[count++] = record;
    }

    /** Lets this thread do what it has been given since the last time, in that order, and something at the end. Only the reading thread calls it. */
    void handOver(Runnable last) {
        if (count == 0) {
            return;
        }
        long end = reader.place();
        given += count;
        reader.report(number, given);
        sent.add(count == 1 ? new Single(places[0], next[0])
                : new Batch(Arrays.copyOf(places, count), Arrays.copyOf(next, count)));
        Arrays.fill(next, 0, count, null);
        count = 0;
        synchronized (publication) {
            super.execute(() -> {
                follow(end);
                last.run();
            });
        }
    }

    /** Does what begins before a place in the channel. */
    private void follow(long end) {
        for (Delivery delivery; (delivery = sent.peek()) != null; ) {
            switch (delivery) {
                case Single(long place, Runnable work) -> {
                    if (place - end >= 0) {
                        return;
                    }
                    runRecord(work);
                }
                case Batch(long[] starts, Runnable[] tasks) -> {
                    while (cursor < tasks.length) {
                        if (starts[cursor] - end >= 0) {
                            return;
                        }
                        Runnable work = tasks[cursor];
                        tasks[cursor++] = null;
                        runRecord(work);
                    }
                    cursor = 0;
                }
            }
            sent.remove();
        }
    }

    private void runRecord(Runnable work) {
        try {
            work.run();
        } catch (Throwable e) {
            logger.log(Level.SEVERE, "A network thread of the plugins failed", e);
        }
        reader.reportDone(number, ++done);
    }
}
