// An event bus that finds annotated listener methods, calls them through
// MethodHandles in priority order and supports cancelling and inheritance.
import java.lang.annotation.ElementType;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;
import java.lang.annotation.Target;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;

public class AppEvents {

    @Retention(RetentionPolicy.RUNTIME)
    @Target(ElementType.METHOD)
    @interface AppEventsListen {
        int priority() default 0;

        // A handler with this flag also runs for cancelled events.
        boolean afterCancel() default false;
    }

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        discoveryAndOrder();
        eventInheritance();
        eventTypes();
        cancelling();
        throwingHandlers();
        failures();
        prioritiesAndTies();
        handlerMutates();
        listenerInheritance();
        bigBus();
        badSignatures();
        repeatedAndEmpty();
        discoveryCount();
        handlerState();
        deepHierarchy();
    }

    // ----------------------------------------------------------------- events

    static class AppEventsMsg {
        String id;
        final List<String> trace = new ArrayList<>();
        final List<String> failures = new ArrayList<>();
        boolean cancelled;
        int runs;
        int skipped;

        AppEventsMsg(String id) {
            this.id = id;
        }

        void mark(String name) {
            trace.add(name);
        }

        void fail(String name, Throwable t) {
            failures.add(name + "=" + t.getClass().getName() + ":" + t.getMessage());
        }

        String traceText() {
            return String.join(">", trace);
        }

        String failuresText() {
            return String.join(";", failures);
        }
    }

    static class AppEventsPing extends AppEventsMsg {
        final int seq;
        String reply = "";

        AppEventsPing(int seq) {
            super("ping");
            this.seq = seq;
        }
    }

    static class AppEventsPong extends AppEventsPing {
        final String reply;

        AppEventsPong(int seq, String reply) {
            super(seq);
            this.reply = reply;
            id = "pong";
        }
    }

    // --------------------------------------------------------------- the bus

    static final class AppEventsBus {

        static final class AppEventsEntry {
            final int priority;
            final String key;
            final MethodHandle handle;
            final Object target;
            final Method method;
            final Class<?> eventClass;
            final boolean afterCancel;

            AppEventsEntry(int priority, String key, MethodHandle handle, Object target,
                    Method method, Class<?> eventClass, boolean afterCancel) {
                this.priority = priority;
                this.key = key;
                this.handle = handle;
                this.target = target;
                this.method = method;
                this.eventClass = eventClass;
                this.afterCancel = afterCancel;
            }

            String name() {
                return eventClass.getSimpleName() + "#" + method.getName() + "@" + priority;
            }
        }

        // A higher priority runs first. getDeclaredMethods has no order the
        // specification fixes, so ties break on names only.
        static final Comparator<AppEventsEntry> ORDER =
                Comparator.comparingInt((AppEventsEntry e) -> -e.priority)
                        .thenComparing(e -> e.key);

        private final List<AppEventsEntry> entries = new ArrayList<>();

        int registered() {
            return entries.size();
        }

        List<String> names() {
            List<String> names = new ArrayList<>();
            for (AppEventsEntry e : entries) {
                names.add(e.name());
            }
            return names;
        }

        void register(Object listener) {
            for (Class<?> c = listener.getClass(); c != Object.class; c = c.getSuperclass()) {
                for (Method m : c.getDeclaredMethods()) {
                    AppEventsListen ann = m.getAnnotation(AppEventsListen.class);
                    if (ann == null) {
                        continue;
                    }
                    if (m.getParameterCount() != 1
                            || !AppEventsMsg.class.isAssignableFrom(m.getParameterTypes()[0])) {
                        throw new IllegalArgumentException(
                                "listener method " + m.getName() + " must take one event");
                    }
                    if (!Modifier.isStatic(m.getModifiers()) && !m.canAccess(listener)) {
                        m.setAccessible(true);
                    }
                    MethodHandle handle;
                    try {
                        handle = MethodHandles.lookup().unreflect(m);
                    } catch (IllegalAccessException e) {
                        throw new IllegalArgumentException("cannot bind " + m.getName(), e);
                    }
                    String key = c.getName() + "#" + m.getName();
                    entries.add(new AppEventsEntry(ann.priority(), key, handle,
                            Modifier.isStatic(m.getModifiers()) ? null : listener,
                            m, m.getParameterTypes()[0], ann.afterCancel()));
                }
            }
            entries.sort(ORDER);
        }

        int post(AppEventsMsg msg) {
            msg.runs = 0;
            msg.skipped = 0;
            for (AppEventsEntry e : entries) {
                if (!e.eventClass.isAssignableFrom(msg.getClass())) {
                    continue;
                }
                if (msg.cancelled && !e.afterCancel) {
                    msg.skipped++;
                    continue;
                }
                try {
                    e.handle.invoke(e.target, msg);
                    msg.runs++;
                } catch (Throwable t) {
                    msg.fail(e.method.getName(), t);
                }
            }
            return msg.runs;
        }
    }

    // -------------------------------------------------------------- listeners

    static class AppEventsAlpha {
        @AppEventsListen(priority = 10)
        void onMsg(AppEventsMsg e) {
            e.mark("alpha-high");
        }

        @AppEventsListen
        void onAny(AppEventsMsg e) {
            e.mark("alpha-normal");
        }

        @AppEventsListen(priority = -5)
        void onPing(AppEventsPing e) {
            e.mark("alpha-ping" + e.seq);
        }
    }

    static final class AppEventsBeta extends AppEventsAlpha {
        @AppEventsListen(priority = 10)
        void onMsgToo(AppEventsMsg e) {
            e.mark("beta-high");
        }

        void notAHandler(AppEventsMsg e) {
            e.mark("never-called");
        }
    }

    static final class AppEventsCanceller {
        @AppEventsListen(priority = 20)
        void first(AppEventsMsg e) {
            e.mark("first");
            e.cancelled = true;
        }

        @AppEventsListen(priority = 15)
        void second(AppEventsMsg e) {
            e.mark("second");
        }
    }

    static final class AppEventsCancelWatch {
        @AppEventsListen(priority = 10, afterCancel = true)
        void watch(AppEventsPing e) {
            e.mark("watch-cancelled=" + e.cancelled);
        }
    }

    static final class AppEventsPongListener {
        @AppEventsListen(priority = 50)
        void pongFirst(AppEventsPong e) {
            e.mark("pong-hi");
        }

        @AppEventsListen
        void pongLast(AppEventsPong e) {
            e.mark("pong-lo");
        }
    }

    static final class AppEventsExtremes {
        @AppEventsListen(priority = Integer.MAX_VALUE)
        void top(AppEventsMsg e) {
            e.mark("max");
        }

        @AppEventsListen(priority = Integer.MIN_VALUE)
        void bottom(AppEventsMsg e) {
            e.mark("min");
        }
    }

    static final class AppEventsGamma {
        @AppEventsListen
        void g(AppEventsMsg e) {
            e.mark("gamma");
        }
    }

    static final class AppEventsZeta {
        @AppEventsListen
        void z(AppEventsMsg e) {
            e.mark("zeta");
        }
    }

    static final class AppEventsFails {
        @AppEventsListen
        void div(AppEventsMsg e) {
            throw new ArithmeticException("by zero");
        }

        @AppEventsListen
        void assert1(AppEventsMsg e) {
            throw new AssertionError("broken");
        }
    }

    static class AppEventsClose extends AppEventsPong {
        AppEventsClose(int seq, String reply) {
            super(seq, reply);
            id = "close";
        }
    }

    static final class AppEventsCounter {
        int calls;

        @AppEventsListen(priority = 2)
        void count(AppEventsPing e) {
            calls++;
            e.mark("count" + calls);
        }

        @AppEventsListen(priority = 1)
        void replyAfter(AppEventsPing e) {
            calls++;
            e.mark("reply" + calls);
        }
    }

    static final class AppEventsDeep {
        @AppEventsListen(priority = 1)
        void onMsg(AppEventsMsg e) {
            e.mark("deep-msg");
        }

        @AppEventsListen(priority = 2)
        void onPing(AppEventsPing e) {
            e.mark("deep-ping");
        }

        @AppEventsListen(priority = 3)
        void onPong(AppEventsPong e) {
            e.mark("deep-pong");
        }

        @AppEventsListen(priority = 4)
        void onClose(AppEventsClose e) {
            e.mark("deep-close");
        }
    }

    static final class AppEventsReplier {
        @AppEventsListen(priority = 2)
        void reply(AppEventsPing e) {
            e.reply = "pong-" + e.seq;
        }

        @AppEventsListen(priority = 1)
        void append(AppEventsPing e) {
            e.reply = e.reply + "!";
        }
    }

    static final class AppEventsThrower {
        @AppEventsListen(priority = 5)
        void afterBoom(AppEventsMsg e) {
            e.mark("after");
        }

        @AppEventsListen(priority = 5)
        void boom(AppEventsMsg e) {
            throw new IllegalStateException("mid dispatch");
        }

        @AppEventsListen(priority = 5)
        void afterThrow(AppEventsMsg e) {
            e.mark("after-throw");
        }
    }

    static final class AppEventsStatic {
        @AppEventsListen(priority = 1)
        static void onAny(AppEventsMsg e) {
            e.mark("static");
        }
    }

    static final class AppEventsBad {
        @AppEventsListen
        void twoParams(AppEventsMsg e, int extra) {
        }
    }

    static final class AppEventsBadOther {
        @AppEventsListen
        void wrongType(String s) {
        }
    }

    // ------------------------------------------------------------------ tests

    static void discoveryAndOrder() {
        AppEventsBus bus = new AppEventsBus();
        AppEventsBeta beta = new AppEventsBeta();
        bus.register(beta);
        s("order.registered", bus.registered());
        s("order.names", String.join(",", bus.names()));
        AppEventsMsg msg = new AppEventsMsg("m");
        int runs = bus.post(msg);
        s("order.id", msg.id);
        s("order.runs", runs);
        s("order.trace", msg.traceText());
        s("order.failures", msg.failuresText());
        // The priority key of the same listener class must not depend on
        // which of two equally named keys reflection returns first.
        s("order.deterministic", msg.traceText().equals("alpha-high>beta-high>alpha-normal>alpha-ping-m"));
    }

    static void eventInheritance() {
        AppEventsBus bus = new AppEventsBus();
        bus.register(new AppEventsAlpha());
        AppEventsPong pong = new AppEventsPong(7, "hi");
        bus.post(pong);
        s("inherit.id", pong.id);
        s("inherit.trace", pong.traceText());
        s("inherit.reply", pong.reply);
        s("inherit.alsoPing", pong.traceText().contains("alpha-ping7"));
        s("inherit.runs", pong.runs);
        AppEventsPing plain = new AppEventsPing(8);
        bus.post(plain);
        s("inherit.pingOnly", plain.traceText());
    }

    static void cancelling() {
        AppEventsBus canceller = new AppEventsBus();
        canceller.register(new AppEventsCanceller());
        AppEventsMsg msg = new AppEventsMsg("c");
        canceller.post(msg);
        s("cancel.trace", msg.traceText());
        s("cancel.flag", msg.cancelled);
        s("cancel.runsSkipped", msg.runs + "+" + msg.skipped);

        AppEventsBus both = new AppEventsBus();
        both.register(new AppEventsCanceller());
        both.register(new AppEventsCancelWatch());
        AppEventsPing ping = new AppEventsPing(1);
        both.post(ping);
        s("cancel.withWatch", ping.traceText());
        s("cancel.watchRunsAfterCancel", ping.runs == 2 && ping.skipped == 1);
        s("cancel.watchOrder", ping.traceText().equals("first>watch-cancelled=true"));
    }

    static void throwingHandlers() {
        AppEventsBus bus = new AppEventsBus();
        bus.register(new AppEventsThrower());
        bus.register(new AppEventsStatic());
        AppEventsMsg msg = new AppEventsMsg("t");
        int runs = bus.post(msg);
        s("throw.trace", msg.traceText());
        s("throw.failures", msg.failuresText());
        s("throw.runs", runs);
        s("throw.names", bus.names().toString());
    }

    static void listenerInheritance() {
        AppEventsBus bus = new AppEventsBus();
        bus.register(new AppEventsBeta());
        AppEventsMsg msg = new AppEventsMsg("li");
        bus.post(msg);
        s("listener.superHandlers", msg.traceText());
        s("listener.unannotatedSkipped", !msg.traceText().contains("never-called"));
        AppEventsStatic st = new AppEventsStatic();
        bus.register(st);
        s("listener.staticRegistered", bus.registered());
    }

    static void badSignatures() {
        AppEventsBus one = new AppEventsBus();
        try {
            one.register(new AppEventsBad());
            s("bad.twoParams", "no error");
        } catch (RuntimeException e) {
            err("bad.twoParams", e);
        }
        AppEventsBus two = new AppEventsBus();
        try {
            two.register(new AppEventsBadOther());
            s("bad.wrongType", "no error");
        } catch (RuntimeException e) {
            err("bad.wrongType", e);
        }
        s("bad.busEmpty", two.registered() == 0);
        s("bad.oneRegistered", one.registered());
        s("bad.twoNames", two.names().toString());
    }

    static void repeatedAndEmpty() {
        AppEventsBus bus = new AppEventsBus();
        AppEventsAlpha alpha = new AppEventsAlpha();
        bus.register(alpha);
        bus.register(alpha);
        AppEventsMsg msg = new AppEventsMsg("r");
        bus.post(msg);
        s("repeat.registered", bus.registered());
        s("repeat.names", bus.names().toString());
        s("repeat.trace", msg.traceText());
        AppEventsMsg again = new AppEventsMsg("r");
        bus.post(again);
        s("repeat.stable", again.traceText().equals(msg.traceText()));

        AppEventsBus empty = new AppEventsBus();
        AppEventsMsg lonely = new AppEventsMsg("e");
        int runs = empty.post(lonely);
        s("empty.runs", runs);
        s("empty.trace", lonely.traceText().isEmpty());
        // A pre-cancelled event skips everything.
        lonely.cancelled = true;
        bus.register(new AppEventsCanceller());
        bus.post(lonely);
        s("empty.presetCancel", "runs=" + lonely.runs + " skipped=" + lonely.skipped);
    }

    static void eventTypes() {
        AppEventsBus bus = new AppEventsBus();
        bus.register(new AppEventsAlpha());
        bus.register(new AppEventsPongListener());
        AppEventsMsg[] events = { new AppEventsMsg("m"), new AppEventsPing(3),
                new AppEventsPong(4, "r"), new AppEventsClose(5, "b") };
        for (AppEventsMsg e : events) {
            bus.post(e);
            s("types." + e.id + ".trace", e.traceText());
            s("types." + e.id + ".runs", e.runs);
        }
        AppEventsPing again = new AppEventsPing(3);
        bus.post(again);
        s("types.againEqualsFirst", again.traceText().equals(events[1].traceText()));
        s("types.registered", bus.registered());
    }

    static void failures() {
        AppEventsBus bus = new AppEventsBus();
        bus.register(new AppEventsFails());
        AppEventsMsg msg = new AppEventsMsg("f");
        int runs = bus.post(msg);
        s("fail.count", msg.failures.size());
        s("fail.list", msg.failuresText());
        s("fail.runs", runs);
        s("fail.traceEmpty", msg.trace.isEmpty());
    }

    static void prioritiesAndTies() {
        AppEventsBus bus = new AppEventsBus();
        bus.register(new AppEventsExtremes());
        bus.register(new AppEventsGamma());
        bus.register(new AppEventsZeta());
        AppEventsMsg msg = new AppEventsMsg("x");
        bus.post(msg);
        s("ties.trace", msg.traceText());
        s("ties.maxFirst", msg.trace.get(0).equals("max"));
        s("ties.minLast", msg.trace.get(msg.trace.size() - 1).equals("min"));
        s("ties.tiesByClassName", msg.traceText().equals("max>gamma>zeta>min"));
    }

    static void handlerMutates() {
        AppEventsBus bus = new AppEventsBus();
        bus.register(new AppEventsReplier());
        AppEventsPing ping = new AppEventsPing(4);
        bus.post(ping);
        s("mutate.reply", ping.reply);
        s("mutate.seq", ping.seq);
        AppEventsPing second = new AppEventsPing(5);
        bus.post(second);
        s("mutate.replySecond", second.reply);
        s("mutate.replyLength", second.reply.length());
    }

    static void bigBus() {
        AppEventsBus bus = new AppEventsBus();
        bus.register(new AppEventsAlpha());
        bus.register(new AppEventsBeta());
        bus.register(new AppEventsCanceller());
        bus.register(new AppEventsCancelWatch());
        bus.register(new AppEventsThrower());
        bus.register(new AppEventsStatic());
        s("big.registered", bus.registered());
        s("big.names", String.join(",", bus.names()));
        AppEventsPing ping = new AppEventsPing(2);
        bus.post(ping);
        s("big.trace", ping.traceText());
        s("big.failures", ping.failuresText());
        s("big.runsSkipped", ping.runs + "+" + ping.skipped);
        AppEventsPong pong = new AppEventsPong(3, "x");
        bus.post(pong);
        s("big.pongTrace", pong.traceText());
        s("big.pongRunsSkipped", pong.runs + "+" + pong.skipped);
        AppEventsClose close = new AppEventsClose(4, "y");
        bus.post(close);
        s("big.closeRunsSkipped", close.runs + "+" + close.skipped);
    }

    static void handlerState() {
        AppEventsCounter counter = new AppEventsCounter();
        AppEventsBus bus = new AppEventsBus();
        bus.register(counter);
        for (int i = 0; i < 3; i++) {
            AppEventsPing ping = new AppEventsPing(i);
            bus.post(ping);
            s("state.post" + i, "calls=" + counter.calls + " trace=" + ping.traceText());
        }
        s("state.final", counter.calls);
    }

    static void deepHierarchy() {
        AppEventsBus bus = new AppEventsBus();
        bus.register(new AppEventsAlpha());
        bus.register(new AppEventsDeep());
        AppEventsClose close = new AppEventsClose(9, "bye");
        bus.post(close);
        s("deep.id", close.id);
        s("deep.trace", close.traceText());
        s("deep.seenSeq", close.traceText().contains("alpha-ping9"));
        AppEventsMsg plain = new AppEventsMsg("q");
        bus.post(plain);
        s("deep.msgOnly", plain.traceText());
        s("deep.msgRuns", plain.runs);
    }

    static void discoveryCount() {
        int annotated = 0;
        for (Class<?> c : new Class<?>[] { AppEventsAlpha.class, AppEventsBeta.class }) {
            for (Class<?> k = c; k != Object.class; k = k.getSuperclass()) {
                for (Method m : k.getDeclaredMethods()) {
                    if (m.getAnnotation(AppEventsListen.class) != null) {
                        annotated++;
                    }
                }
            }
        }
        AppEventsBus bus = new AppEventsBus();
        bus.register(new AppEventsBeta());
        s("count.annotatedByReflection", annotated);
        s("count.registeredByBus", bus.registered());
        s("count.match", annotated == bus.registered());
    }
}