package gopher.live.world;

import gopher.gen.Core;
import gopher.live.Live;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.Arrays;

/**
 * Copies of sections for one thread. A copy counts as long as the shared counter of its section stands still. The first
 * read of a section within a tick asks for the one block, the second fetches all of them.
 */
final class SectionCache {
    static final int VOLUME = 4096;
    private static final int COPIES = 512;
    private static final int NEVER = -1;
    private static final ThreadLocal<SectionCache> OF_THREAD = ThreadLocal.withInitial(SectionCache::new);

    private static final class Section {
        private final int world;
        private final int x;
        private final int y;
        private final int z;
        private int lastAsked;
        private int revision;
        private boolean fetched;
        /** Null when all blocks have the same state. */
        private char[] states;
        private char single;

        Section(int world, int x, int y, int z) {
            this.world = world;
            this.x = x;
            this.y = y;
            this.z = z;
            lastAsked = NEVER;
        }

        int get(int index) {
            return states == null ? single : states[index];
        }

        void set(int index, int state) {
            if (states == null) {
                states = new char[VOLUME];
                Arrays.fill(states, single);
            }
            states[index] = (char) state;
        }
    }

    private final Section[] sections = new Section[COPIES];

    static SectionCache current() {
        return OF_THREAD.get();
    }

    private static int slot(int world, int x, int y, int z) {
        return (x & 15 | (z & 15) << 4) * 31 + y + world * 0x9E3779B1 & COPIES - 1;
    }

    static int index(int x, int y, int z) {
        return (y & 15) << 8 | (z & 15) << 4 | x & 15;
    }

    private Section section(int world, int x, int y, int z) {
        int slot = slot(world, x, y, z);
        Section section = sections[slot];
        if (section == null || section.x != x || section.z != z || section.y != y || section.world != world) {
            section = new Section(world, x, y, z);
            sections[slot] = section;
        }
        return section;
    }

    private static int revision(Section section) {
        return Live.region().sectionRevision(section.world, section.x, section.y, section.z);
    }

    int get(int world, int x, int y, int z) {
        Section section = section(world, x >> 4, y >> 4, z >> 4);
        if (section.fetched && section.revision == revision(section)) {
            return section.get(index(x, y, z));
        }
        int tick = Live.tick();
        if (section.lastAsked != tick) {
            section.lastAsked = tick;
            return Live.core().blockGet(world, x, y, z);
        }
        fetch(section);
        return section.get(index(x, y, z));
    }

    /** The counter is read first: what changes meanwhile makes the copy old, never wrongly new. */
    private static void fetch(Section section) {
        int revision = revision(section);
        char[] states = chars(Live.core().blockSection(section.world, section.x, section.y, section.z));
        section.single = states[0];
        section.states = states.length == 1 ? null : states;
        section.revision = revision;
        section.fetched = true;
    }

    static char[] chars(byte[] content) {
        char[] values = new char[content.length / Character.BYTES];
        ByteBuffer.wrap(content).order(ByteOrder.LITTLE_ENDIAN).asCharBuffer().get(values);
        return values;
    }

    /** The states of a whole section, for a snapshot. Never changed afterwards. */
    static char[] copy(int world, int x, int y, int z) {
        Section section = new Section(world, x, y, z);
        fetch(section);
        if (section.states == null) {
            section.set(0, section.single);
        }
        return section.states;
    }

    /** Only when nothing else has changed since the last look, the old copy with the new block is right. */
    void set(int world, int x, int y, int z, int state, boolean physics) {
        Core core = Live.core();
        int revision = core.blockSet(world, x, y, z, state, physics);
        Section section = section(world, x >> 4, y >> 4, z >> 4);
        if (section.fetched && revision == section.revision + 1) {
            section.set(index(x, y, z), state);
            section.revision = revision;
        }
    }
}
