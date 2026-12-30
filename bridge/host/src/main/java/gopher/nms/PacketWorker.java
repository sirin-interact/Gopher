package gopher.nms;

import io.netty.channel.DefaultEventLoop;
import io.netty.channel.EventLoopGroup;
import java.util.ArrayList;
import java.util.List;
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
    /** What the core has sent for a player of this thread, and where that begins in the channel. */
    private record Sent(long place, Runnable work) {}

    private final int number;
    private final PacketLoop reader;
    private final Logger logger;
    /** What the reading thread has for this one, and only that thread uses. */
    private List<Sent> next = new ArrayList<>();
    private int given;
    private final Queue<Sent> sent = new ConcurrentLinkedQueue<>();
    private int done;
    /** How far the core had come at each piece of work from the server thread that still waits. */
    private final Queue<Long> marks = new ConcurrentLinkedQueue<>();

    PacketWorker(EventLoopGroup crew, Executor executor, int number, PacketLoop reader, Logger logger) {
        super(crew, executor);
        this.number = number;
        this.reader = reader;
        this.logger = logger;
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
        super.execute(inOrder(PacketLine.placed(task)));
    }

    @Override
    public void lazyExecute(Runnable task) {
        super.lazyExecute(inOrder(PacketLine.placed(task)));
    }

    /** Work of the server thread goes behind what the core has sent by now, which may not have been read yet, and before all that follows. */
    private Runnable inOrder(Runnable task) {
        if (inEventLoop()) {
            return task;
        }
        if (!reader.settle()) {
            return () -> late(task);
        }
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
        next.add(new Sent(reader.place(), record));
    }

    /** Lets this thread do what it has been given since the last time, in that order, and something at the end. Only the reading thread calls it. */
    void handOver(Runnable last) {
        if (next.isEmpty()) {
            return;
        }
        long end = reader.place();
        given += next.size();
        reader.report(number, given);
        sent.addAll(next);
        next.clear();
        super.execute(() -> {
            follow(end);
            last.run();
        });
    }

    /** Does what begins before a place in the channel. */
    private void follow(long end) {
        for (Sent record = sent.peek(); record != null && record.place - end < 0; record = sent.peek()) {
            sent.remove();
            try {
                record.work.run();
            } catch (Throwable e) {
                logger.log(Level.SEVERE, "A network thread of the plugins failed", e);
            }
            reader.reportDone(number, ++done);
        }
    }
}
