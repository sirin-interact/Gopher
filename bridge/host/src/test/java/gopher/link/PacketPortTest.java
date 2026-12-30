package gopher.link;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

import gopher.gen.In;
import gopher.gen.Layout;
import gopher.gen.Out;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.lang.foreign.MemorySegment;
import java.nio.ByteBuffer;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.stream.IntStream;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.Timeout;

@Timeout(value = 20, threadMode = Timeout.ThreadMode.SEPARATE_THREAD)
class PacketPortTest {
    @Test
    void interactiveRecordsEndTheTurnWithoutOvertakingEarlierOutput() throws Exception {
        var wire = TestRegion.wire();
        for (int i = 0; i < 100; i++) {
            int method = switch (i) {
                case 4 -> Layout.PACKET_IN;
                case 52 -> Layout.PACKET_MARK;
                default -> Layout.PACKET_OUT;
            };
            wire.send(method, 1, i);
        }
        List<Integer> order = new ArrayList<>();
        PacketPort.Receiver reader = (method, connection, body, more) -> order.add(body.get() & 255);
        int first = wire.port.receive(reader, 256);
        assertTrue(first >= 5 && first < 52);
        assertEquals(53 - first, wire.port.receive(reader, 256));
        assertEquals(47, wire.port.receive(reader, 256));
        assertEquals(IntStream.range(0, 100).boxed().toList(), order);
        assertEquals(wire.port.sent(), wire.port.received());
    }

    @Test
    void aStreamOfLargeRecordsYieldsToOtherTasks() throws Exception {
        Region region = TestRegion.create();
        Doorbell[] bells = FakeCore.pair();
        try {
            PacketPort port = new PacketPort(region, bells[0]);
            FakeCore.Side core = new FakeCore.Side(region, Layout.PACKET_CHANNEL, bells[1]);
            Out out = new Out();
            out.bytes(new byte[4092]);
            core.write(Layout.ONEWAY, Layout.PACKET_OUT, 1, out);
            int read = port.receive((method, id, body, more) -> {
                try {
                    core.write(Layout.ONEWAY, Layout.PACKET_OUT, 1, out);
                } catch (IOException e) {
                    throw new UncheckedIOException(e);
                }
            }, 256);
            assertTrue(read > 1 && read < 256);
            assertEquals(1, port.receive((method, id, body, more) -> {}, 256));
            assertEquals(port.sent(), port.received());
        } finally {
            for (Doorbell bell : bells) {
                bell.close();
            }
        }
    }

    @Test
    void fragmentedSlicesSurviveSourceReuseAndRingWrap() throws Exception {
        Region region = TestRegion.create();
        Doorbell[] bells = FakeCore.pair();
        try {
            PacketPort port = new PacketPort(region, bells[0]);
            FakeCore.Side core = new FakeCore.Side(region, Layout.PACKET_CHANNEL, bells[1]);
            byte[] bytes = new byte[9000];
            for (int i = 0; i < 20; i++) {
                Arrays.fill(bytes, (byte) i);
                bytes[0] = bytes[bytes.length - 1] = -1;
                if (i % 2 == 0) {
                    port.send(Layout.PACKET_IN, i, MemorySegment.ofArray(bytes).asSlice(1, bytes.length - 2));
                } else {
                    port.send(Layout.PACKET_IN, i, ByteBuffer.wrap(bytes, 1, bytes.length - 2));
                }
                Arrays.fill(bytes, (byte) 99);
                In in = core.read();
                assertEquals(Layout.PACKET_IN, core.method);
                assertEquals(i, core.id);
                assertEquals(bytes.length - 2, in.remaining());
                while (in.remaining() > 0) {
                    assertEquals(i, in.u8());
                }
            }
        } finally {
            for (Doorbell bell : bells) {
                bell.close();
            }
        }
    }
}
