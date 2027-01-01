package gopher.live.world;

import gopher.gen.Cells;
import gopher.live.Live;
import gopher.live.world.state.BlockStates;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.function.Supplier;

/**
 * Copies of sections for one thread. A copy counts as long as the shared counter of its section stands still. The first
 * read of a section within a tick asks for the one block, the second fetches all of them. Changes without physics go the
 * same way: from the second one on they wait in the copy, until the core works again or is asked for anything else.
 */
final class SectionCache {
    /** Powers of two. On the server thread 128 blocks to each side and 256 up do not get in each other's way. */
    private static final int COPIES = 512;
    private static final int COPIES_FOR_CHANGES = 1024;
    private static final int NEVER = -1;
    private static final int SECTIONS_AT_ONCE = 64;
    private static final ThreadLocal<SectionCache> OF_THREAD = ThreadLocal.withInitial(SectionCache::new);
    /** The one of the server thread, the only one that changes blocks. */
    private static SectionCache writing;
    /** Set for the one op that may overtake the waiting changes. */
    private static boolean overtaking;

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
        private int lastChanged;
        /** The blocks whose change waits here, or null. */
        private long[] waiting;

        Section(int world, int x, int y, int z) {
            this.world = world;
            this.x = x;
            this.y = y;
            this.z = z;
            lastAsked = NEVER;
            lastChanged = NEVER;
        }

        int get(int index) {
            return states == null ? single : states[index];
        }

        void set(int index, int state) {
            if (states == null) {
                states = new char[Sections.VOLUME];
                Arrays.fill(states, single);
            }
            states[index] = (char) state;
        }
    }

    private final Section[] sections;
    private final List<Section> changed = new ArrayList<>();
    private Section latest;

    private SectionCache() {
        boolean writes = Live.onServerThread();
        sections = new Section[writes ? COPIES_FOR_CHANGES : COPIES];
        if (writes) {
            writing = this;
        }
    }

    static SectionCache current() {
        SectionCache known = writing;
        return known != null && Live.onServerThread() ? known : OF_THREAD.get();
    }

    private int slot(int world, int x, int y, int z) {
        int near = x & 7 | (z & 7) << 3 | (y & 15) << 6;
        return near + (x >> 3) * 37 + (z >> 3) * 101 + world * 0x9E3779B1 & sections.length - 1;
    }

    private Section section(int world, int x, int y, int z) {
        Section last = latest;
        if (last != null && last.x == x && last.y == y && last.z == z && last.world == world) {
            return last;
        }
        return latest = found(world, x, y, z);
    }

    private Section found(int world, int x, int y, int z) {
        int slot = slot(world, x, y, z);
        Section section = sections[slot];
        if (section == null || section.x != x || section.z != z || section.y != y || section.world != world) {
            if (section != null && section.waiting != null) {
                flush();
            }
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
        if (isCurrent(section)) {
            return section.get(Sections.index(x, y, z));
        }
        int tick = Live.tick();
        if (section.lastAsked != tick) {
            section.lastAsked = tick;
            return overtaking(() -> Live.core().blockGet(world, x, y, z));
        }
        fetch(section);
        return section.get(Sections.index(x, y, z));
    }

    private static boolean isCurrent(Section section) {
        return section.waiting != null || section.fetched && section.revision == revision(section);
    }

    /** The counter is read first: what changes meanwhile makes the copy old, never wrongly new. */
    private static void fetch(Section section) {
        int revision = revision(section);
        char[] states = Sections.chars(overtaking(() -> Live.core().blockSection(section.world, section.x, section.y, section.z)));
        section.single = states[0];
        section.states = states.length == 1 ? null : states;
        section.revision = revision;
        section.fetched = true;
    }

    /** The states of a section for a snapshot, or a single one when all blocks have the same. */
    static char[] copy(int world, int x, int y, int z) {
        return Sections.chars(Live.core().blockSection(world, x, y, z));
    }

    /**
     * Reports false when the change has to go to the core at once, which is where the first one of a tick fails if it has to. So
     * does a block with something inside, which the core may drop, unless it is sealed. Then it is what waits in any case.
     */
    private boolean waits(int world, int x, int y, int z, int state, boolean sealed) {
        if (this != writing) {
            return false;
        }
        Section section = section(world, x >> 4, y >> 4, z >> 4);
        int tick = Live.tick();
        if (section.lastChanged != tick && !sealed) {
            section.lastChanged = tick;
            return false;
        }
        if (!isCurrent(section)) {
            fetch(section);
        }
        int index = Sections.index(x, y, z);
        if (section.get(index) == state) {
            return true;
        }
        if (!sealed && BlockStates.hasEntity(section.get(index))) {
            flush();
            return false;
        }
        if (section.waiting == null) {
            section.waiting = new long[Sections.VOLUME / Long.SIZE];
            changed.add(section);
        }
        section.waiting[index >> 6] |= 1L << index;
        section.set(index, state);
        return true;
    }

    /** Runs one op that has nothing to do with the waiting changes. What plugins do while it waits is no part of it. */
    private static <T> T overtaking(Supplier<T> op) {
        if (!Live.onServerThread()) {
            return op.get();
        }
        overtaking = true;
        try {
            return op.get();
        } finally {
            overtaking = false;
        }
    }

    /** Whether the op that begins now may overtake the changes. */
    static boolean overtakes() {
        boolean overtakes = overtaking;
        overtaking = false;
        return overtakes;
    }

    static boolean isWaiting() {
        return writing != null && !writing.changed.isEmpty();
    }

    static void flushAll() {
        if (writing != null) {
            writing.flush();
        }
    }

    private void flush() {
        while (!changed.isEmpty()) {
            int world = changed.getFirst().world;
            List<Section> sections = new ArrayList<>();
            for (var all = changed.iterator(); all.hasNext() && sections.size() < SECTIONS_AT_ONCE; ) {
                Section section = all.next();
                if (section.world == world) {
                    sections.add(section);
                    all.remove();
                }
            }
            send(world, sections);
        }
    }

    private static void send(int world, List<Section> sections) {
        List<Cells> edits = new ArrayList<>(sections.size());
        for (Section section : sections) {
            char[] states = section.states == null ? new char[] {section.single} : section.states;
            edits.add(CellSet.cells(section.x, section.y, section.z, section.waiting, states));
            section.waiting = null;
            section.fetched = false;
        }
        int[] revisions = overtaking(() -> Live.core().blockEdit(world, edits));
        for (int i = 0; i < revisions.length; i++) {
            Section section = sections.get(i);
            if (section.waiting == null && !section.fetched) {
                section.fetched = revisions[i] == section.revision + 1;
                section.revision = revisions[i];
            }
        }
    }

    /** Takes away or replaces a block without anything falling out of it. */
    void setSealed(int world, int x, int y, int z, int state) {
        if (!waits(world, x, y, z, state, true)) {
            throw new IllegalStateException("only the server thread changes blocks");
        }
    }

    /** Only when nothing else has changed since the last look, the old copy with the new block is right. */
    void set(int world, int x, int y, int z, int state, boolean physics) {
        if (!physics && waits(world, x, y, z, state, false)) {
            return;
        }
        Section section = section(world, x >> 4, y >> 4, z >> 4);
        int lastChanged = section.lastChanged;
        section.lastChanged = NEVER; // until this one has not failed
        int before = section.revision;
        boolean known = section.fetched;
        int revision = physics ? Live.core().blockSet(world, x, y, z, state, true)
                : overtaking(() -> Live.core().blockSet(world, x, y, z, state, false));
        section.lastChanged = lastChanged;
        // Plugins that were asked meanwhile may have made a newer copy, which does not have what came after them.
        if (known && section.revision == before && revision == before + 1) {
            section.set(Sections.index(x, y, z), state);
            section.revision = revision;
        }
    }
}
