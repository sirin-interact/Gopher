package gopher.peer;

import gopher.gen.Layout;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.lang.foreign.Arena;
import java.lang.foreign.MemorySegment;
import java.lang.foreign.ValueLayout;
import java.lang.invoke.VarHandle;
import java.nio.ByteOrder;
import java.nio.channels.FileChannel;
import java.nio.file.Path;
import java.nio.file.StandardOpenOption;

/** The mapped region. */
final class Shared {
    static final ValueLayout.OfInt INT = ValueLayout.JAVA_INT.withOrder(ByteOrder.LITTLE_ENDIAN);
    static final ValueLayout.OfLong LONG = ValueLayout.JAVA_LONG.withOrder(ByteOrder.LITTLE_ENDIAN);
    static final VarHandle I = INT.varHandle();
    static final VarHandle L = LONG.varHandle();
    static final MemorySegment MEM = map(System.getenv("GOPHER_REGION"));

    private Shared() {}

    private static MemorySegment map(String name) {
        try (FileChannel f = FileChannel.open(Path.of(name), StandardOpenOption.READ, StandardOpenOption.WRITE)) {
            MemorySegment m = f.map(FileChannel.MapMode.READ_WRITE, 0, f.size(), Arena.global());
            if ((long) L.getVolatile(m, (long) Layout.OFF_MAGIC) != Layout.MAGIC || m.get(INT, Layout.OFF_VERSION) != Layout.VERSION) {
                throw new IllegalStateException("not a bridge region of version " + Layout.VERSION);
            }
            return m;
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }

    static void want(int event, boolean on) {
        long word = Layout.OFF_WANTED + (event >> 5) * 4L;
        if (on) {
            I.getAndBitwiseOr(MEM, word, 1 << (event & 31));
        } else {
            I.getAndBitwiseAnd(MEM, word, ~(1 << (event & 31)));
        }
    }

    static void working(int plugin, int what) {
        I.setOpaque(MEM, (long) Layout.OFF_PLUGIN, plugin);
        I.setOpaque(MEM, (long) Layout.OFF_EVENT, what);
        L.setOpaque(MEM, (long) Layout.OFF_SINCE, System.nanoTime());
    }

    static void die(int code, String why) {
        System.err.println("peer: " + why);
        System.err.flush();
        Runtime.getRuntime().halt(code);
    }
}
