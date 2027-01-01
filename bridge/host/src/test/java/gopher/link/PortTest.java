package gopher.link;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTimeoutPreemptively;
import static org.junit.jupiter.api.Assertions.assertTrue;

import gopher.gen.Calls;
import gopher.gen.Core;
import gopher.gen.Discovery;
import gopher.gen.EntityInfo;
import gopher.gen.Err;
import gopher.gen.Event;
import gopher.gen.Events;
import gopher.gen.In;
import gopher.gen.Item;
import gopher.gen.Layout;
import gopher.gen.Node;
import gopher.gen.OpException;
import gopher.gen.Out;
import gopher.gen.PackInfo;
import gopher.gen.PlayerInfo;
import gopher.gen.Pos;
import gopher.gen.Port;
import gopher.gen.Why;
import gopher.gen.WorldInfo;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.lang.foreign.Arena;
import java.time.Duration;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.locks.LockSupport;
import java.util.function.Function;
import java.util.function.LongConsumer;
import java.util.stream.IntStream;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.Timeout;

/** Both channels against a core in the same process, which answers entity.getNumber(id) with id + 1. */
@Timeout(value = 120, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
class PortTest {
    private static final int COMPLETE = 7;
    private static final int GET_NUMBER = 236;
    private static final int COMMAND_SEND = 58;
    private static final int TAB_COMPLETE = 37;
    private static final int DONE = 13;
    private static final Duration LIMIT = Duration.ofSeconds(60);

    /** Every test ends by closing the connection. */
    private static final Loss IGNORED = (code, reason, cause) -> { };

    private FakeCore core;
    private Doorbell hostMain;
    private Doorbell hostAsync;
    private MainPort main;
    private Function<String, List<String>> handler = line -> List.of(line);
    private Function<Event, Boolean> eventHandler = event -> true;
    private LongConsumer noteHandler = token -> { };

    /** Only complete and done do anything. The first carries a line there and a list back. */
    private final class TestCalls implements Calls {
        @Override
        public List<String> complete(int sender, String line) {
            return handler.apply(line);
        }

        @Override
        public void boot(byte[] data, String dir, String version) {}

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
            return List.of();
        }

        @Override
        public void enable(boolean postworld) {}

        @Override
        public void heartbeat(long tick) {}

        @Override
        public void disable() {}

        @Override
        public boolean command(int sender, String line) {
            return false;
        }

        @Override
        public List<Node> tree(int player) {
            return List.of();
        }

        @Override
        public void worldAdded(WorldInfo info) {}

        @Override
        public void worldRemoved(int world) {}

        @Override
        public void turn() {}

        @Override
        public void playerAdded(PlayerInfo info) {}

        @Override
        public void entityGone(int id, Why why, EntityInfo last, double health, double maxHealth) {}

        @Override
        public void done(long token, boolean ok) {
            noteHandler.accept(token);
        }

        @Override
        public void dump() {}

        @Override
        public void opChanged(UUID player, boolean op) {}

        @Override
        public String signCommand(int player, Pos block, boolean front, String line) {
            return null;
        }

        @Override
        public String generator(String key, String name, String wanted) {
            return null;
        }
    }

    private void start(long spinNanos) throws IOException, InterruptedException {
        Doorbell[] mainBells = FakeCore.pair();
        Doorbell[] asyncBells = FakeCore.pair();
        hostMain = mainBells[0];
        hostAsync = asyncBells[0];
        Region region = FakeCore.format(Arena.ofAuto().allocate(FakeCore.SIZE, 64), spinNanos);
        core = new FakeCore(region, mainBells[1], asyncBells[1]);
        CountDownLatch ready = new CountDownLatch(1);
        Thread server = new Thread(null, () -> {
            main = new MainPort(core.region, hostMain, new TestCalls(),
                    event -> eventHandler.apply(event), IGNORED);
            ready.countDown();
            try {
                main.serve();
            } catch (IOException closed) {
                return;
            }
        }, "Server thread", 1 << 20);
        server.setDaemon(true);
        server.start();
        ready.await();
        In hello = core.main.read();
        assertEquals(Layout.HELLO, core.main.kind);
        assertEquals(Layout.SCHEMA, hello.i64());
    }

    @AfterEach
    void stop() throws IOException {
        core.close();
    }

    private List<String> complete(String line, FakeCore.Ops ops) {
        return core.exchange(Layout.CALL, COMPLETE, out -> {
            out.i32(0);
            out.str(line);
        }, ops).list(In::str);
    }

    private static Core through(Port port) {
        return new Core(thread -> {
            port.out.reset();
            return port;
        });
    }

    private int ask(int argument) {
        return ask(main, argument);
    }

    private static int ask(Port port, int argument) {
        return (int) through(port).entityGetNumber(argument, 0);
    }

    private static void increment(int op, In arguments, Out result) {
        assertEquals(GET_NUMBER, op);
        result.f64(arguments.i32() + 1);
    }

    @Test
    void playerSlotsRequireTheSameEntityId() throws Exception {
        start(0);
        Region region = core.region;
        assertEquals(-1, region.latency(0));
        assertEquals(-1, region.latency(35));
        TestRegion.latency(region, 35, 0);
        assertEquals(0, region.latency(35));
        assertEquals(-1, region.inventoryRevision(35));
        TestRegion.inventoryRevision(region, 35, 33);
        assertEquals(-1, region.playerInput(35));
        TestRegion.playerInput(region, 35, 0);
        assertEquals(-1, region.playerWorld(35));
        TestRegion.playerWorld(region, 35, 1);
        assertEquals(1, region.playerWorld(35));
        int other = 35 + Layout.PLAYER_SLOTS;
        TestRegion.playerWorld(region, other, 0);
        assertEquals(-1, region.playerWorld(35));
        assertEquals(0, region.playerWorld(other));
        assertEquals(33, region.inventoryRevision(35));
        TestRegion.inventoryRevision(region, other, 41);
        assertEquals(-1, region.inventoryRevision(35));
        assertEquals(41, region.inventoryRevision(other));
        assertEquals(0, region.playerInput(35));
        assertEquals(-1, region.heldSlot(35));
        TestRegion.playerInput(region, 35, 32, 8);
        assertEquals(8, region.heldSlot(35));
        assertEquals(32, region.playerInput(35));
        TestRegion.playerInput(region, other, 127);
        assertEquals(-1, region.playerInput(35));
        assertEquals(127, region.playerInput(other));
        assertEquals(-1, region.heldSlot(35));
        assertEquals(0, region.latency(35));
        TestRegion.latency(region, other, 71);
        assertEquals(-1, region.latency(35));
        assertEquals(71, region.latency(other));
        TestRegion.latency(region, other, -1);
        assertEquals(-1, region.latency(other));
    }

    @Test
    void messagesOfAnySizeArriveWhole() throws Exception {
        start(0);
        for (int size : new int[] {0, 1, 4000, 4096, 5000, 200_000}) {
            String line = "x".repeat(size);
            assertEquals(List.of(line), complete(line, PortTest::increment));
        }
    }

    @Test
    void opsRunNestedInsideCalls() throws Exception {
        start(200_000);
        handler = line -> {
            int sum = 0;
            for (int i = 0; i < 100; i++) {
                sum += ask(i);
            }
            return List.of(String.valueOf(sum));
        };
        assertEquals(List.of("5050"), complete("", PortTest::increment));
    }

    @Test
    void coreMayCallBackDuringAnOp() throws Exception {
        start(0);
        handler = line -> {
            int depth = Integer.parseInt(line);
            return List.of(String.valueOf(depth == 0 ? 0 : ask(depth)));
        };
        FakeCore.Ops[] ops = new FakeCore.Ops[1];
        ops[0] = (op, arguments, result) -> {
            int depth = arguments.i32();
            result.f64(Integer.parseInt(complete(String.valueOf(depth - 1), ops[0]).getFirst()) + 1);
        };
        assertEquals(List.of("200"), complete("200", ops[0]));
    }

    private void tell(long token) {
        Out out = new Out();
        out.i64(token);
        out.bool(true);
        try {
            core.main.write(Layout.ONEWAY, DONE, 0, out);
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }

    /** What a note sets off may ask the core again, although the core has sent the next message already. */
    @Test
    void notesMayStartOpsOfTheirOwn() throws Exception {
        start(0);
        List<String> seen = new ArrayList<>();
        noteHandler = token -> seen.add("note " + token + " " + ask((int) token));
        handler = line -> {
            seen.add(line + " " + ask(10));
            seen.add("end " + ask(20));
            return List.of(line);
        };
        FakeCore.Ops ops = (op, arguments, result) -> {
            int argument = arguments.i32();
            if (argument == 10) {
                tell(3);
                tell(4);
                assertEquals(List.of("nested"), core.exchange(Layout.CALL, COMPLETE, out -> {
                    out.i32(0);
                    out.str("nested");
                }, (inner, number, answer) -> answer.f64(number.i32() + 1)).list(In::str));
                tell(5);
            }
            result.f64(argument + 1);
        };
        tell(1);
        tell(2);
        assertEquals(List.of("call"), complete("call", ops));
        assertEquals(List.of("note 1 2", "note 2 3", "note 3 4", "note 4 5", "nested 11", "end 21", "note 5 6", "call 11",
                "end 21"), seen);
    }

    /** The core refuses an op, but says first who has gone. */
    @Test
    void notesComeBeforeTheRefusal() throws Exception {
        start(0);
        List<String> seen = new ArrayList<>();
        noteHandler = token -> seen.add("note " + ask((int) token));
        handler = line -> {
            OpException refused = assertThrows(OpException.class, () -> ask(0));
            seen.add(refused.code.name());
            return List.of(line);
        };
        assertEquals(List.of("call"), complete("call", (op, arguments, result) -> {
            int argument = arguments.i32();
            if (argument == 0) {
                tell(7);
                throw new OpException(Err.GONE, "no such entity");
            }
            result.f64(argument + 1);
        }));
        assertEquals(List.of("note 8", "GONE"), seen);
    }

    @Test
    void failuresCrossInBothDirections() throws Exception {
        start(0);
        handler = line -> {
            OpException refused = assertThrows(OpException.class, () -> ask(0));
            assertEquals(Err.GONE, refused.code);
            throw new IllegalStateException("from the plugin");
        };
        OpException failure = assertThrows(OpException.class, () -> complete("", (op, arguments, result) -> {
            throw new OpException(Err.GONE, "no such entity");
        }));
        assertEquals(Err.INTERNAL, failure.code);
        assertTrue(failure.getMessage().contains("from the plugin"));
        handler = line -> List.of("alive");
        assertEquals(List.of("alive"), complete("", PortTest::increment));
    }

    private int recurse(int n) {
        return ask(n) + recurse(n + 1);
    }

    @Test
    void stackOverflowsDoNotBreakTheChannel() throws Exception {
        start(200_000);
        handler = line -> line.isEmpty() ? List.of("alive") : List.of("" + recurse(0));
        for (int i = 0; i < 15; i++) {
            OpException failure = assertThrows(OpException.class, () -> complete("deep", PortTest::increment));
            assertTrue(failure.getMessage().contains("StackOverflowError"), failure::getMessage);
            assertEquals(List.of("alive"), complete("", PortTest::increment));
        }
    }

    private static final class Unprintable extends RuntimeException {
        private static final long serialVersionUID = 1L;

        @Override
        public String getMessage() {
            throw new IllegalStateException("no message either");
        }
    }

    @Test
    void failureThatCannotBePrintedIsStillAnAnswer() throws Exception {
        start(0);
        handler = line -> {
            throw new Unprintable();
        };
        OpException failure = assertThrows(OpException.class, () -> complete("", PortTest::increment));
        assertTrue(failure.getMessage().contains("Unprintable"), failure::getMessage);
        handler = line -> List.of("alive");
        assertEquals(List.of("alive"), complete("", PortTest::increment));
    }

    private int overflow(int depth) {
        return overflow(depth + 1) + depth;
    }

    private int dive(int depth, int bottom) {
        return depth < bottom ? dive(depth + 1, bottom) : ask(bottom);
    }

    /** How many frames fit changes with every compilation, so this follows the end of the stack instead of measuring it once. */
    @Test
    void overflowInsideAnEventNearTheEndOfTheStackIsAnswered() throws Exception {
        start(0);
        int[] nested = new int[1];
        handler = line -> {
            if (line.equals("overflow")) {
                nested[0]++;
                return List.of("" + overflow(0));
            }
            try {
                return List.of("" + dive(0, Integer.parseInt(line)));
            } catch (StackOverflowError e) {
                return List.of("refused");
            }
        };
        FakeCore.Ops overflowing = (op, arguments, result) -> {
            assertThrows(OpException.class, () -> complete("overflow", PortTest::increment));
            increment(op, arguments, result);
        };
        int refused = 0;
        for (int round = 0, bottom = 3000; round < 250; round++) {
            String answer = complete("" + bottom, overflowing).getFirst();
            if (answer.equals("refused")) {
                refused++;
                bottom -= bottom / 8;
            } else {
                assertEquals("" + (bottom + 1), answer);
                bottom += bottom / 20;
            }
        }
        assertTrue(nested[0] > 50 && refused > 10, nested[0] + " events were nested, " + refused + " dives refused");
    }

    @Test
    void interruptedPluginsKeepTheirFlagAndTheChannel() throws Exception {
        start(0);
        handler = line -> {
            boolean before = Thread.currentThread().isInterrupted();
            Thread.currentThread().interrupt();
            int answer = ask(1);
            return List.of(before + " " + answer + " " + Thread.currentThread().isInterrupted());
        };
        assertEquals(List.of("false 2 true"), complete("", (op, arguments, result) -> {
            LockSupport.parkNanos(5_000_000);
            increment(op, arguments, result);
        }));
        assertEquals("true 2 true", complete("", PortTest::increment).getFirst());
    }

    @Test
    void eventsAnswerWithWhatChanged() throws Exception {
        start(0);
        eventHandler = event -> {
            assertEquals(COMMAND_SEND, event.number);
            assertEquals(COMMAND_SEND, main.current());
            ((Events.PlayerCommandSend) event).names(List.of("changed"));
            return true;
        };
        In answer = core.exchange(Layout.EVENT, COMMAND_SEND, out -> {
            out.i32(1);
            out.list(List.of("a", "b"), Out::str);
        }, PortTest::increment);
        assertEquals(1, answer.i32());
        assertEquals(List.of("changed"), answer.list(In::str));
    }

    /** Both sides sleep all the time. A wakeup that gets lost would hang the test. */
    @Test
    void noWakeupIsLostWhileParking() throws Exception {
        start(0);
        handler = line -> List.of(String.valueOf(ask(1)));
        assertTimeoutPreemptively(LIMIT, () -> {
            for (int i = 0; i < 20_000; i++) {
                complete("", PortTest::increment);
            }
        });
    }

    @Test
    void outboundChatKeepsServerReadsCurrent() throws Exception {
        start(0);
        AsyncPort async = new AsyncPort(core.region, hostAsync, event -> { }, () -> { }, IGNORED);
        try {
            Core channel = through(async.open());
            long before = async.changes();
            for (int player = 1; player <= 8; player++) {
                channel.playerMessage(player, new byte[] {(byte) player}, player % 2 == 0);
                In in = core.async.read();
                assertEquals(Layout.ONEWAY, core.async.kind);
                assertEquals(122, core.async.method);
                assertEquals(player, in.i32());
                assertEquals(player, in.bytes()[0]);
                assertEquals(player % 2 == 0, in.bool());
            }
            assertEquals(before, async.changes(), "delivery does not change the world");

            channel.invFree(17);
            In in = core.async.read();
            assertEquals(17, in.i32());
            assertTrue(async.changes() > before, "freeing an inventory still invalidates reads");
        } finally {
            async.stop();
        }
    }

    @Test
    void manyThreadsShareTheAsyncChannel() throws Exception {
        start(0);
        AtomicInteger oneway = new AtomicInteger();
        List<List<Integer>> seen = new ArrayList<>();
        for (int t = 0; t < 8; t++) {
            seen.add(new ArrayList<>());
        }
        AsyncPort async = new AsyncPort(core.region, hostAsync, event -> { }, () -> { }, IGNORED);
        Thread pump = pump((op, arguments, result) -> {
            if (op == GET_NUMBER) {
                increment(op, arguments, result);
            } else {
                int thread = arguments.i32();
                seen.get(thread).add(Integer.valueOf(arguments.str()));
                oneway.incrementAndGet();
            }
        });
        ConcurrentLinkedQueue<Throwable> failures = new ConcurrentLinkedQueue<>();
        List<Thread> threads = new ArrayList<>();
        for (int t = 0; t < 8; t++) {
            int number = t;
            threads.add(Thread.ofPlatform().uncaughtExceptionHandler((thread, e) -> failures.add(e)).start(() -> {
                for (int i = 0; i < 2000; i++) {
                    assertEquals(number * 10_000 + i + 1, ask(async.open(), number * 10_000 + i));
                    through(async.open()).playerStopSound(number, String.valueOf(i), (byte) 0);
                }
                Thread.currentThread().interrupt();
                assertEquals(1, ask(async.open(), 0));
                assertTrue(Thread.currentThread().isInterrupted());
            }));
        }
        for (Thread thread : threads) {
            assertTrue(thread.join(LIMIT));
        }
        assertEquals(List.of(), List.copyOf(failures));
        while (oneway.get() < 16_000) {
            Thread.sleep(1);
        }
        for (List<Integer> numbers : seen) {
            assertEquals(IntStream.range(0, 2000).boxed().toList(), numbers, "order of one thread");
        }
        pump.interrupt();
        async.stop();
    }

    private Thread pump(FakeCore.Ops ops) {
        return Thread.ofPlatform().daemon().start(() -> {
            try {
                while (true) {
                    In in = core.async.read();
                    FakeCore.serve(core.async, in, ops);
                }
            } catch (IOException | RuntimeException closed) {
                return;
            }
        });
    }

    @Test
    void asyncEventsRunOnThreadsOfTheirOwn() throws Exception {
        start(0);
        CountDownLatch together = new CountDownLatch(2);
        AsyncPort async = new AsyncPort(core.region, hostAsync, event -> {
            together.countDown();
            try {
                assertTrue(together.await(30, TimeUnit.SECONDS), "one event must not wait for the other");
            } catch (InterruptedException e) {
                throw new IllegalStateException(e);
            }
            ((Events.AsyncTabComplete) event).done(true);
        }, () -> { }, IGNORED);
        for (int id = 1; id <= 2; id++) {
            core.async.write(Layout.EVENT, TAB_COMPLETE, id, tabComplete());
        }
        for (int i = 0; i < 2; i++) {
            In answer = core.async.read();
            assertEquals(Layout.RETURN, core.async.kind);
            assertEquals(1, answer.i32());
            assertTrue(answer.bool());
        }
        async.stop();
        assertFalse(Thread.currentThread().isInterrupted());
    }

    @Test
    void asyncEventThatFailsInTheWorstWayIsAnswered() throws Exception {
        start(0);
        AsyncPort async = new AsyncPort(core.region, hostAsync, event -> {
            throw new Unprintable();
        }, () -> { }, IGNORED);
        core.async.write(Layout.EVENT, TAB_COMPLETE, 1, tabComplete());
        In answer = core.async.read();
        assertEquals(Layout.ERROR, core.async.kind);
        assertTrue(Failure.read(answer).getMessage().contains("Unprintable"));
        async.stop();
    }

    /** The core waits for an answer to every event, also while this side is stopping or out of threads. */
    @Test
    void asyncEventWithoutAThreadIsAnswered() throws Exception {
        start(0);
        AsyncPort async = new AsyncPort(core.region, hostAsync, event -> { }, () -> { }, IGNORED);
        async.stop();
        core.async.write(Layout.EVENT, TAB_COMPLETE, 1, tabComplete());
        core.async.read();
        assertEquals(Layout.ERROR, core.async.kind);
        Thread pump = pump(PortTest::increment);
        assertEquals(6, ask(async.open(), 5), "plugin threads are still served");
        pump.interrupt();
    }

    private static Out tabComplete() {
        Out out = new Out();
        out.i32(0);
        out.str("line");
        out.bool(false);
        out.list(List.<String>of(), Out::str);
        out.list(List.<byte[]>of(), Out::bytes);
        return out;
    }

    @Test
    void statusAndSubscriptionsAreVisibleToTheCore() throws Exception {
        start(0);
        core.region.busyWith(4, 58, 123L, 2);
        assertEquals(5, core.region.memory.get(Region.INT, Layout.OFF_PLUGIN));
        assertEquals(58, core.region.memory.get(Region.INT, Layout.OFF_EVENT));
        assertEquals(123L, core.region.memory.get(Region.LONG, Layout.OFF_SINCE));
        core.region.busyWith(-1, 0, 0, 0);
        assertEquals(0, core.region.memory.get(Region.INT, Layout.OFF_PLUGIN));
        core.region.wanted(33, true);
        core.region.wanted(34, true);
        core.region.wanted(33, false);
        assertEquals(4, core.region.memory.get(Region.INT, Layout.OFF_WANTED + 4));
        core.region.wanted(Layout.WANTED_BITS - 1, true);
        assertTrue(TestRegion.wanted(core.region).get(Layout.WANTED_BITS - 1));
        int after = Layout.OFF_WANTED + Layout.WANTED_BITS / Byte.SIZE;
        int before = core.region.memory.get(Region.INT, after);
        core.region.wanted(Layout.WANTED_BITS, (before & 1) == 0);
        assertEquals(before, core.region.memory.get(Region.INT, after));
    }
}
