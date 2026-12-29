package gopher.nms;

import gopher.link.PacketPort;
import io.netty.channel.SingleThreadEventLoop;
import io.netty.util.concurrent.DefaultThreadFactory;
import java.io.IOException;
import java.util.logging.Level;
import java.util.logging.Logger;

/**
 * The thread that plugins know as the network thread of the server. It reads what the core sends and runs the pipelines of
 * all players. What the core sent before a plugin gave it work is always read before that work.
 */
final class PacketLoop extends SingleThreadEventLoop {
    private static final int RECORDS_AT_ONCE = 256;
    private static final int TASKS_AT_ONCE = 256;

    private final PacketPort port;
    private final Connections connections;
    private final Logger logger;
    private boolean open;

    PacketLoop(PacketPort port, Connections connections, Logger logger) {
        super(null, new DefaultThreadFactory("Netty Server IO", true), false);
        this.port = port;
        this.connections = connections;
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
        return inEventLoop() ? task : () -> {
            while (read()) {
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
            int count = port.receive(connections, RECORDS_AT_ONCE);
            connections.flush();
            return count > 0;
        } catch (IOException e) {
            throw new IllegalStateException("the core does not answer any more", e);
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
            }
        }
        while (!confirmShutdown()) {
            continue;
        }
    }

    private boolean runTasks() {
        long now = getCurrentTimeNanos();
        for (Runnable due = pollScheduledTask(now); due != null; due = pollScheduledTask(now)) {
            safeExecute(due);
        }
        int count = 0;
        for (Runnable task; count < TASKS_AT_ONCE && hasTasks() && (task = pollTask()) != null; count++) {
            safeExecute(task);
        }
        afterRunningAllTasks();
        updateLastExecutionTime();
        return count > 0;
    }

    @Override
    protected void wakeup(boolean inEventLoop) {
        if (!inEventLoop) {
            port.wake();
        }
    }
}
