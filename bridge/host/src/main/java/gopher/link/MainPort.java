package gopher.link;

import gopher.boot.Exit;
import gopher.gen.Calls;
import gopher.gen.Event;
import gopher.gen.Events;
import gopher.gen.In;
import gopher.gen.Layout;
import gopher.gen.Port;
import java.io.IOException;
import java.util.ArrayList;
import java.util.List;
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
    private final int fragment;
    private final long spinNanos;

    private int lastId;
    private int misses;
    private int skipped;
    private boolean workIsNear;
    private boolean interrupted;
    private int current;
    /** Grows with everything that may have changed something in the core. */
    private long moment = 1;

    private In in = new In();
    private int kind;
    private int method;
    private int id;

    /** A message that wants no answer. */
    private record Note(int number, In in) {}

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
            next();
            dispatch(kind, method, id, in);
        }
    }

    /** Number of the event, or CALL_FLAG plus the number of the call, that runs now. */
    int current() {
        return current;
    }

    long moment() {
        return moment;
    }

    @Override
    public In call(int op) {
        moment++;
        try {
            return ask(op);
        } finally {
            moment++; // events may have run meanwhile
        }
    }

    @Override
    public In ask(int op) {
        try {
            int expected = ++lastId;
            write(Layout.CALL, op, expected);
            while (true) {
                next();
                if (kind != Layout.RETURN && kind != Layout.ERROR) {
                    dispatch(kind, method, id, in);
                    continue;
                }
                if (id != expected) {
                    throw new IOException("answer to " + id + " while waiting for " + expected);
                }
                restoreInterrupt();
                region.unanswered(false);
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
        moment++;
        try {
            write(Layout.ONEWAY, op, 0);
            region.unanswered(true);
            restoreInterrupt();
        } catch (IOException | StackOverflowError e) {
            loss.of(Exit.BROKEN_CHANNEL, "The connection to the core broke during op " + op, e);
        }
    }

    /**
     * Reads the next message that wants an answer or is one. Notes run just before it: what they set off may start ops,
     * and the core serves those only while it waits for this side. Before that it could have sent its next message, whose
     * handlers start ops of their own, and the answers would come in another order than expected here.
     */
    private void next() throws IOException {
        List<Note> notes = null;
        receive();
        while (kind == Layout.ONEWAY || kind == Layout.PREWAKE) {
            if (kind == Layout.PREWAKE) {
                workIsNear = true;
            } else {
                notes = notes == null ? new ArrayList<>() : notes;
                notes.add(new Note(method, in));
                in = new In();
            }
            receive();
        }
        if (notes == null) {
            return;
        }
        In message = in;
        int messageKind = kind;
        int messageMethod = method;
        int messageId = id;
        in = new In();
        for (Note note : notes) {
            dispatch(Layout.ONEWAY, note.number, 0, note.in);
        }
        in = message;
        kind = messageKind;
        method = messageMethod;
        id = messageId;
    }

    /** Every call gets exactly one answer, whatever a handler throws. */
    private void dispatch(int receivedKind, int number, int answerTo, In in) throws IOException {
        int outer = current;
        int answer = Layout.RETURN;
        moment++;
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
            moment++;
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
        if (Handover.USED) {
            Handover.give();
            return;
        }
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
        if (Handover.USED) {
            Handover.give();
            return;
        }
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
