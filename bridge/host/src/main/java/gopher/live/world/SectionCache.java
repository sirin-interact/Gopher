package gopher.live.world;

import gopher.gen.Cells;
import gopher.gen.WorldInfo;
import gopher.link.SharedSection;
import gopher.link.SharedWorlds;
import gopher.live.Live;
import gopher.live.world.state.BlockStates;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.function.Supplier;

/**
 * What one thread knows about sections. It reads blocks right from the memory of the core, and makes a copy of a section that is
 * read a lot. Where that memory is not shared, the first read of a section within a tick asks for the one block, and the second
 * fetches all of them. A copy counts as long as the shared counter of its section stands still. Changes without physics go the same way: from
 * the second one on they wait in the copy, until the core works again or is asked for anything else. So do those with physics that nobody
 * notices. Other threads find in the copies what waits there.
 */
final class SectionCache {
    /** Powers of two. On the server thread 128 blocks to each side and 256 up do not get in each other's way. */
    private static final int COPIES = 512;
    private static final int COPIES_FOR_CHANGES = 1024;
    /** So many reads in the memory of the core take as much longer than those of a copy as it takes to make one. */
    private static final int LOOKS_BEFORE_COPY = 256;
    /** So many looks at neighbours within a tick, which are seven for each change, take as long as it takes the core to send a whole section. */
    private static final int LOOKS_BEFORE_FETCH = 64;
    /** While changes wait in other sections it already pays after the first change of a section, because all of them have to go to the core before each one that does not wait. */
    private static final int LOOKS_OF_ONE = 7;
    private static final int NEVER = -1;
    private static final int SECTIONS_AT_ONCE = 64;
    private static final int WAITS = 3;
    /** Up to so many changes of a section go to the core one by one, because for an edit it takes up the whole section. */
    private static final int FEW = 8;
    private static final ThreadLocal<SectionCache> OF_THREAD = ThreadLocal.withInitial(SectionCache::new);
    /** The one of the server thread, the only one that changes blocks. */
    private static SectionCache writing;
    /** Whether the core may not know of all changes yet. */
    private static volatile boolean behind;
    /** Set for the one op that may overtake the waiting changes. */
    private static boolean overtaking;

    private static final class Section {
        private final int world;
        private final int x;
        private final int y;
        private final int z;
        /** Null where the memory of the core is not shared. */
        private final SharedSection shared;
        private int looks;
        private int lastSeen;
        private int lastAsked;
        private int revision;
        private boolean fetched;
        /** Null when all blocks have the same state. */
        private char[] states;
        private char single;
        private int lastChanged;
        /** The blocks whose change waits here, or null. */
        private volatile long[] waiting;
        /** Those that are on their way to the core, or null. They leave this field after the core has them, so that other threads find them in one place or the other. */
        private volatile long[] leaving;

        Section(int world, int x, int y, int z) {
            this.world = world;
            this.x = x;
            this.y = y;
            this.z = z;
            SharedWorlds worlds = Live.region().worlds();
            shared = worlds == null ? null : worlds.section(world, x, y, z);
            lastSeen = NEVER;
            lastAsked = NEVER;
            lastChanged = NEVER;
        }

        boolean is(int world, int x, int y, int z) {
            return this.x == x && this.y == y && this.z == z && this.world == world;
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

    /** Each has two places, the first in the first half. */
    private final Section[] sections;
    private final int places;
    private final List<Section> changed = new ArrayList<>();
    private Section latest;

    private SectionCache() {
        boolean writes = Live.onServerThread();
        places = writes ? COPIES_FOR_CHANGES : COPIES;
        sections = new Section[2 * places];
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
        return near + (x >> 3) * 37 + (z >> 3) * 101 + world * 0x9E3779B1 & places - 1;
    }

    /** The other place, where those that share the first one are far apart. */
    private int second(int world, int x, int y, int z) {
        int mixed = (x * 0x9E3779B1 ^ z * 0x85EBCA6B ^ y * 0xC2B2AE35) + world * 0x27D4EB2F;
        return places + ((mixed ^ mixed >>> 15) & places - 1);
    }

    private Section section(int world, int x, int y, int z) {
        Section last = latest;
        if (last != null && last.is(world, x, y, z)) {
            return last;
        }
        return latest = found(world, x, y, z);
    }

    private Section found(int world, int x, int y, int z) {
        int slot = slot(world, x, y, z);
        Section one = sections[slot];
        if (one != null && one.is(world, x, y, z)) {
            return one;
        }
        int second = second(world, x, y, z);
        Section other = sections[second];
        if (other != null && other.is(world, x, y, z)) {
            return other;
        }
        int place = worth(other) < worth(one) ? second : slot;
        if (worth(sections[place]) == WAITS) {
            flush();
        }
        return sections[place] = new Section(world, x, y, z);
    }

    /** One whose changes wait goes last, because all others that wait go with it. A look at a neighbour may bring many sections that nobody needs again. */
    private static int worth(Section section) {
        if (section == null) {
            return 0;
        }
        return section.waiting != null ? WAITS : section.fetched ? 2 : 1;
    }

    private static int revision(Section section) {
        return Live.region().sectionRevision(section.world, section.x, section.y, section.z);
    }

    int get(int world, int x, int y, int z) {
        if (behind && this != writing) {
            int state = writing.unsent(world, x, y, z);
            if (state != SharedSection.UNKNOWN) {
                return state;
            }
        }
        Section section = section(world, x >> 4, y >> 4, z >> 4);
        if (isCurrent(section)) {
            return section.get(Sections.index(x, y, z));
        }
        if (section.shared != null) {
            if (++section.looks > LOOKS_BEFORE_COPY) {
                fetch(section);
                return section.get(Sections.index(x, y, z));
            }
            int state = section.shared.state(Sections.index(x, y, z));
            if (state != SharedSection.UNKNOWN) {
                return state;
            }
        }
        int tick = Live.tick();
        if (section.lastAsked != tick) {
            section.lastAsked = tick;
            return overtaking(() -> Live.core().blockGet(world, x, y, z));
        }
        fetch(section);
        return section.get(Sections.index(x, y, z));
    }

    /**
     * For other threads: a block whose change the core may not know yet, or {@link SharedSection#UNKNOWN}. Who has been told by the server
     * thread that it is there has to find it. Everybody else may get the old one or the new one.
     */
    private int unsent(int world, int x, int y, int z) {
        Section section = sections[slot(world, x >> 4, y >> 4, z >> 4)];
        if (section == null || !section.is(world, x >> 4, y >> 4, z >> 4)) {
            section = sections[second(world, x >> 4, y >> 4, z >> 4)];
            if (section == null || !section.is(world, x >> 4, y >> 4, z >> 4)) {
                return SharedSection.UNKNOWN;
            }
        }
        int index = Sections.index(x, y, z);
        return has(section.waiting, index) || has(section.leaving, index) ? section.get(index) : SharedSection.UNKNOWN;
    }

    private static boolean has(long[] cells, int index) {
        return cells != null && (cells[index >> 6] >> index & 1) != 0;
    }

    /** Whether a change with physics does nothing but change the block, so that it may go the way of those without. */
    boolean isUnnoticed(WorldInfo world, int x, int y, int z, int state) {
        if (this != writing || !Notices.areAll() || Reactions.isWaiting() || Notices.acts(state)) {
            return false;
        }
        int old = seen(world, x, y, z);
        if (old == SharedSection.UNKNOWN || Notices.acts(old)) {
            return false;
        }
        Section section = section(world.w(), x >> 4, y >> 4, z >> 4);
        Section near = isCurrent(section) ? section : null; // where most of the neighbours are
        int index = Sections.index(x, y, z);
        int column = x & 15;
        int row = z & 15;
        int layer = y & 15;
        return ignores(near != null && column > 0 ? near.get(index - 1) : seen(world, x - 1, y, z))
                && ignores(near != null && column < 15 ? near.get(index + 1) : seen(world, x + 1, y, z))
                && ignores(near != null && row > 0 ? near.get(index - 16) : seen(world, x, y, z - 1))
                && ignores(near != null && row < 15 ? near.get(index + 16) : seen(world, x, y, z + 1))
                && ignores(near != null && layer > 0 ? near.get(index - 256) : seen(world, x, y - 1, z))
                && ignores(near != null && layer < 15 ? near.get(index + 256) : seen(world, x, y + 1, z));
    }

    private static boolean ignores(int state) {
        return state != SharedSection.UNKNOWN && !Notices.answers(state);
    }

    /** A block as it is now, or {@link SharedSection#UNKNOWN} when it does not pay to find out or its chunk is not loaded, which a look at a neighbour may not change. */
    private int seen(WorldInfo world, int x, int y, int z) {
        if (y < world.minY() || y >= world.maxY()) {
            return 0; // air, as for the core
        }
        Section section = section(world.w(), x >> 4, y >> 4, z >> 4);
        int index = Sections.index(x, y, z);
        if (isCurrent(section)) {
            return section.get(index);
        }
        if (section.shared != null) {
            int state = section.shared.state(index);
            if (state != SharedSection.UNKNOWN && ++section.looks > LOOKS_BEFORE_COPY) {
                fetch(section);
            }
            return state;
        }
        int tick = Live.tick();
        if (section.lastSeen != tick) {
            section.lastSeen = tick;
            section.looks = 0;
        }
        if (++section.looks <= (changed.isEmpty() ? LOOKS_BEFORE_FETCH : LOOKS_OF_ONE) || !overtaking(() -> LoadedChunks.has(section.world, section.x, section.z))) {
            return SharedSection.UNKNOWN;
        }
        fetch(section);
        return section.get(index);
    }

    /** The number of the biome at a block, or {@link SharedSection#UNKNOWN}. */
    int biome(int world, int x, int y, int z) {
        SharedSection shared = section(world, x >> 4, y >> 4, z >> 4).shared;
        return shared == null ? SharedSection.UNKNOWN : shared.biome(Sections.index(x, y, z));
    }

    /** Both kinds of light at a block, as in {@link gopher.gen.BlockView}, or {@link SharedSection#UNKNOWN}. */
    int light(int world, int x, int y, int z) {
        SharedSection shared = section(world, x >> 4, y >> 4, z >> 4).shared;
        return shared == null ? SharedSection.UNKNOWN : shared.light(Sections.index(x, y, z));
    }

    private static boolean isCurrent(Section section) {
        return section.waiting != null || section.fetched && section.revision == revision(section);
    }

    /** The counter is read first: what changes meanwhile makes the copy old, never wrongly new. */
    private static void fetch(Section section) {
        int revision = revision(section);
        char[] states = section.shared == null ? null : section.shared.states();
        if (states == null) {
            states = Sections.chars(overtaking(() -> Live.core().blockSection(section.world, section.x, section.y, section.z)));
        }
        section.single = states[0];
        section.states = states.length == 1 ? null : states;
        section.revision = revision;
        section.fetched = true;
        section.looks = 0;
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
            behind = true;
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
        behind = false;
    }

    private static void send(int world, List<Section> all) {
        List<Section> sections = new ArrayList<>(all.size());
        List<Cells> edits = new ArrayList<>(all.size());
        for (Section section : all) {
            int count = 0;
            for (long word : section.waiting) {
                count += Long.bitCount(word);
            }
            if (count <= FEW) {
                sendOneByOne(section, count);
                continue;
            }
            char[] states = section.states == null ? new char[] {section.single} : section.states;
            edits.add(CellSet.cells(section.x, section.y, section.z, section.waiting, states));
            sections.add(section);
            leaves(section);
        }
        if (sections.isEmpty()) {
            return;
        }
        int[] revisions;
        try {
            revisions = overtaking(() -> Live.core().blockEdit(world, edits));
        } finally {
            sections.forEach(section -> section.leaving = null);
        }
        for (int i = 0; i < revisions.length; i++) {
            arrived(sections.get(i), revisions[i], 1);
        }
    }

    private static void sendOneByOne(Section section, int count) {
        leaves(section);
        int revision = section.revision;
        try {
            for (int word = 0; word < section.leaving.length; word++) {
                for (long left = section.leaving[word]; left != 0; left &= left - 1) {
                    int index = word << 6 | Long.numberOfTrailingZeros(left);
                    int x = section.x << 4 | index & 15;
                    int y = section.y << 4 | index >> 8;
                    int z = section.z << 4 | index >> 4 & 15;
                    revision = overtaking(() -> Live.core().blockSet(section.world, x, y, z, section.get(index), false));
                }
            }
        } finally {
            section.leaving = null;
        }
        arrived(section, revision, count);
    }

    private static void leaves(Section section) {
        section.leaving = section.waiting;
        section.waiting = null;
        section.fetched = false;
    }

    /** The copy still is right when nothing but these changes has happened to the section. */
    private static void arrived(Section section, int revision, int changes) {
        if (section.waiting == null && !section.fetched) {
            section.fetched = revision == section.revision + changes;
            section.revision = revision;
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
