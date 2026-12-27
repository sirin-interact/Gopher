package gopher.peer;

import static gopher.peer.Shared.LONG;
import static gopher.peer.Shared.MEM;

import gopher.gen.Calls;
import gopher.gen.Err;
import gopher.gen.Event;
import gopher.gen.Events;
import gopher.gen.In;
import gopher.gen.Layout;
import gopher.gen.OpException;
import gopher.gen.Out;
import gopher.gen.Port;
import java.util.function.Consumer;

/** The channel of the server thread. */
final class MainPort extends Port {
    private static final int SPINS_PER_CLOCK = 32;

    private final Ring down = new Ring(Layout.MAIN_CHANNEL, false);
    private final Ring up = new Ring(Layout.MAIN_CHANNEL, true);
    private final Door door;
    private final Calls calls;
    private final Consumer<Event> handler;
    private final In in = new In();
    private final long budget = MEM.get(Shared.INT, Layout.OFF_SPIN);

    private int seq;
    private int misses;
    private int skip;
    private boolean soon;
    private boolean interrupted;
    private boolean broken;

    private int kind;
    private int method;
    private int id;

    MainPort(Door door, Calls calls, Consumer<Event> handler) {
        this.door = door;
        this.calls = calls;
        this.handler = handler;
    }

    void run() {
        out.reset();
        out.i64(Layout.SCHEMA);
        write(Layout.HELLO, 0, 0);
        for (;;) {
            receive();
            dispatch();
        }
    }

    @Override
    public In call(int op) {
        try {
            int mine = ++seq;
            write(Layout.CALL, op, mine);
            for (;;) {
                receive();
                if (kind == Layout.RETURN || kind == Layout.ERROR) {
                    if (id != mine) {
                        Shared.die(73, "answer to " + id + " while waiting for " + mine);
                    }
                    restore();
                    if (kind == Layout.ERROR) {
                        throw new OpException(Err.read(in), in.str());
                    }
                    return in;
                }
                dispatch();
            }
        } catch (StackOverflowError e) {
            broken = true;
            throw e;
        }
    }

    @Override
    public void send(int op) {
        write(Layout.ONEWAY, op, 0);
    }

    /** Every call gets exactly one answer, whatever a handler throws. */
    private void dispatch() {
        int k = kind;
        int m = method;
        int answerTo = id;
        if (k == Layout.PREWAKE) {
            soon = true;
            return;
        }
        int answer = Layout.RETURN;
        try {
            restore();
            if (k == Layout.EVENT) {
                Event e = Events.read(m, in);
                handler.accept(e);
                out.reset();
                e.answer(out);
            } else {
                Calls.run(calls, m, in, out);
            }
        } catch (Throwable t) {
            if (broken) {
                Shared.die(74, "the stack ended inside the transport");
            }
            answer = Layout.ERROR;
            out.reset();
            out.u8(Err.INTERNAL.ordinal());
            out.str(t.getClass().getName());
        }
        if (k != Layout.ONEWAY) {
            write(answer, 0, answerTo);
        }
    }

    /** Gives plugin code the interrupt back that ended a sleep. */
    private void restore() {
        if (interrupted) {
            interrupted = false;
            Thread.currentThread().interrupt();
        }
    }

    /** Writes a record as it is, to test what the core does with it. */
    void raw(int k, int flags, int m, int i, int length, byte[] body) {
        long p = up.reserve(k, flags, m, i, body.length);
        MEM.set(LONG, p - Layout.HEADER, length & 0xffffffffL | (long) k << 32 | (long) flags << 40 | (long) m << 48);
        java.lang.foreign.MemorySegment.copy(body, 0, MEM, java.lang.foreign.ValueLayout.JAVA_BYTE, p, body.length);
        up.publish();
        door.ring();
    }

    private void write(int k, int m, int i) {
        int from = 0;
        do {
            int n = Math.min(out.size() - from, MEM.get(Shared.INT, Layout.OFF_TABLE + Layout.TABLE_FRAGMENT));
            int flags = from + n < out.size() ? Layout.MORE : 0;
            long p;
            while ((p = up.reserve(k, flags, m, i, n)) < 0) {
                // The core always empties this ring while the server thread runs.
                if (up.publish()) {
                    door.ring();
                }
                Thread.onSpinWait();
            }
            out.copyTo(from, MEM, p, n);
            from += n;
        } while (from < out.size());
        if (up.publish()) {
            door.ring();
        }
    }

    private void receive() {
        in.reset();
        boolean more;
        do {
            long p;
            while ((p = down.peek()) < 0) {
                block();
            }
            long word = MEM.get(LONG, p);
            int n = (int) word;
            kind = (int) (word >>> 32) & 0xff;
            more = (word >>> 40 & Layout.MORE) != 0;
            method = (int) (word >>> 48);
            id = (int) MEM.get(LONG, p + 8);
            in.add(MEM, p + Layout.HEADER, n);
            if (down.release(n)) {
                door.ring();
            }
        } while (more);
    }

    private boolean spin() {
        long limit = budget;
        if (soon && budget > 0) {
            limit = 2 * budget;
            soon = false;
        } else if (skip > 0) {
            skip--;
            return false;
        }
        if (limit == 0) {
            return false;
        }
        long end = System.nanoTime() + limit;
        for (int i = 1; ; i++) {
            if (down.readable()) {
                misses = 0;
                return true;
            }
            Thread.onSpinWait();
            if (i % SPINS_PER_CLOCK == 0 && System.nanoTime() >= end) {
                if (++misses >= 3) {
                    skip = 32;
                }
                return false;
            }
        }
    }

    private void block() {
        if (spin()) {
            return;
        }
        down.waiting(true);
        if (!down.readable()) {
            interrupted |= door.sleep();
        }
        down.waiting(false);
    }
}
