package gopher.link;

import gopher.boot.Exit;
import gopher.gen.Event;
import gopher.gen.Events;
import gopher.gen.In;
import gopher.gen.Layout;
import gopher.gen.OpException;
import gopher.gen.Out;
import gopher.gen.Port;
import java.io.IOException;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.locks.LockSupport;
import java.util.concurrent.locks.ReentrantLock;
import java.util.function.Consumer;

/** The channel shared by every thread but the server thread. Async events of the core arrive here too. */
final class AsyncPort {
    private static final long RETRY_NANOS = 20_000;
    private static final int PLAYER_MESSAGE = 122;

    private final Region region;
    private final Ring down;
    private final Ring up;
    private final Doorbell doorbell;
    private final int fragment;
    private final Consumer<Event> events;
    private final Runnable dump;
    private final Loss loss;
    private final ReentrantLock writeLock = new ReentrantLock();
    private final AtomicInteger lastId = new AtomicInteger();
    private final AtomicLong changes = new AtomicLong();
    private final Map<Integer, Request> requests = new ConcurrentHashMap<>();
    private final ExecutorService workers;

    private static final class Request {
        private final Thread caller = Thread.currentThread();
        private In answer;
        private boolean failed;
        private volatile boolean done;
    }

    AsyncPort(Region region, Doorbell doorbell, Consumer<Event> events, Runnable dump, Loss loss) {
        this.region = region;
        this.doorbell = doorbell;
        this.events = events;
        this.dump = dump;
        this.loss = loss;
        down = region.ring(Layout.ASYNC_CHANNEL, false);
        up = region.ring(Layout.ASYNC_CHANNEL, true);
        fragment = region.fragmentSize(Layout.ASYNC_CHANNEL);
        AtomicInteger sequence = new AtomicInteger();
        workers = Executors.newCachedThreadPool(task -> daemon(task, "Async event " + sequence.incrementAndGet()));
        daemon(this::read, "Bridge reader").start();
    }

    private static Thread daemon(Runnable task, String name) {
        Thread thread = new Thread(task, name);
        thread.setDaemon(true);
        return thread;
    }

    /** Grows with everything that other threads may have changed in the core. */
    long changes() {
        return changes.get();
    }

    /** A port for one op. It keeps no reference to the thread, so plugin threads leave nothing behind. */
    Port open() {
        return new Port() {
            @Override
            public In call(int op) {
                changes.incrementAndGet();
                try {
                    return ask(op);
                } finally {
                    changes.incrementAndGet();
                }
            }

            @Override
            public In ask(int op) {
                Request request = new Request();
                int id = lastId.incrementAndGet();
                requests.put(id, request);
                write(Layout.CALL, op, id, out);
                await(request);
                if (request.failed) {
                    throw Failure.read(request.answer);
                }
                return request.answer;
            }

            @Override
            public void send(int op) {
                // Chat sent from here goes to the connection. Delivery to a command
                // block waits for the next tick, which already starts a new moment.
                if (op != PLAYER_MESSAGE) {
                    changes.incrementAndGet();
                }
                write(Layout.ONEWAY, op, 0, out);
            }
        };
    }

    private static void await(Request request) {
        boolean interrupted = false;
        while (!request.done) {
            LockSupport.park(request);
            interrupted |= Thread.interrupted();
        }
        if (interrupted) {
            Thread.currentThread().interrupt();
        }
    }

    private void write(int kind, int number, int id, Out out) {
        try {
            boolean bell;
            writeLock.lock();
            try {
                bell = writeLocked(kind, number, id, out);
            } finally {
                writeLock.unlock();
            }
            if (bell) {
                doorbell.ring();
            }
        } catch (IOException e) {
            loss.of(Exit.CORE_LOST, "The connection to the core ended", e);
        }
    }

    private boolean writeLocked(int kind, int number, int id, Out out) throws IOException {
        int size = out.size();
        int from = 0;
        do {
            int length = Math.min(size - from, fragment);
            int flags = from + length < size ? Layout.MORE : 0;
            long payload = up.reserve(kind, flags, number, id, length);
            while (payload < 0) {
                if (up.publish()) {
                    doorbell.ring();
                }
                pause();
                payload = up.reserve(kind, flags, number, id, length);
            }
            out.copyTo(from, region.memory, payload, length);
            from += length;
        } while (from < size);
        return up.publish();
    }

    /** Lets the core make room. An interrupted thread would not sleep at all, so the flag is put aside. */
    static void pause() {
        boolean interrupted = Thread.interrupted();
        LockSupport.parkNanos(RETRY_NANOS);
        if (interrupted) {
            Thread.currentThread().interrupt();
        }
    }

    private void read() {
        try {
            In in = new In();
            while (true) {
                long record = down.next();
                if (record < 0) {
                    down.waitForRecord(true);
                    if (!down.hasRecord()) {
                        doorbell.await();
                    }
                    down.waitForRecord(false);
                    continue;
                }
                long header = region.memory.get(Region.LONG, record);
                int length = (int) header;
                int id = (int) region.memory.get(Region.LONG, record + 8);
                in.add(region.memory, record + Layout.HEADER, length);
                if (down.release(length)) {
                    doorbell.ring();
                }
                if ((header >>> 40 & Layout.MORE) == 0) {
                    deliver((int) (header >>> 32) & 0xFF, (int) (header >>> 48), id, in);
                    in = new In();
                }
            }
        } catch (IOException e) {
            loss.of(Exit.CORE_LOST, "The connection to the core ended", e);
        } catch (RuntimeException | Error e) {
            loss.of(Exit.BROKEN_CHANNEL, "The answers of the core cannot be read any more", e);
        }
    }

    private void deliver(int kind, int number, int id, In in) throws IOException {
        switch (kind) {
            case Layout.RETURN, Layout.ERROR -> {
                Request request = requests.remove(id);
                if (request == null) {
                    throw new IOException("answer to unknown request " + id);
                }
                request.answer = in;
                request.failed = kind == Layout.ERROR;
                request.done = true;
                LockSupport.unpark(request.caller);
            }
            case Layout.EVENT -> {
                Event event = Events.read(number, in);
                try {
                    workers.execute(() -> handle(event, id));
                } catch (RejectedExecutionException | OutOfMemoryError noThread) {
                    fail(event, id, noThread);
                }
            }
            case Layout.ONEWAY -> dump.run();
            default -> throw new IOException("unexpected record of kind " + kind);
        }
    }

    private void handle(Event event, int id) {
        Out out = new Out();
        try {
            events.accept(event);
            event.answer(out);
        } catch (Throwable e) {
            fail(event, id, e);
            return;
        }
        write(Layout.RETURN, 0, id, out);
    }

    private void fail(Event event, int id, Throwable failure) {
        if (!(failure instanceof OpException)) {
            Failure.log("Event " + event.number, failure);
        }
        Out out = new Out();
        Failure.write(out, failure);
        write(Layout.ERROR, 0, id, out);
    }

    void stop() {
        workers.shutdown();
    }
}
