package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import gopher.gen.Layout;
import gopher.link.TestRegion;
import io.netty.buffer.ByteBuf;
import io.netty.util.concurrent.EventExecutor;
import java.nio.ByteBuffer;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.function.BooleanSupplier;
import java.util.logging.Logger;
import java.util.stream.IntStream;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.Timeout;

class PacketCrewTest {
    private static final int PATIENCE_SECONDS = 20;

    /** Gives every connection the thread of its number and notes what the threads have done. */
    private static final class Desk implements PacketLoop.Sorter {
        final List<String> done = Collections.synchronizedList(new ArrayList<>());
        /** What the record with this content does before it is noted. */
        final Map<Integer, Runnable> first = new ConcurrentHashMap<>();
        final List<PacketWorker> threads = new ArrayList<>();
        final TestRegion.Wire wire;
        final PacketLoop reader;
        final PacketCrew crew;
        final Thread server = Thread.currentThread();

        Desk(int count) throws Exception {
            wire = TestRegion.wire();
            reader = new PacketLoop(wire.port, this, Logger.getAnonymousLogger());
            PacketLoop[] readers = Collections.nCopies(count, reader).toArray(PacketLoop[]::new);
            crew = new PacketCrew(readers, Logger.getAnonymousLogger());
            for (EventExecutor thread : crew) {
                threads.add((PacketWorker) thread);
            }
            reader.open();
        }

        @Override
        public void record(int method, int connection, ByteBuffer body, boolean more) {
            int content = body.get(body.position());
            threads.get(connection % threads.size()).take(() -> {
                first.getOrDefault(content, () -> { }).run();
                done.add(connection + ":" + content);
            });
        }

        @Override
        public void handOver() {
            threads.forEach(thread -> thread.handOver(() -> { }));
        }

        @Override
        public boolean settle() {
            return Thread.currentThread() == server;
        }

        void close() throws Exception {
            crew.shutdownGracefully(0, 1, TimeUnit.SECONDS).sync();
            reader.shutdownGracefully(0, 1, TimeUnit.SECONDS).sync();
            wire.close();
        }

        void until(BooleanSupplier reached) throws InterruptedException {
            long end = System.nanoTime() + TimeUnit.SECONDS.toNanos(PATIENCE_SECONDS);
            while (!reached.getAsBoolean() && System.nanoTime() < end) {
                Thread.sleep(1);
            }
            assertTrue(reached.getAsBoolean(), () -> "done: " + done);
        }
    }

    @Test
    @Timeout(value = 90, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void everyReaderHasItsOwnWorkerAndPreservesUnsignedConnectionOrder() throws Exception {
        var region = TestRegion.create();
        var logger = Logger.getAnonymousLogger();
        var readers = new PacketLoop[Layout.THREADS];
        var wires = new TestRegion.Wire[Layout.THREADS];
        CountDownLatch stopped = new CountDownLatch(1);
        CountDownLatch resume = new CountDownLatch(1);
        CountDownLatch passed = new CountDownLatch((Layout.THREADS - 1) * 64);
        class Lane implements PacketLoop.Sorter {
            PacketWorker worker;
            final List<Integer> outputs = new ArrayList<>();

            @Override
            public void record(int method, int id, ByteBuffer body, boolean more) {
                int value = body.get() & 255;
                worker.take(() -> {
                    if (id == Integer.MIN_VALUE && value == 0) {
                        stopped.countDown();
                        await(resume);
                    }
                    outputs.add(value);
                    if (worker.number() != 0) {
                        passed.countDown();
                    }
                });
            }

            @Override
            public void handOver() {
                worker.handOver(() -> {});
            }

            @Override
            public boolean settle() {
                return false;
            }
        }
        var lanes = new Lane[Layout.THREADS];
        for (int i = 0; i < readers.length; i++) {
            wires[i] = new TestRegion.Wire(region, i);
            lanes[i] = new Lane();
            readers[i] = new PacketLoop(wires[i].port, lanes[i], logger);
        }
        var crew = new PacketCrew(readers, logger);
        try {
            for (int i = 0; i < lanes.length; i++) {
                lanes[i].worker = crew.worker(Integer.MIN_VALUE + i);
                assertEquals(i, lanes[i].worker.number());
                readers[i].open();
            }
            assertEquals(Layout.THREADS - 1, crew.worker(-1).number());
            for (int n = 0; n < 64; n++) {
                for (int i = 0; i < lanes.length; i++) {
                    wires[i].send(Layout.PACKET_OUT, Integer.MIN_VALUE + i, n);
                }
            }
            assertTrue(stopped.await(PATIENCE_SECONDS, TimeUnit.SECONDS));
            assertTrue(passed.await(PATIENCE_SECONDS, TimeUnit.SECONDS));
            assertFalse(crew.drain(10, TimeUnit.MILLISECONDS));
            resume.countDown();
            assertTrue(crew.drain(PATIENCE_SECONDS, TimeUnit.SECONDS));
            for (Lane lane : lanes) {
                assertEquals(IntStream.range(0, 64).boxed().toList(), lane.outputs);
            }
        } finally {
            resume.countDown();
            crew.shutdownGracefully(0, 1, TimeUnit.SECONDS).sync();
            for (int i = 0; i < readers.length; i++) {
                readers[i].shutdownGracefully(0, 1, TimeUnit.SECONDS).sync();
                wires[i].close();
            }
        }
    }

    private static PlayerChannel player(PacketWorker thread) throws Exception {
        PlayerChannel channel = new PlayerChannel(null, null, null, new PlayerChannel.Wire() {
            @Override
            public void packet(ByteBuf packet) {}

            @Override
            public void closed() {}

            @Override
            public void gone() {}
        });
        thread.register(channel).sync();
        return channel;
    }

    /** The packet of the place has to leave before the mark that came behind it. */
    @Test
    @Timeout(value = 90, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void aPlaceTakesOnlyWorkForItsOwnThread() throws Exception {
        Desk desk = new Desk(2);
        CountDownLatch busy = new CountDownLatch(1);
        CountDownLatch resume = new CountDownLatch(1);
        try {
            PacketWorker own = desk.threads.getFirst();
            PacketLine line = new PacketLine(player(own));
            PacketLine.Place place = own.submit(line::reserve).get();
            place.take(() -> desk.threads.getLast().execute(() -> {
                busy.countDown();
                await(resume);
            }));
            await(busy);
            own.submit(() -> line.add(() -> desk.done.add("mark"))).get();
            place.take(() -> own.execute(() -> line.add(() -> desk.done.add("packet"))));
            place.pass();
            own.submit(() -> {}).get();
            assertEquals(List.of("packet", "mark"), desk.done);
        } finally {
            resume.countDown();
            desk.close();
        }
    }

    @Test
    @Timeout(value = 90, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void serverWorkWaitsForARecordStillInTheCoreBacklog() throws Exception {
        Desk desk = new Desk(1);
        try {
            desk.wire.announce(); // accepted, but no bytes in the ring yet
            var sent = new CountDownLatch(1);
            desk.threads.getFirst().execute(() -> {
                desk.done.add("injection");
                sent.countDown();
            });
            assertFalse(sent.await(30, TimeUnit.MILLISECONDS));
            desk.wire.publish(Layout.PACKET_OUT, 0, 1);
            desk.wire.send(Layout.PACKET_MARK, 0, 2);
            assertTrue(desk.crew.drain(PATIENCE_SECONDS, TimeUnit.SECONDS));
            assertEquals(List.of("0:1", "injection", "0:2"), desk.done);
        } finally {
            desk.crew.shutdownGracefully(0, 1, TimeUnit.SECONDS).sync();
            desk.reader.shutdownGracefully(0, 1, TimeUnit.SECONDS).sync();
            desk.wire.close();
        }
    }

    @Test
    @Timeout(value = 90, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void aHandlerCanDeferAnInjectionPastItsOwnMark() throws Exception {
        Desk desk = new Desk(1);
        CountDownLatch started = new CountDownLatch(1);
        CountDownLatch resume = new CountDownLatch(1);
        try {
            var worker = desk.threads.getFirst();
            desk.first.put(1, () -> worker.execute(() -> {
                started.countDown();
                await(resume);
                desk.done.add("injection");
            }));
            desk.wire.send(Layout.PACKET_MARK, 0, 1);
            assertTrue(started.await(PATIENCE_SECONDS, TimeUnit.SECONDS));
            assertEquals(0, desk.wire.waiting(0));
            assertEquals(1, desk.wire.tasks(0));
            resume.countDown();
            desk.until(() -> desk.wire.tasks(0) == 0);
            assertEquals(List.of("0:1", "injection"), desk.done);
        } finally {
            resume.countDown();
            desk.crew.shutdownGracefully(0, 1, TimeUnit.SECONDS).sync();
            desk.reader.shutdownGracefully(0, 1, TimeUnit.SECONDS).sync();
            desk.wire.close();
        }
    }

    private static void await(CountDownLatch latch) {
        try {
            latch.await(PATIENCE_SECONDS, TimeUnit.SECONDS);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
    }

    @Test
    @Timeout(value = 90, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void canStillDisablePluginsAfterAReaderHasStopped() throws Exception {
        Desk desk = new Desk(1);
        desk.reader.shutdownGracefully(0, 1, TimeUnit.SECONDS).sync();
        assertFalse(desk.crew.drain(1, TimeUnit.SECONDS));
    }

    @Test
    @Timeout(value = 90, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void finishPacketsBeforeDisablingTheirListeners() throws Exception {
        Desk desk = new Desk(2);
        CountDownLatch reading = new CountDownLatch(1);
        CountDownLatch read = new CountDownLatch(1);
        CountDownLatch handling = new CountDownLatch(1);
        CountDownLatch handled = new CountDownLatch(1);
        desk.reader.execute(() -> {
            reading.countDown();
            await(read);
        });
        desk.first.put(1, () -> {
            handling.countDown();
            await(handled);
        });
        try {
            assertTrue(reading.await(PATIENCE_SECONDS, TimeUnit.SECONDS));
            desk.wire.send(Layout.PACKET_OUT, 0, 1);
            desk.wire.send(Layout.PACKET_OUT, 1, 2);
            assertFalse(desk.crew.drain(20, TimeUnit.MILLISECONDS), "the reader has not handed over the packets");
            read.countDown();
            assertTrue(handling.await(PATIENCE_SECONDS, TimeUnit.SECONDS));
            desk.until(() -> desk.done.contains("1:2"));
            assertFalse(desk.crew.drain(20, TimeUnit.MILLISECONDS), "a listener is still running");
        } finally {
            read.countDown();
            handled.countDown();
        }
        assertTrue(desk.crew.drain(PATIENCE_SECONDS, TimeUnit.SECONDS));
        assertEquals(List.of("1:2", "0:1"), desk.done);
    }

    /** A plugin that takes its time with the packet of one player, or asks the core about it, holds up nobody else. */
    @Test
    @Timeout(value = 90, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void aSlowPlayerDoesNotHoldUpTheOthers() throws Exception {
        Desk desk = new Desk(2);
        CountDownLatch begun = new CountDownLatch(1);
        CountDownLatch over = new CountDownLatch(1);
        desk.first.put(1, () -> {
            begun.countDown();
            await(over);
        });
        desk.wire.send(Layout.PACKET_OUT, 0, 1);
        assertTrue(begun.await(PATIENCE_SECONDS, TimeUnit.SECONDS));
        desk.wire.send(Layout.PACKET_OUT, 1, 2);
        desk.wire.send(Layout.PACKET_OUT, 0, 3);
        desk.until(() -> desk.done.contains("1:2"));
        assertEquals(List.of("1:2"), desk.done);
        over.countDown();
        desk.until(() -> desk.done.size() == 3);
        assertEquals(List.of("1:2", "0:1", "0:3"), desk.done);
    }

    /** As on a real server, a task that fails costs nobody else anything. */
    @Test
    @Timeout(value = 90, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void tasksOfPluginsMayFail() throws Exception {
        Desk desk = new Desk(1);
        desk.threads.getFirst().execute(() -> {
            throw new IllegalStateException("on purpose");
        });
        desk.threads.getFirst().execute(() -> {
            throw new StackOverflowError("on purpose");
        });
        desk.wire.send(Layout.PACKET_OUT, 0, 1);
        desk.until(() -> desk.done.contains("0:1"));
        assertFalse(desk.threads.getFirst().isShuttingDown());
    }

    /** A real server sends from the thread that plugins give their work to, so that work never overtakes a packet. */
    @Test
    @Timeout(value = 90, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void workOfPluginsGoesBehindWhatTheCoreHadSent() throws Exception {
        Desk desk = new Desk(2);
        CountDownLatch held = new CountDownLatch(1);
        CountDownLatch free = new CountDownLatch(1);
        desk.reader.execute(() -> {
            held.countDown();
            await(free);
        });
        assertTrue(held.await(PATIENCE_SECONDS, TimeUnit.SECONDS));
        desk.wire.send(Layout.PACKET_OUT, 0, 1);
        desk.wire.send(Layout.PACKET_OUT, 0, 2);
        for (int i = 0; i < 3; i++) {
            String name = "work " + i;
            desk.threads.get(0).execute(() -> desk.done.add(name));
        }
        Thread.sleep(200);
        assertFalse(desk.done.contains("work 0"), "the work did not wait for the packets");
        free.countDown();
        desk.until(() -> desk.done.size() == 5);
        assertEquals(List.of("0:1", "0:2", "work 0", "work 1", "work 2"), desk.done);
    }

    /** What a plugin sends itself must not end up behind what it lets the core send afterwards. */
    @Test
    @Timeout(value = 90, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void whatTheCoreSendsLaterGoesBehindWorkOfPlugins() throws Exception {
        Desk desk = new Desk(2);
        CountDownLatch held = new CountDownLatch(1);
        CountDownLatch free = new CountDownLatch(1);
        desk.first.put(1, () -> {
            held.countDown();
            await(free);
        });
        desk.wire.send(Layout.PACKET_OUT, 0, 1);
        assertTrue(held.await(PATIENCE_SECONDS, TimeUnit.SECONDS));
        desk.wire.send(Layout.PACKET_OUT, 0, 2);
        Thread other = Thread.ofPlatform().start(() -> desk.threads.get(0).execute(() -> desk.done.add("other")));
        other.join();
        desk.threads.get(0).execute(() -> desk.done.add("work"));
        desk.wire.send(Layout.PACKET_OUT, 0, 3);
        desk.wire.send(Layout.PACKET_OUT, 1, 4);
        desk.until(() -> desk.done.contains("1:4")); // so the first thread has got everything as well
        free.countDown();
        desk.until(() -> desk.done.size() == 6);
        assertEquals(List.of("1:4", "0:1", "0:2", "other", "work", "0:3"), desk.done);
    }

    /** A single batch straddles the position recorded by the server thread. */
    @Test
    @Timeout(value = 60, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void aBarrierCanSplitOneHandOver() throws Exception {
        Desk desk = new Desk(1);
        CountDownLatch held = new CountDownLatch(1);
        CountDownLatch free = new CountDownLatch(1);
        desk.reader.execute(() -> {
            held.countDown();
            await(free);
        });
        assertTrue(held.await(PATIENCE_SECONDS, TimeUnit.SECONDS));
        desk.wire.send(Layout.PACKET_OUT, 0, 1);
        desk.threads.getFirst().execute(() -> desk.done.add("barrier"));
        desk.wire.send(Layout.PACKET_OUT, 0, 2);
        free.countDown();
        desk.until(() -> desk.done.size() == 3);
        assertEquals(List.of("0:1", "barrier", "0:2"), desk.done);
        desk.until(() -> desk.wire.waiting(0) == 0);
    }

    /** Many plugin threads and the core at the same time, with packets that go wrong. */
    @Test
    @Timeout(value = 90, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void nothingGetsLostOrChangesPlacesInACrowd() throws Exception {
        int givers = 4;
        int each = 5000;
        Desk desk = new Desk(4);
        desk.first.put(7, () -> {
            throw new IllegalStateException("on purpose");
        });
        List<Thread> threads = new ArrayList<>();
        for (int giver = 0; giver < givers; giver++) {
            String name = "giver " + giver + ":";
            PacketWorker worker = desk.threads.get(giver);
            threads.add(Thread.ofPlatform().start(() -> {
                for (int i = 0; i < each; i++) {
                    String step = name + i;
                    worker.execute(() -> desk.done.add(step));
                }
            }));
        }
        for (int i = 0; i < each; i++) {
            desk.wire.send(Layout.PACKET_OUT, i % givers, i % 100);
        }
        for (Thread thread : threads) {
            thread.join();
        }
        desk.until(() -> desk.done.size() == givers * each + each - each / 100);
        for (int giver = 0; giver < givers; giver++) {
            int player = giver;
            assertEquals(IntStream.range(0, each).mapToObj(i -> "giver " + player + ":" + i).toList(),
                    desk.done.stream().filter(step -> step.startsWith("giver " + player)).toList());
            assertEquals(IntStream.range(0, each).filter(i -> i % givers == player && i % 100 != 7).mapToObj(i -> player + ":" + i % 100).toList(),
                    desk.done.stream().filter(step -> step.startsWith(player + ":")).toList());
        }
    }

    /** The core ends plugins that hang, and cannot see it from the channel, which is always read. */
    @Test
    @Timeout(value = 90, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
    void theCoreLearnsThatAThreadHangs() throws Exception {
        Desk desk = new Desk(2);
        CountDownLatch over = new CountDownLatch(1);
        desk.first.put(1, () -> await(over));
        desk.wire.send(Layout.PACKET_OUT, 0, 1);
        desk.wire.send(Layout.PACKET_OUT, 0, 2);
        desk.wire.send(Layout.PACKET_OUT, 1, 3);
        desk.until(() -> desk.done.contains("1:3") && desk.wire.waiting(0) == 2 && desk.wire.waiting(1) == 0);
        over.countDown();
        desk.until(() -> desk.wire.waiting(0) == 0);
    }
}
