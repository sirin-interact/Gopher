package gopher.nms;

import io.netty.channel.DefaultEventLoop;
import io.netty.channel.EventLoopGroup;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.Executor;
import java.util.logging.Level;
import java.util.logging.Logger;

/**
 * One of the threads that plugins know as the network threads of the server. It runs the pipelines of its players, so that
 * a plugin that takes its time with the packet of one of them holds up only those. What the core sent before a plugin gave
 * it work is always handled before that work.
 */
final class PacketWorker extends DefaultEventLoop {
    private final PacketLoop reader;
    private final Logger logger;
    /** What the reading thread has for this one, and only that thread uses. */
    private List<Runnable> next = new ArrayList<>();

    PacketWorker(EventLoopGroup crew, Executor executor, PacketLoop reader, Logger logger) {
        super(crew, executor);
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

    /**
     * Work from elsewhere waits until this thread has got everything that the core had sent by then, and goes behind it.
     * All of it takes this detour, so that it keeps its order.
     */
    private Runnable inOrder(Runnable task) {
        return inEventLoop() ? task : () -> {
            reader.catchUp();
            super.execute(task);
        };
    }

    /** Takes what a record of the core means for a connection of this thread. Only the reading thread calls it. */
    void take(Runnable record) {
        next.add(record);
    }

    /** Lets this thread do what it has been given since the last time, in that order. Only the reading thread calls it. */
    void handOver() {
        if (next.isEmpty()) {
            return;
        }
        List<Runnable> batch = next;
        next = new ArrayList<>(batch.size());
        super.execute(() -> {
            for (Runnable record : batch) {
                try {
                    record.run();
                } catch (Throwable e) {
                    logger.log(Level.SEVERE, "A network thread of the plugins failed", e);
                }
            }
        });
    }
}
