package gopher.nms;

import gopher.gen.Layout;
import io.netty.channel.Channel;
import io.netty.channel.ChannelFuture;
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
    private final PacketLoop[] readers;
    private final PacketWorker[] workers;

    static int sizeForHost() {
        return Math.clamp(Runtime.getRuntime().availableProcessors() / 2, 1, Layout.THREADS);
    }

    PacketCrew(PacketLoop[] readers, Logger logger) {
        super(readers.length, new DefaultThreadFactory("Netty Server IO", true), readers, logger, new AtomicInteger());
        this.readers = readers;
        workers = new PacketWorker[readers.length];
        forEach(thread -> {
            PacketWorker worker = (PacketWorker) thread;
            workers[worker.number()] = worker;
        });
    }

    PacketWorker worker(int id) {
        return workers[Integer.remainderUnsigned(id, workers.length)];
    }

    @Override
    public ChannelFuture register(Channel channel) {
        if (channel instanceof PlayerChannel player && player.wire() instanceof PlayerConnection connection) {
            return worker(connection.id).register(player);
        }
        return super.register(channel);
    }

    /**
     * Wait for the reader to hand over the last records and for every worker to finish its batch.
     * A listener may itself be waiting for the server thread, so the whole crew shares one deadline.
     */
    boolean drain(long timeout, TimeUnit unit) throws InterruptedException {
        CountDownLatch done = new CountDownLatch(executorCount());
        try {
            for (PacketWorker worker : workers) {
                readers[worker.number()].execute(() -> worker.execute(done::countDown));
            }
        } catch (RejectedExecutionException closed) {
            // A plugin can shut down the event loop. The others must still be disabled.
            return false;
        }
        return done.await(timeout, unit);
    }

    @Override
    protected EventLoop newChild(Executor executor, Object... args) {
        int number = ((AtomicInteger) args[2]).getAndIncrement();
        PacketLoop[] loops = (PacketLoop[]) args[0];
        return new PacketWorker(this, executor, number, loops[number], (Logger) args[1]);
    }
}
