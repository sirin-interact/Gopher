package gopher.link;

import gopher.gen.In;
import gopher.gen.Layout;
import gopher.gen.Out;
import java.io.IOException;
import java.lang.foreign.Arena;
import java.lang.foreign.MemorySegment;
import java.util.BitSet;

/** Shared memory without another process. */
public final class TestRegion {
    private TestRegion() {}

    public static Region create() {
        return FakeCore.format(Arena.global().allocate(FakeCore.SIZE, Long.BYTES), 0);
    }

    /** The packets of players when there are none. */
    public static PacketPort packets() throws IOException {
        return new PacketPort(create(), FakeCore.pair()[0]);
    }

    /** Counts a change of a section, as the core does with every block. */
    public static int touch(Region region, int world, int x, int y, int z) {
        return (int) Region.INTS.getAndAdd(region.memory, Layout.section(world, x, y, z), 1) + 1;
    }

    /** The events that somebody listens to. */
    public static BitSet wanted(Region region) {
        BitSet wanted = new BitSet();
        for (int event = 0; event < 2048; event++) {
            int word = region.memory.get(Region.INT, Layout.OFF_WANTED + (event >> 5) * 4L);
            wanted.set(event, (word & 1 << (event & 31)) != 0);
        }
        return wanted;
    }

    /** What the other side reads of a message. */
    public static In carry(Out out) {
        MemorySegment memory = MemorySegment.ofArray(new byte[Math.max(1, out.size())]);
        out.copyTo(0, memory, 0, out.size());
        In in = new In();
        in.add(memory, 0, out.size());
        return in;
    }
}
