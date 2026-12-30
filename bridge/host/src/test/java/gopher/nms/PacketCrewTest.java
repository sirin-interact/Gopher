package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import gopher.gen.Layout;
import gopher.link.TestRegion;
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

        Desk(int count) throws Exception {
            wire = TestRegion.wire();
            reader = new PacketLoop(wire.port, this, Logger.getAnonymousLogger());
            for (EventExecutor thread : new PacketCrew(count, reader, Logger.getAnonymousLogger())) {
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
            threads.forEach(PacketWorker::handOver);
        }

        void until(BooleanSupplier reached) throws InterruptedException {
            long end = System.nanoTime() + TimeUnit.SECONDS.toNanos(PATIENCE_SECONDS);
            while (!reached.getAsBoolean() && System.nanoTime() < end) {
                Thread.sleep(1);
            }
            assertTrue(reached.getAsBoolean(), () -> "done: " + done);
        }
    }

    private static void await(CountDownLatch latch) {
        try {
            latch.await(PATIENCE_SECONDS, TimeUnit.SECONDS);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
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
}
