package gopher.link;

import gopher.boot.Exit;
import gopher.gen.Calls;
import gopher.gen.Event;
import gopher.gen.Events;
import gopher.gen.In;
import gopher.gen.Layout;
import gopher.gen.Port;
import java.io.IOException;
import java.util.function.Consumer;

/**
 * The channel of the server thread. Either the core or this thread works, never both: while an op is under way, the
 * core may call back, and those calls run nested inside the op. Core checks the stack before every op, so it cannot end
 * in here.
 */
final class MainPort extends Port {
    private static final int SPINS_PER_CLOCK = 32;
    private static final int MISSES_ALLOWED = 3;
    private static final int WAITS_SKIPPED = 32;

    private final Region region;
    private final Ring down;
    private final Ring up;
    private final Doorbell doorbell;
    private final Calls calls;
    private final Consumer<Event> events;
    private final Loss loss;
    private final In in = new In();
    private final int fragment;
    private final long spinNanos;

    private int lastId;
    private int misses;
    private int skipped;
    private boolean workIsNear;
    private boolean interrupted;
    private int current;

    private int kind;
    private int method;
    private int id;

    MainPort(Region region, Doorbell doorbell, Calls calls, Consumer<Event> events, Loss loss) {
        this.region = region;
        this.doorbell = doorbell;
        this.calls = calls;
        this.events = events;
        this.loss = loss;
        down = region.ring(Layout.MAIN_CHANNEL, false);
        up = region.ring(Layout.MAIN_CHANNEL, true);
        fragment = region.fragmentSize(Layout.MAIN_CHANNEL);
        spinNanos = region.spinNanos();
    }

    /** Greets the core and serves it until the connection ends. */
    void serve() throws IOException {
        out.reset();
        out.i64(Layout.SCHEMA);
        write(Layout.HELLO, 0, 0);
        while (true) {
            receive();
            dispatch();
        }
    }

    /** Number of the event, or CALL_FLAG plus the number of the call, that runs now. */
    int current() {
        return current;
    }

    @Override
    public In call(int op) {
        try {
            int expected = ++lastId;
            write(Layout.CALL, op, expected);
            while (true) {
                receive();
                if (kind != Layout.RETURN && kind != Layout.ERROR) {
                    dispatch();
                    continue;
                }
                if (id != expected) {
                    throw new IOException("answer to " + id + " while waiting for " + expected);
                }
                restoreInterrupt();
                if (kind == Layout.ERROR) {
                    throw Failure.read(in);
                }
                return in;
            }
        } catch (IOException | StackOverflowError e) {
            loss.of(Exit.BROKEN_CHANNEL, "The connection to the core broke during op " + op, e);
            throw new IllegalStateException(e);
        }
    }

    @Override
    public void send(int op) {
        try {
            write(Layout.ONEWAY, op, 0);
            restoreInterrupt();
        } catch (IOException | StackOverflowError e) {
            loss.of(Exit.BROKEN_CHANNEL, "The connection to the core broke during op " + op, e);
        }
    }

    /** Every call gets exactly one answer, whatever a handler throws. */
    private void dispatch() throws IOException {
        int receivedKind = kind;
        int number = method;
        int answerTo = id;
        if (receivedKind == Layout.PREWAKE) {
            workIsNear = true;
            return;
        }
        int outer = current;
        int answer = Layout.RETURN;
        try {
            restoreInterrupt();
            if (receivedKind == Layout.EVENT) {
                current = number;
                Event event = Events.read(number, in);
                events.accept(event);
                out.reset();
                event.answer(out);
            } else {
                current = Layout.CALL_FLAG + number;
                Calls.run(calls, number, in, out);
            }
        } catch (Throwable e) {
            answer = Layout.ERROR;
            Failure.log((receivedKind == Layout.EVENT ? "Event " : "Call ") + number, e);
            Failure.write(out, e);
        } finally {
            current = outer;
        }
        if (receivedKind != Layout.ONEWAY) {
            write(answer, 0, answerTo);
        }
    }

    /** Hands an interrupt that arrived while this thread slept to the code it was meant for. */
    private void restoreInterrupt() {
        if (interrupted) {
            interrupted = false;
            Thread.currentThread().interrupt();
        }
    }

    private void write(int recordKind, int number, int recordId) throws IOException {
        int size = out.size();
        int from = 0;
        do {
            int length = Math.min(size - from, fragment);
            int flags = from + length < size ? Layout.MORE : 0;
            long payload = up.reserve(recordKind, flags, number, recordId, length);
            while (payload < 0) {
                flush();
                awaitRoom(length);
                payload = up.reserve(recordKind, flags, number, recordId, length);
            }
            out.copyTo(from, region.memory, payload, length);
            from += length;
        } while (from < size);
        flush();
    }

    /** Sleeps at once: where cores are few, spinning would only keep the core from making room. */
    private void awaitRoom(int length) throws IOException {
        up.waitForRoom(true);
        if (!up.hasRoom(length)) {
            interrupted |= doorbell.await();
        }
        up.waitForRoom(false);
    }

    private void flush() throws IOException {
        if (up.publish()) {
            doorbell.ring();
        }
    }

    /** Reads the next whole message. It is copied out, so the record is free before anything else happens. */
    private void receive() throws IOException {
        in.reset();
        boolean more;
        do {
            long record = down.next();
            while (record < 0) {
                awaitRecord();
                record = down.next();
            }
            long header = region.memory.get(Region.LONG, record);
            int length = (int) header;
            kind = (int) (header >>> 32) & 0xFF;
            more = (header >>> 40 & Layout.MORE) != 0;
            method = (int) (header >>> 48);
            id = (int) region.memory.get(Region.LONG, record + 8);
            in.add(region.memory, record + Layout.HEADER, length);
            if (down.release(length)) {
                doorbell.ring();
            }
        } while (more);
    }

    private void awaitRecord() throws IOException {
        if (spin()) {
            return;
        }
        down.waitForRecord(true);
        if (!down.hasRecord()) {
            interrupted |= doorbell.await();
        }
        down.waitForRecord(false);
    }

    /** Spins for a while, but gives it up for some time when it keeps failing. */
    private boolean spin() {
        if (spinNanos == 0) {
            return false;
        }
        long limit = spinNanos;
        if (workIsNear) {
            workIsNear = false;
            limit *= 2;
        } else if (skipped > 0) {
            skipped--;
            return false;
        }
        long end = System.nanoTime() + limit;
        for (int i = 1; ; i++) {
            if (down.hasRecord()) {
                misses = 0;
                return true;
            }
            Thread.onSpinWait();
            if (i % SPINS_PER_CLOCK == 0 && System.nanoTime() - end >= 0) {
                misses++;
                skipped = misses >= MISSES_ALLOWED ? WAITS_SKIPPED : 0;
                return false;
            }
        }
    }
}
