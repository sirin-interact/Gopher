package gopher.peer;

import gopher.gen.Calls;
import gopher.gen.Core;
import gopher.gen.Discovery;
import gopher.gen.EntityInfo;
import gopher.gen.Err;
import gopher.gen.Event;
import gopher.gen.Events;
import gopher.gen.Item;
import gopher.gen.Layout;
import gopher.gen.Link;
import gopher.gen.Node;
import gopher.gen.OpException;
import gopher.gen.PackInfo;
import gopher.gen.PlayerInfo;
import gopher.gen.Pos;
import gopher.gen.Vec;
import gopher.gen.Why;
import gopher.gen.WorldInfo;
import java.io.IOException;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HexFormat;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.locks.LockSupport;
import java.util.function.ToLongFunction;

/** A plugin host without plugins. Tests steer it with command lines sent through complete. */
public final class Peer implements Calls {
    private static final byte[] TEXT = {8, 0, 2, 'h', 'i'};
    private static final Object MONITOR = new Object();

    private static MainPort main;
    private static AsyncChannel async;
    private static Core core;
    private static Thread server;
    private static Sections sections;
    private static volatile long sink;

    private final StringBuilder notes = new StringBuilder();
    private int opsPerEvent;
    private boolean nest;
    private volatile boolean stop;
    private static volatile boolean deaf;

    public static void main(String[] args) throws Exception {
        Thread lifeline = new Thread(Peer::watchCore, "lifeline");
        lifeline.setDaemon(true);
        lifeline.start();
        Peer peer = new Peer();
        Door mainDoor = new Door(Layout.MAIN_CHANNEL);
        Door asyncDoor = new Door(Layout.ASYNC_CHANNEL);
        server = new Thread(null, () -> {
            async = new AsyncChannel(asyncDoor, peer::onAsync);
            main = new MainPort(mainDoor, peer, peer::onEvent);
            core = new Core(Peer::port);
            sections = new Sections(core);
            try {
                main.run();
            } catch (Throwable t) {
                t.printStackTrace();
                Shared.die(76, "the server thread died");
            }
        }, "Server thread", Long.getLong("peer.stack", 16L << 20));
        server.start();
    }

    private static void watchCore() {
        try {
            while (System.in.read() >= 0) {
                continue;
            }
        } catch (IOException e) {
            // Falls through to the exit.
        }
        while (deaf) {
            LockSupport.parkNanos(1_000_000_000);
        }
        Runtime.getRuntime().halt(0);
    }

    private static gopher.gen.Port port(int thread) {
        gopher.gen.Port p;
        if (Thread.currentThread() == server) {
            p = main;
        } else if (thread == Link.MAIN) {
            throw new IllegalStateException("asynchronous call from " + Thread.currentThread().getName());
        } else {
            p = async.port();
        }
        p.out.reset();
        return p;
    }

    static void dumpStacks() {
        StringBuilder out = new StringBuilder("thread dump\n");
        for (Map.Entry<Thread, StackTraceElement[]> e : Thread.getAllStackTraces().entrySet()) {
            out.append('"').append(e.getKey().getName()).append("\"\n");
            for (StackTraceElement f : e.getValue()) {
                out.append("    at ").append(f).append('\n');
            }
        }
        System.err.print(out);
        System.err.flush();
    }

    // ---- calls ----

    @Override
    public void boot(byte[] data, String dir, String version) {
        if (version.equals("halt")) {
            Runtime.getRuntime().halt(3);
        }
        System.out.println("booted " + version + " with " + data.length + " bytes, " + Arrays.hashCode(data));
    }

    @Override
    public Discovery discover(List<PackInfo> known) {
        return new Discovery(List.of(), List.of(), false, List.of(), List.of());
    }

    @Override
    public byte[] compose(byte[] files, boolean again) {
        return files;
    }

    @Override
    public boolean fits(int choice, Item item) {
        return false;
    }

    @Override
    public List<String> load() {
        return List.of("Alpha", "Beta");
    }

    @Override
    public void enable(boolean postworld) {
        notes.append("enable ").append(postworld).append(';');
    }

    @Override
    public void heartbeat(long tick) {
        notes.append("tick ").append(tick).append(';');
    }

    @Override
    public void disable() {
        System.out.println("disabled");
        if (stop) {
            LockSupport.parkNanos(Long.MAX_VALUE);
        }
    }

    @Override
    public boolean command(int sender, String line) {
        return switch (line) {
            case "throw" -> throw new IllegalStateException("on purpose");
            case "halt" -> {
                Runtime.getRuntime().halt(3);
                yield false;
            }
            case "refused" -> {
                core.entityRemove(1);
                yield true;
            }
            default -> sender == -2;
        };
    }

    @Override
    public List<Node> tree(int p) {
        return List.of(
            new Node(0, "", 0, new int[] {1}, -1, "", null, null, "", List.of()),
            new Node(2, "amount", 4, new int[0], 0, "brigadier:integer", 1.0, 64.0, "x", List.of("a", "b")));
    }

    @Override
    public void worldAdded(WorldInfo info) {
        notes.append(info).append(';');
    }

    @Override
    public void worldRemoved(int w) {
        notes.append("world gone ").append(w).append(';');
    }

    @Override
    public void turn() {}

    @Override
    public void playerAdded(PlayerInfo info) {
        notes.append("player ").append(info.name()).append(' ').append(info.base().uuid()).append(' ').append(info.profile().props().get(0).value()).append(';');
    }

    @Override
    public void entityGone(int id, Why why, EntityInfo last, double health, double maxHealth) {
        notes.append("gone ").append(id).append(' ').append(why).append(' ').append(last.at().x()).append(' ')
                .append(health).append(' ').append(maxHealth).append(';');
    }

    @Override
    public void done(long token, boolean ok) {
        notes.append("done ").append(token).append(' ').append(ok).append(';');
    }

    @Override
    public void dump() {
        dumpStacks();
    }

    @Override
    public void opChanged(UUID id, boolean on) {}

    @Override
    public String signCommand(int player, Pos block, boolean front, String line) {
        return front ? player + " " + block.y() + " " + line : null;
    }

    @Override
    public String generator(String key, String name, String wanted) {
        return wanted.isEmpty() ? null : key + " " + name + " " + wanted;
    }

    @Override
    public List<String> complete(int sender, String line) {
        String[] a = line.split(" ");
        try {
            return List.of(String.valueOf(run(a)));
        } catch (OpException e) {
            return List.of("refused " + e.code + " " + e.getMessage());
        } catch (Exception e) {
            throw new IllegalStateException(e);
        }
    }

    private static int arg(String[] a, int i) {
        return Integer.parseInt(a[i]);
    }

    private Object run(String[] a) throws Exception {
        switch (a[0]) {
            case "want" -> Shared.want(arg(a, 1), a[2].equals("on"));
            case "notes" -> {
                String s = notes.toString();
                notes.setLength(0);
                return s;
            }
            case "ops" -> opsPerEvent = arg(a, 1);
            case "nest" -> nest = a[1].equals("on");
            case "get" -> {
                return get(arg(a, 1));
            }
            case "join" -> {
                return join();
            }
            case "monitor" -> {
                return monitor();
            }
            case "async" -> {
                return asyncReads(arg(a, 1), arg(a, 2));
            }
            case "flood" -> flood(arg(a, 1), arg(a, 2));
            case "torture" -> torture(arg(a, 1));
            case "stop" -> stop = true;
            case "deaf" -> deaf = true;
            case "fill" -> fill(arg(a, 1));
            case "hang" -> hang(a[1]);
            case "interrupted" -> {
                Thread.currentThread().interrupt();
                get(100);
                return Thread.interrupted();
            }
            case "worlds" -> {
                return Worlds.run(a);
            }
            case "reads" -> {
                return time(Peer::readSections, arg(a, 1));
            }
            case "fetches" -> {
                return time(Peer::fetchSections, arg(a, 1));
            }
            case "section" -> {
                return section(a[1], arg(a, 2));
            }
            case "payload" -> {
                byte[] b = new byte[arg(a, 1)];
                for (int i = 0; i < b.length; i++) {
                    b[i] = (byte) (i * 31 >> 3);
                }
                if (a[2].equals("main")) {
                    core.playerPayload(1, "test:big", b);
                } else {
                    Thread t = new Thread(() -> core.playerPayload(1, "test:big", b));
                    t.start();
                    t.join();
                }
            }
            case "every" -> {
                return everyOp();
            }
            case "raw" -> main.raw(arg(a, 1), arg(a, 2), arg(a, 3), arg(a, 4), arg(a, 5), a.length > 6 ? HexFormat.of().parseHex(a[6]) : new byte[0]);
            case "slot" -> {
                return (Layout.section(arg(a, 1), arg(a, 2), arg(a, 3), arg(a, 4)) - Layout.OFF_SECTIONS) / 4;
            }
            case "item" -> {
                return core.playerInvItem(1, (short) 2);
            }
            case "badstate" -> core.blockSet(0, 1, 2, 3, 1 << 30, false);
            case "wrongthread" -> {
                String[] out = new String[1];
                Thread t = new Thread(() -> {
                    try {
                        core.entityRemove(1);
                    } catch (IllegalStateException e) {
                        out[0] = e.getMessage();
                    }
                }, "plugin thread");
                t.start();
                t.join();
                return out[0];
            }
            default -> throw new IllegalArgumentException(a[0]);
        }
        return "";
    }

    private long get(int n) {
        long sum = 0;
        for (int i = 0; i < n; i++) {
            sum += core.blockGet(0, i, 1, 2);
        }
        return sum;
    }

    private static int join() throws InterruptedException {
        int[] out = {-1};
        Thread t = new Thread(() -> out[0] = core.blockGet(0, 41, 0, 0));
        t.setDaemon(true);
        t.start();
        t.join(5000);
        return t.isAlive() ? -2 : out[0];
    }

    private static int monitor() throws InterruptedException {
        CountDownLatch held = new CountDownLatch(1);
        Thread t = new Thread(() -> {
            synchronized (MONITOR) {
                held.countDown();
                core.blockGet(0, 1, 0, 0);
            }
        });
        t.setDaemon(true);
        t.start();
        held.await();
        synchronized (MONITOR) {
            return 1;
        }
    }

    private static String asyncReads(int threads, int n) throws InterruptedException {
        long[][] took = new long[threads][n];
        AtomicInteger wrong = new AtomicInteger();
        Thread[] all = new Thread[threads];
        for (int k = 0; k < threads; k++) {
            long[] mine = took[k];
            all[k] = new Thread(() -> {
                for (int i = 0; i < n; i++) {
                    long t0 = System.nanoTime();
                    if (core.blockGet(0, i, 0, 0) != i) {
                        wrong.incrementAndGet();
                    }
                    mine[i] = System.nanoTime() - t0;
                }
            });
            all[k].setDaemon(true);
            all[k].start();
        }
        for (Thread t : all) {
            t.join();
        }
        long[] sorted = Arrays.stream(took).flatMapToLong(Arrays::stream).sorted().toArray();
        return wrong.get() + " " + sorted[sorted.length / 2] + " " + sorted[(int) (sorted.length * 0.99)];
    }

    private static void flood(int threads, int n) {
        for (int k = 0; k < threads; k++) {
            int player = k;
            Thread t = new Thread(() -> {
                for (int i = 0; i < n; i++) {
                    core.playerListName(player, null, i);
                }
            });
            t.setDaemon(true);
            t.start();
        }
    }

    /** Threads that read, send and call at random until the host ends. */
    private static void torture(int threads) {
        for (int k = 0; k < threads; k++) {
            int player = k;
            Thread t = new Thread(() -> {
                java.util.Random r = new java.util.Random(player);
                int sent = 0;
                for (;;) {
                    int x = r.nextInt(1 << 20);
                    switch (r.nextInt(4)) {
                        case 0 -> LockSupport.parkNanos(r.nextInt(200_000));
                        case 1 -> {
                            if (core.blockGet(0, x, 0, 0) != x) {
                                Shared.die(77, "wrong answer");
                            }
                        }
                        case 2 -> {
                            for (int i = r.nextInt(50); i >= 0; i--) {
                                core.playerListName(player, null, sent++);
                            }
                        }
                        default -> {
                            if (core.blockSection(0, x, 0, 0).length != 8192) {
                                Shared.die(77, "wrong section");
                            }
                        }
                    }
                }
            });
            t.setDaemon(true);
            t.start();
        }
    }

    /** Never returns normally: every level calls the core, so the stack ends at another place each time. */
    private static long fill(long n) {
        long v = core.blockGet(0, (int) n, 0, 0);
        if ((n & 1) == 0) {
            core.blockSet(0, 1, 0, 0, 1, false);
        }
        return v + fill(n + 1);
    }

    private static void hang(String how) {
        if (how.equals("sleep")) {
            for (;;) {
                LockSupport.parkNanos(1_000_000_000);
            }
        }
        long x = 1;
        while (x != 0) {
            x = x * 31 | 1;
        }
    }

    private static long readSections(int n) {
        long sum = 0;
        for (int i = 0; i < n; i++) {
            sum += sections.get(0, i & 15, i >> 8 & 15, i >> 4 & 15);
        }
        return sum;
    }

    private static long fetchSections(int n) {
        long sum = 0;
        for (int i = 0; i < n; i++) {
            sections.forget();
            sum += sections.get(0, i & 15, 0, 0);
        }
        return sum;
    }

    private static String time(ToLongFunction<Integer> work, int n) {
        long took = 0;
        for (int round = 0; round < 10; round++) {
            long t0 = System.nanoTime();
            sink = work.applyAsLong(n);
            took = System.nanoTime() - t0;
        }
        return String.valueOf(took / (double) n);
    }

    private static String section(String mode, int n) {
        long sum = 0;
        int fetched = sections.fetches;
        long t0 = System.nanoTime();
        for (int i = 0; i < n; i++) {
            int x = i & 15;
            int y = i >> 4 & 63;
            switch (mode) {
                case "write" -> {
                    sections.set(0, x, y, 0, i & 0xfff);
                    int seen = sections.get(0, x, y, 0);
                    if (seen != (i & 0xfff)) {
                        return "stale read of " + seen + " at step " + i;
                    }
                }
                case "both" -> {
                    // The core changes a block of its own inside entity.loc and tells which value it wrote.
                    int want = (int) core.entityLoc(i & 255).x();
                    int seen = sections.get(0, i & 15, 0, i >> 4 & 15);
                    if (seen != want) {
                        return "stale read of " + seen + " instead of " + want + " at step " + i;
                    }
                }
                default -> throw new IllegalArgumentException(mode);
            }
        }
        long took = System.nanoTime() - t0;
        return "ok " + took / n + " " + (sections.fetches - fetched) + " " + (sum & 1);
    }

    /** Calls every op with made up arguments. The core refuses them, but it has to understand them first. */
    private static String everyOp() throws Exception {
        List<String> wrong = new ArrayList<>();
        int n = 0;
        for (Method m : Core.class.getDeclaredMethods()) {
            if (m.isSynthetic() || List.of("moment", "lastMoment").contains(m.getName()) || !java.lang.reflect.Modifier.isPublic(m.getModifiers())) {
                continue;
            }
            Class<?>[] types = m.getParameterTypes();
            for (int round = 0; round < 2; round++) {
                Object[] args = new Object[types.length];
                for (int i = 0; i < args.length; i++) {
                    args[i] = sample(m.getGenericParameterTypes()[i], round == 1);
                }
                try {
                    m.invoke(core, args);
                } catch (InvocationTargetException e) {
                    if (e.getCause() instanceof NullPointerException) {
                        continue;
                    }
                    if (!(e.getCause() instanceof OpException o) || o.code != Err.UNSUPPORTED && o.code != Err.ARGUMENT) {
                        wrong.add(m.getName() + ": " + e.getCause());
                    }
                }
            }
            n++;
        }
        return n + " " + wrong;
    }

    private static Object sample(java.lang.reflect.Type type, boolean empty) throws Exception {
        if (type instanceof java.lang.reflect.ParameterizedType list) {
            return empty ? List.of() : List.of(sample(list.getActualTypeArguments()[0], false), sample(list.getActualTypeArguments()[0], false));
        }
        Class<?> c = (Class<?>) type;
        if (c == int.class || c == Integer.class) {
            return empty ? 0 : 7;
        } else if (c == long.class || c == Long.class) {
            return c == Long.class && empty ? null : (Object) (1L << 40);
        } else if (c == short.class) {
            return (short) -3;
        } else if (c == byte.class) {
            return (byte) -2;
        } else if (c == boolean.class) {
            return empty;
        } else if (c == float.class) {
            return 1.5f;
        } else if (c == double.class) {
            return 2.25;
        } else if (c == String.class) {
            return empty ? "" : "h\u00e9llo \ud55c\uae00";
        } else if (c == byte[].class) {
            return empty ? new byte[0] : TEXT;
        } else if (c == int[].class) {
            return empty ? new int[0] : new int[] {1, 2, 3};
        } else if (c == UUID.class) {
            return new UUID(1, 2);
        } else if (c == Pos.class) {
            return new Pos(1, 2, 3);
        } else if (c == Vec.class) {
            return new Vec(1, 2, 3);
        } else if (c == gopher.gen.Item.class) {
            return empty ? gopher.gen.Item.EMPTY : new gopher.gen.Item(1, 2, new byte[0]);
        } else if (empty && c.isRecord()) {
            return null;
        }
        java.lang.reflect.RecordComponent[] parts = c.getRecordComponents();
        Class<?>[] types = new Class<?>[parts.length];
        Object[] args = new Object[parts.length];
        for (int i = 0; i < parts.length; i++) {
            types[i] = parts[i].getType();
            args[i] = sample(parts[i].getGenericType(), empty);
        }
        return c.getDeclaredConstructor(types).newInstance(args);
    }

    // ---- events ----

    private void onEvent(Event e) {
        Shared.working(2, e.number);
        try {
            handle(e);
        } finally {
            Shared.working(0, 0);
        }
    }

    private void handle(Event e) {
        switch (e) {
            case Events.BlockBreak b -> {
                for (int i = 0; i < opsPerEvent; i++) {
                    core.blockGet(b.w(), i, 1, 2);
                }
                if (nest) {
                    core.blockSet(b.w(), b.block().x() + 1, 0, 0, b.s(), true);
                }
            }
            case Events.PlayerCommandPreprocess c when c.line().startsWith("hang ") -> hang(c.line().substring(5));
            case Events.PlayerMove m -> { }
            default -> touchAll(e);
        }
    }

    private void onAsync(Event e) {
        if (e instanceof Events.AsyncChat c && c.p() < 0) {
            throw new IllegalStateException("on purpose");
        }
        if (e instanceof Events.AsyncTabComplete t && t.line().equals("wait")) {
            LockSupport.parkNanos(300_000_000);
        }
        touchAll(e);
    }

    /** Writes every changeable field back as it is and cancels the event, so the core can compare. */
    private static void touchAll(Event e) {
        for (Method setter : e.getClass().getDeclaredMethods()) {
            if (setter.getParameterCount() != 1 || setter.getReturnType() != void.class || !java.lang.reflect.Modifier.isPublic(setter.getModifiers())) {
                continue;
            }
            try {
                setter.invoke(e, e.getClass().getDeclaredMethod(setter.getName()).invoke(e));
            } catch (ReflectiveOperationException x) {
                throw new IllegalStateException(x);
            }
        }
        if (e.cancellable) {
            e.cancelled(true);
        }
    }
}
