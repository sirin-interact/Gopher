// An event bus with priorities, cancellation, inherited events, handlers
// found through annotations and called by MethodHandle.
import java.lang.annotation.ElementType;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import java.lang.annotation.Target;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.reflect.Modifier;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Comparator;
import java.util.List;
import java.util.Locale;

public class SrvEvents {

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    // --------------------------------------------------------------- events

    static class SrvEventsEvent {
        final int seq;
        String id;
        final List<String> trace = new ArrayList<>();
        final List<String> failures = new ArrayList<>();
        boolean cancelled;
        boolean silent;
        int runs;
        int skipped;

        SrvEventsEvent(String id, int seq) {
            this.id = id;
            this.seq = seq;
        }

        void mark(String name) {
            trace.add(name);
        }

        void fail(String name, Throwable t) {
            failures.add(name + "=" + t.getClass().getSimpleName() + ":" + t.getMessage());
        }

        String traceText() {
            return String.join(">", trace);
        }

        String failureText() {
            return String.join(";", failures);
        }
    }

    static class SrvEventsTick extends SrvEventsEvent {
        final long tick;

        SrvEventsTick(long tick) {
            super("tick", (int) tick);
            this.tick = tick;
        }
    }

    static final class SrvEventsJoin extends SrvEventsTick {
        final String name;

        SrvEventsJoin(long tick, String name) {
            super(tick);
            this.name = name;
            id = "join";
        }
    }

    static final class SrvEventsMove extends SrvEventsEvent {
        final double from;
        final double to;

        SrvEventsMove(double from, double to) {
            super("move", 0);
            this.from = from;
            this.to = to;
            id = "move";
        }
    }

    static final class SrvEventsClose extends SrvEventsEvent {
        SrvEventsClose() {
            super("close", 0);
        }
    }

    @Retention(RetentionPolicy.RUNTIME)
    @Target(ElementType.METHOD)
    @interface SrvEventsListen {
        int priority() default 0;

        boolean afterCancel() default false;
    }

    // ------------------------------------------------------------ listeners

    static class SrvEventsCounting {
        int calls;
        int seen;

        @SrvEventsListen(priority = 100)
        void onTick(SrvEventsTick e) {
            calls++;
            seen = e.seq;
            e.mark("count-high");
        }

        @SrvEventsListen(priority = 100)
        void onJoin(SrvEventsJoin e) {
            calls++;
            e.mark("join-high");
        }

        @SrvEventsListen(priority = 0)
        void onMove(SrvEventsMove e) {
            calls++;
            e.mark("move");
        }

        @SrvEventsListen(priority = -50)
        void onTickAgain(SrvEventsTick e) {
            calls++;
            e.mark("count-low");
        }
    }

    static final class SrvEventsCanceller {
        int calls;

        @SrvEventsListen(priority = 200)
        void cancel(SrvEventsJoin e) {
            calls++;
            e.cancelled = true;
            e.mark("cancel");
        }

        @SrvEventsListen(priority = 150, afterCancel = true)
        void afterCancel(SrvEventsJoin e) {
            calls++;
            e.mark("after-cancel");
        }
    }

    static final class SrvEventsUnregisterer {
        int calls;
        SrvEventsBus bus;

        @SrvEventsListen(priority = 10)
        void unregister(SrvEventsTick e) {
            calls++;
            e.mark("unregister");
            if (bus != null) {
                bus.unregisterLater(this);
            }
        }

        @SrvEventsListen(priority = 5)
        void after(SrvEventsTick e) {
            calls++;
            e.mark("after-unregistered");
        }
    }

    static final class SrvEventsThrower {
        int calls;

        @SrvEventsListen(priority = 60)
        void boom(SrvEventsTick e) {
            calls++;
            e.mark("boom");
            throw new IllegalStateException("boom");
        }

        @SrvEventsListen(priority = 55)
        void boomClass(SrvEventsTick e) {
            calls++;
            throw new ArithmeticException("/ by zero");
        }

        @SrvEventsListen(priority = 50)
        void boomMessage(SrvEventsTick e) {
            calls++;
            throw new IllegalArgumentException((String) null);
        }

        @SrvEventsListen(priority = 40)
        void afterBoom(SrvEventsTick e) {
            calls++;
            e.mark("after-boom");
        }
    }

    static final class SrvEventsSubclassListener {
        int calls;

        @SrvEventsListen(priority = 30)
        void onJoin(SrvEventsJoin e) {
            calls++;
            e.mark("subclass");
        }

        @SrvEventsListen(priority = 30)
        void onMove(SrvEventsMove e) {
            calls++;
            e.mark("wrong-param");
        }
    }

    static final class SrvEventsStatic {
        static int calls;

        @SrvEventsListen(priority = 250)
        static void onTick(SrvEventsTick e) {
            calls++;
            e.mark("static-first");
        }
    }

    static final class SrvEventsDeep extends SrvEventsCounting {
        @SrvEventsListen(priority = -80)
        void onTick(SrvEventsTick e) {
            e.mark("deep");
        }
    }

    static final class SrvEventsNotAListener {
        int calls;

        void onTick(SrvEventsTick e) {
            calls++;
        }

        @SrvEventsListen
        void badSignature() {
            calls++;
        }
    }

    // ------------------------------------------------------------- the bus

    static final class SrvEventsBus {
        record SrvEventsEntry(int priority, String key, MethodHandle handle, Object target,
                Class<?> eventClass, boolean afterCancel, int order) {

            int compare(SrvEventsEntry other) {
                if (priority != other.priority) {
                    return Integer.compare(other.priority, priority);
                }
                if (!key.equals(other.key)) {
                    return key.compareTo(other.key);
                }
                return Integer.compare(order, other.order);
            }
        }

        private final List<SrvEventsEntry> entries = new ArrayList<>();
        private final List<Object> pending = new ArrayList<>();
        int registrations;
        int unregistered;

        int registered() {
            return entries.size();
        }

        void register(Object listener) {
            for (Class<?> c = listener.getClass(); c != Object.class; c = c.getSuperclass()) {
                for (var m : c.getDeclaredMethods()) {
                    SrvEventsListen ann = m.getAnnotation(SrvEventsListen.class);
                    if (ann == null) {
                        continue;
                    }
                    registrations++;
                    if (m.getParameterCount() != 1 || !SrvEventsEvent.class.isAssignableFrom(
                            m.getParameterTypes()[0])) {
                        continue;
                    }
                    if (!Modifier.isStatic(m.getModifiers()) && !m.canAccess(listener)) {
                        m.setAccessible(true);
                    }
                    MethodHandle handle;
                    try {
                        handle = MethodHandles.lookup().unreflect(m);
                    } catch (IllegalAccessException e) {
                        continue;
                    }
                    entries.add(new SrvEventsEntry(ann.priority(),
                            c.getSimpleName() + "#" + m.getName(), handle,
                            Modifier.isStatic(m.getModifiers()) ? null : listener,
                            m.getParameterTypes()[0], ann.afterCancel(), entries.size()));
                }
            }
            Collections.sort(entries, (a, b) -> a.compare(b));
        }

        void unregisterLater(Object listener) {
            pending.add(listener);
        }

        int post(SrvEventsEvent event) {
            event.runs = 0;
            event.skipped = 0;
            for (SrvEventsEntry e : entries) {
                if (!e.eventClass().isAssignableFrom(event.getClass())) {
                    continue;
                }
                if (event.cancelled && !e.afterCancel()) {
                    event.skipped++;
                    continue;
                }
                try {
                    e.handle().invoke(e.target(), event);
                    event.runs++;
                } catch (Throwable t) {
                    event.fail(e.key(), t);
                }
            }
            if (!pending.isEmpty()) {
                for (Object listener : pending) {
                    remove(listener);
                }
                pending.clear();
            }
            return event.runs;
        }

        void remove(Object listener) {
            unregistered++;
            entries.removeIf(e -> e.target() == listener);
        }

        List<String> names() {
            List<String> names = new ArrayList<>();
            for (SrvEventsEntry e : entries) {
                names.add(e.key() + "@" + e.priority());
            }
            return names;
        }
    }

    // ------------------------------------------------------------ scenarios

    static SrvEventsBus fullBus() {
        SrvEventsBus bus = new SrvEventsBus();
        bus.register(new SrvEventsStatic());
        bus.register(new SrvEventsCounting());
        bus.register(new SrvEventsCanceller());
        bus.register(new SrvEventsThrower());
        bus.register(new SrvEventsSubclassListener());
        bus.register(new SrvEventsNotAListener());
        return bus;
    }

    static void orderAndNames() {
        SrvEventsBus bus = fullBus();
        s("order.registered", bus.registered());
        s("order.registrations", bus.registrations);
        s("order.names", bus.names());
        SrvEventsTick tick = new SrvEventsTick(1L);
        s("order.runs", bus.post(tick));
        s("order.trace", tick.traceText());
        s("order.failures", tick.failureText());
        s("order.skipped", tick.skipped);
    }

    static void cancellation() {
        SrvEventsBus bus = fullBus();
        SrvEventsJoin join = new SrvEventsJoin(7L, "alice");
        s("cancel.runs", bus.post(join));
        s("cancel.trace", join.traceText());
        s("cancel.skipped", join.skipped);
        s("cancel.cancelled", join.cancelled);
        SrvEventsTick tick = new SrvEventsTick(7L);
        s("cancel.tickRuns", bus.post(tick));
        s("cancel.tickTrace", tick.traceText());
    }

    static void throwingHandlers() {
        SrvEventsBus bus = fullBus();
        SrvEventsTick tick = new SrvEventsTick(2L);
        int runs = bus.post(tick);
        s("throw.runs", runs);
        s("throw.trace", tick.traceText());
        s("throw.failures", tick.failureText());
        s("throw.message", tick.failures.size());
        SrvEventsMove move = new SrvEventsMove(0.0, -0.0);
        bus.post(move);
        s("throw.moveTrace", move.traceText());
    }

    static void unregistration() {
        SrvEventsBus bus = new SrvEventsBus();
        SrvEventsUnregisterer first = new SrvEventsUnregisterer();
        first.bus = bus;
        SrvEventsUnregisterer second = new SrvEventsUnregisterer();
        second.bus = bus;
        bus.register(first);
        bus.register(second);
        s("unreg.registered", bus.registered());
        SrvEventsTick tick = new SrvEventsTick(3L);
        s("unreg.runs", bus.post(tick));
        s("unreg.trace", tick.traceText());
        s("unreg.afterRegistered", bus.registered());
        SrvEventsTick next = new SrvEventsTick(4L);
        s("unreg.secondRuns", bus.post(next));
        s("unreg.secondTrace", next.traceText());
        s("unreg.unregistered", bus.unregistered);
    }

    static void inheritance() {
        SrvEventsBus bus = new SrvEventsBus();
        bus.register(new SrvEventsDeep());
        SrvEventsJoin join = new SrvEventsJoin(5L, "bob");
        s("inherit.runs", bus.post(join));
        s("inherit.trace", join.traceText());
        s("inherit.seenSeq", new SrvEventsTick(9L).seq);
        SrvEventsMove move = new SrvEventsMove(1.0, 2.0);
        s("inherit.moveRuns", bus.post(move));
        s("inherit.moveTrace", move.traceText());
        s("inherit.closeRuns", bus.post(new SrvEventsClose()));
    }

    static void silentAndFlags() {
        SrvEventsBus bus = fullBus();
        SrvEventsJoin join = new SrvEventsJoin(6L, "carol");
        join.silent = true;
        s("flags.silentIsNotCancel", join.cancelled);
        bus.post(join);
        s("flags.trace", join.traceText());
        SrvEventsTick plain = new SrvEventsTick(0L);
        plain.mark("preset");
        bus.post(plain);
        s("flags.presetTrace", plain.traceText());
        SrvEventsEvent bare = new SrvEventsEvent("bare", -1);
        s("flags.bareRuns", bus.post(bare));
        s("flags.bareTrace", bare.traceText());
    }

    static void ticks() {
        SrvEventsBus bus = fullBus();
        SrvEventsCounting counter = new SrvEventsCounting();
        SrvEventsBus own = new SrvEventsBus();
        own.register(counter);
        long acc = 0L;
        for (long tick = 0; tick < 300; tick++) {
            SrvEventsTick e = new SrvEventsTick(tick);
            own.post(e);
            acc += e.runs + (e.skipped * 31L);
        }
        s("tick.calls", counter.calls);
        s("tick.seenSeq", counter.seen);
        s("tick.acc", acc);
        s("tick.registered", own.registered());
    }

    static void repeatedRegistration() {
        SrvEventsBus bus = new SrvEventsBus();
        SrvEventsCounting a = new SrvEventsCounting();
        bus.register(a);
        bus.register(a);
        SrvEventsTick tick = new SrvEventsTick(11L);
        s("repeat.registered", bus.registered());
        s("repeat.runs", bus.post(tick));
        s("repeat.calls", a.calls);
        s("repeat.trace", tick.traceText());
    }

    static void listenerWithoutHandlers() {
        SrvEventsBus bus = new SrvEventsBus();
        SrvEventsNotAListener plain = new SrvEventsNotAListener();
        bus.register(plain);
        s("plain.registered", bus.registered());
        s("plain.registrations", bus.registrations);
        s("plain.runs", bus.post(new SrvEventsTick(12L)));
        s("plain.calls", plain.calls);
    }

    static void emptyBus() {
        SrvEventsBus bus = new SrvEventsBus();
        SrvEventsTick tick = new SrvEventsTick(13L);
        s("empty.registered", bus.registered());
        s("empty.runs", bus.post(tick));
        s("empty.trace", tick.traceText());
        s("empty.failures", tick.failureText());
    }

    static void priorityBounds() {
        SrvEventsBus bus = new SrvEventsBus();
        bus.register(new SrvEventsStatic());
        bus.register(new SrvEventsCanceller());
        SrvEventsJoin join = new SrvEventsJoin(14L, "dave");
        s("bounds.runs", bus.post(join));
        s("bounds.trace", join.traceText());
        s("bounds.minPriority", Integer.MIN_VALUE);
        s("bounds.maxPriority", Integer.MAX_VALUE);
        s("bounds.prioritySum", Integer.MIN_VALUE + Integer.MAX_VALUE);
    }

    static void numbersInEvents() {
        SrvEventsBus bus = new SrvEventsBus();
        SrvEventsMove move = new SrvEventsMove(-0.0, 0.0);
        bus.post(move);
        s("num.fromSign", Double.doubleToRawLongBits(move.from) < 0);
        s("num.toSign", Double.doubleToRawLongBits(move.to) < 0);
        s("num.fromEquals", String.format(Locale.ROOT, "%.1f", move.from));
        s("num.divideByZero", 1.0 / 0.0);
        s("num.zeroDivZero", 0.0 / 0.0);
        s("num.negZeroSum", -0.0 + -0.0);
        s("num.intOverflow", Integer.MAX_VALUE + 1L);
    }

    static final class SrvEventsReentrant {
        int calls;
        SrvEventsBus bus;

        @SrvEventsListen(priority = 20)
        void postInner(SrvEventsTick e) {
            calls++;
            e.mark("outer");
            if (bus != null && e.seq > 100) {
                bus.post(new SrvEventsTick(e.seq + 1));
            }
        }

        @SrvEventsListen(priority = 10)
        void inner(SrvEventsTick e) {
            calls++;
            e.mark("inner");
        }
    }

    static void reentrancy() {
        SrvEventsBus bus = new SrvEventsBus();
        SrvEventsReentrant listener = new SrvEventsReentrant();
        listener.bus = bus;
        bus.register(listener);
        SrvEventsTick first = new SrvEventsTick(100L);
        s("reenter.outerRuns", bus.post(first));
        s("reenter.outerTrace", first.traceText());
        s("reenter.calls", listener.calls);
        SrvEventsTick below = new SrvEventsTick(99L);
        s("reenter.belowRuns", bus.post(below));
        s("reenter.belowTrace", below.traceText());
        s("reenter.registered", bus.registered());
    }

    static void manyListeners() {
        SrvEventsBus bus = new SrvEventsBus();
        for (int i = 0; i < 30; i++) {
            bus.register(new SrvEventsCounting());
        }
        SrvEventsTick tick = new SrvEventsTick(20L);
        s("many.registered", bus.registered());
        s("many.runs", bus.post(tick));
        s("many.nameCount", bus.names().size());
        s("many.firstNames", bus.names().subList(0, 3));
        s("many.lastNames", bus.names().subList(bus.registered() - 3, bus.registered()));
    }

    static void removeUnknown() {
        SrvEventsBus bus = fullBus();
        int before = bus.registered();
        bus.remove(new SrvEventsCounting());
        bus.remove(null);
        s("remove.before", before);
        s("remove.after", bus.registered());
        s("remove.calls", bus.unregistered);
        s("remove.stillRuns", bus.post(new SrvEventsTick(21L)));
    }

    static int annotatedMethods(Class<?>... classes) {
        int count = 0;
        for (Class<?> c : classes) {
            for (Class<?> k = c; k != Object.class; k = k.getSuperclass()) {
                for (var m : k.getDeclaredMethods()) {
                    if (m.getAnnotation(SrvEventsListen.class) != null) {
                        count++;
                    }
                }
            }
        }
        return count;
    }

    static void reflectionMeta() {
        int annotated = annotatedMethods(SrvEventsCounting.class, SrvEventsCanceller.class,
                SrvEventsThrower.class, SrvEventsSubclassListener.class, SrvEventsDeep.class,
                SrvEventsNotAListener.class);
        SrvEventsBus bus = new SrvEventsBus();
        bus.register(new SrvEventsCounting());
        bus.register(new SrvEventsCanceller());
        bus.register(new SrvEventsThrower());
        bus.register(new SrvEventsSubclassListener());
        bus.register(new SrvEventsNotAListener());
        s("meta.annotated", annotated);
        s("meta.registeredByBus", bus.registered());
        s("meta.registrationsSeen", bus.registrations);
        s("meta.skipReasons", annotated - bus.registered());
    }

    static void eventIdentity() {
        SrvEventsEvent tick = new SrvEventsTick(Long.MAX_VALUE);
        SrvEventsEvent join = new SrvEventsJoin(Long.MAX_VALUE, "eve");
        s("id.tickId", tick.id);
        s("id.tickSeq", tick.seq);
        s("id.joinId", join.id);
        s("id.joinSeq", join.seq);
        s("id.closeId", new SrvEventsClose().id);
        s("id.isTick", join instanceof SrvEventsTick);
        s("id.isJoin", join instanceof SrvEventsJoin);
        s("id.moveId", new SrvEventsMove(0.0, 1.0).id);
    }

    public static void main(String[] args) {
        orderAndNames();
        cancellation();
        throwingHandlers();
        unregistration();
        inheritance();
        silentAndFlags();
        repeatedRegistration();
        listenerWithoutHandlers();
        emptyBus();
        priorityBounds();
        numbersInEvents();
        reentrancy();
        manyListeners();
        removeUnknown();
        reflectionMeta();
        eventIdentity();
        ticks();
    }
}