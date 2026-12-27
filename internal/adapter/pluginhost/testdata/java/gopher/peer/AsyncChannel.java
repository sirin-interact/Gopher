package gopher.peer;

import static gopher.peer.Shared.LONG;
import static gopher.peer.Shared.MEM;

import gopher.gen.Err;
import gopher.gen.Event;
import gopher.gen.Events;
import gopher.gen.In;
import gopher.gen.Layout;
import gopher.gen.OpException;
import gopher.gen.Out;
import gopher.gen.Port;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.locks.LockSupport;
import java.util.concurrent.locks.ReentrantLock;
import java.util.function.Consumer;

/** The channel every thread but the server thread shares. */
final class AsyncChannel {
    private final Ring down = new Ring(Layout.ASYNC_CHANNEL, false);
    private final Ring up = new Ring(Layout.ASYNC_CHANNEL, true);
    private final Door door;
    private final ReentrantLock lock = new ReentrantLock();
    private final AtomicInteger seq = new AtomicInteger();
    private final ConcurrentHashMap<Integer, Pending> waiting = new ConcurrentHashMap<>();
    private final Consumer<Event> handler;
    private final ExecutorService workers = Executors.newCachedThreadPool(r -> {
        Thread t = new Thread(r, "async event");
        t.setDaemon(true);
        return t;
    });
    private final ThreadLocal<ThreadPort> ports = ThreadLocal.withInitial(ThreadPort::new);

    private static final class Pending {
        final Thread thread = Thread.currentThread();
        In answer;
        boolean failed;
        volatile boolean done;
    }

    private final class ThreadPort extends Port {
        @Override
        public In call(int op) {
            Pending p = new Pending();
            int id = seq.incrementAndGet();
            waiting.put(id, p);
            write(Layout.CALL, op, id, out);
            boolean interrupted = false;
            while (!p.done) {
                LockSupport.park(p);
                interrupted |= Thread.interrupted();
            }
            if (interrupted) {
                p.thread.interrupt();
            }
            if (p.failed) {
                throw new OpException(Err.read(p.answer), p.answer.str());
            }
            return p.answer;
        }

        @Override
        public void send(int op) {
            write(Layout.ONEWAY, op, 0, out);
        }
    }

    AsyncChannel(Door door, Consumer<Event> handler) {
        this.door = door;
        this.handler = handler;
        Thread reader = new Thread(this::read, "bridge reader");
        reader.setDaemon(true);
        reader.start();
    }

    Port port() {
        return ports.get();
    }

    void write(int kind, int method, int id, Out out) {
        boolean bell;
        lock.lock();
        try {
            int from = 0;
            do {
                int n = Math.min(out.size() - from, MEM.get(Shared.INT, Layout.OFF_TABLE + Layout.TABLE_FRAGMENT));
                int flags = from + n < out.size() ? Layout.MORE : 0;
                long p;
                while ((p = up.reserve(kind, flags, method, id, n)) < 0) {
                    if (up.publish()) {
                        door.ring();
                    }
                    LockSupport.parkNanos(20_000);
                }
                out.copyTo(from, MEM, p, n);
                from += n;
            } while (from < out.size());
            bell = up.publish();
        } finally {
            lock.unlock();
        }
        if (bell) {
            door.ring();
        }
    }

    private void read() {
        In in = new In();
        for (;;) {
            long p = down.peek();
            if (p < 0) {
                down.waiting(true);
                if (!down.readable()) {
                    door.sleep();
                }
                down.waiting(false);
                continue;
            }
            long word = MEM.get(LONG, p);
            int n = (int) word;
            int kind = (int) (word >>> 32) & 0xff;
            int method = (int) (word >>> 48);
            int id = (int) MEM.get(LONG, p + 8);
            in.add(MEM, p + Layout.HEADER, n);
            if (down.release(n)) {
                door.ring();
            }
            if ((word >>> 40 & Layout.MORE) == 0) {
                in = deliver(kind, method, id, in);
            }
        }
    }

    /** Returns the buffer for the next message. */
    private In deliver(int kind, int method, int id, In in) {
        switch (kind) {
            case Layout.RETURN, Layout.ERROR -> {
                Pending p = waiting.remove(id);
                p.answer = in;
                p.failed = kind == Layout.ERROR;
                p.done = true;
                LockSupport.unpark(p.thread);
            }
            case Layout.EVENT -> {
                Event e = Events.read(method, in);
                workers.execute(() -> {
                    Out out = new Out();
                    int answer = Layout.RETURN;
                    try {
                        handler.accept(e);
                        e.answer(out);
                    } catch (Throwable t) {
                        answer = Layout.ERROR;
                        out.reset();
                        out.u8(Err.INTERNAL.ordinal());
                        out.str(t.toString());
                    }
                    write(answer, 0, id, out);
                });
            }
            case Layout.ONEWAY -> Peer.dumpStacks();
            default -> Shared.die(75, "unexpected record kind " + kind);
        }
        return new In();
    }
}
