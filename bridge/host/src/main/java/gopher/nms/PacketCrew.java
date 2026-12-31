package gopher.nms;

import io.netty.channel.EventLoop;
import io.netty.channel.MultithreadEventLoopGroup;
import io.netty.util.concurrent.DefaultThreadFactory;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.Executor;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.logging.Logger;

/** The threads among which the connections of the players are shared out, as on a real server. */
final class PacketCrew extends MultithreadEventLoopGroup {
    /** A real server has four of them unless its owner says otherwise. */
    private static final int MOST = 4;
    private final PacketLoop reader;

    PacketCrew(PacketLoop reader, Logger logger) {
        this(Math.clamp(Runtime.getRuntime().availableProcessors() / 2, 1, MOST), reader, logger);
    }

    PacketCrew(int threads, PacketLoop reader, Logger logger) {
        super(threads, new DefaultThreadFactory("Netty Server IO", true), reader, logger, new AtomicInteger());
        this.reader = reader;
    }

    /**
     * Wait for the reader to hand over the last records and for every worker to finish its batch.
     * A listener may itself be waiting for the server thread, so the whole crew shares one deadline.
     */
    boolean drain(long timeout, TimeUnit unit) throws InterruptedException {
        CountDownLatch done = new CountDownLatch(executorCount());
        try {
            reader.execute(() -> forEach(worker -> worker.execute(done::countDown)));
        } catch (RejectedExecutionException closed) {
            // A plugin can shut down the event loop. The others must still be disabled.
            return false;
        }
        return done.await(timeout, unit);
    }

    @Override
    protected EventLoop newChild(Executor executor, Object... args) {
        return new PacketWorker(this, executor, ((AtomicInteger) args[2]).getAndIncrement(), (PacketLoop) args[0], (Logger) args[1]);
    }
}
