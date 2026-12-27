package gopher.peer;

import static gopher.peer.Shared.I;
import static gopher.peer.Shared.MEM;

import gopher.gen.Core;
import gopher.gen.Layout;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.HashMap;
import java.util.Map;

/** Block reads through copies of whole sections, checked against the shared counters. */
final class Sections {
    private record Key(int world, int x, int y, int z) {}

    private static final class Copy {
        final long counter;
        int revision;
        final short[] states = new short[4096];

        Copy(long counter) {
            this.counter = counter;
        }
    }

    private final Core core;
    private final Map<Key, Copy> copies = new HashMap<>();
    private Key lastKey;
    private Copy last;
    int fetches;

    Sections(Core core) {
        this.core = core;
    }

    void forget() {
        copies.clear();
        lastKey = null;
    }

    private Copy find(int world, int x, int y, int z) {
        Key k = lastKey;
        if (k == null || k.x != x >> 4 || k.y != y >> 4 || k.z != z >> 4 || k.world != world) {
            k = new Key(world, x >> 4, y >> 4, z >> 4);
            lastKey = k;
            last = copies.get(k);
        }
        Copy c = last;
        if (c == null) {
            c = new Copy(Layout.section(world, k.x, k.y, k.z));
            copies.put(k, c);
            last = c;
            fetch(k, c, (int) I.getVolatile(MEM, c.counter));
        }
        return c;
    }

    private void fetch(Key k, Copy c, int revision) {
        byte[] b = core.blockSection(k.world, k.x, k.y, k.z);
        ByteBuffer.wrap(b).order(ByteOrder.LITTLE_ENDIAN).asShortBuffer().get(c.states);
        c.revision = revision;
        fetches++;
    }

    private static int index(int x, int y, int z) {
        return (y & 15) << 8 | (z & 15) << 4 | x & 15;
    }

    int get(int world, int x, int y, int z) {
        Copy c = find(world, x, y, z);
        int revision = (int) I.getVolatile(MEM, c.counter);
        if (revision != c.revision) {
            fetch(lastKey, c, revision);
        }
        return c.states[index(x, y, z)] & 0xffff;
    }

    void set(int world, int x, int y, int z, int state) {
        int revision = core.blockSet(world, x, y, z, state, false);
        Copy c = find(world, x, y, z);
        if (revision == c.revision + 1) {
            c.states[index(x, y, z)] = (short) state;
            c.revision = revision;
        }
    }
}
