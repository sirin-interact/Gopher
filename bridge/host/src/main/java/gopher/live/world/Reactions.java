package gopher.live.world;

import gopher.gen.Cells;
import gopher.live.Live;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * Blocks that were changed without physics and whose neighbours should react after all. They go to the core together,
 * behind the changes themselves. Server thread only.
 */
public final class Reactions {
    private static final int SECTIONS = 1024;
    private static final int WORDS = SectionCache.VOLUME / Long.SIZE;
    private static Map<Place, Section> sections = new LinkedHashMap<>();
    private static Section latest;

    private record Place(int world, int x, int y, int z) {}

    private static final class Section {
        private final Place place;
        private final long[] settling = new long[WORDS];
        private final long[] answering = new long[WORDS];
        private final char[] olds = new char[SectionCache.VOLUME];

        Section(Place place) {
            this.place = place;
        }
    }

    private Reactions() {}

    private static Section section(int world, int x, int y, int z) {
        Section section = latest;
        if (section == null || section.place.y != y || section.place.x != x || section.place.z != z || section.place.world != world) {
            if (sections.size() >= SECTIONS) {
                SectionCache.flushAll();
                flush();
            }
            latest = section = sections.computeIfAbsent(new Place(world, x, y, z), Section::new);
        }
        return section;
    }

    /** The new block does what it does when it is placed. */
    public static void settle(HostWorld world, int x, int y, int z, int old) {
        Section section = section(world.id(), x >> 4, y >> 4, z >> 4);
        note(section, section.settling, SectionCache.index(x, y, z), old);
    }

    /** The blocks around it hear of the change. */
    public static void answer(HostWorld world, int x, int y, int z, int old) {
        Section section = section(world.id(), x >> 4, y >> 4, z >> 4);
        note(section, section.answering, SectionCache.index(x, y, z), old);
    }

    /** What was there first counts. */
    private static void note(Section section, long[] cells, int index, int old) {
        int word = index >> 6;
        if (((section.settling[word] | section.answering[word]) >> index & 1) == 0) {
            section.olds[index] = (char) old;
        }
        cells[word] |= 1L << index;
    }

    static boolean isWaiting() {
        return latest != null;
    }

    static void flush() {
        Map<Place, Section> all = sections;
        latest = null;
        sections = new LinkedHashMap<>();
        List<Section> group = new ArrayList<>();
        for (Section section : all.values()) {
            if (!group.isEmpty() && group.getFirst().place.world != section.place.world) {
                send(group);
                group.clear();
            }
            group.add(section);
        }
        send(group);
    }

    private static void send(List<Section> group) {
        List<Cells> both = new ArrayList<>();
        List<Cells> settling = new ArrayList<>();
        List<Cells> answering = new ArrayList<>();
        for (Section section : group) {
            if (Arrays.equals(section.settling, section.answering)) {
                add(both, section, section.settling);
            } else {
                add(settling, section, section.settling);
                add(answering, section, section.answering);
            }
        }
        send(group, both, true, true);
        send(group, settling, true, false);
        send(group, answering, false, true);
    }

    private static void add(List<Cells> to, Section section, long[] cells) {
        Cells found = CellSet.cells(section.place.x, section.place.y, section.place.z, cells, section.olds);
        if (found.states().length > 0) {
            to.add(found);
        }
    }

    private static void send(List<Section> group, List<Cells> cells, boolean placed, boolean neighbours) {
        if (!cells.isEmpty()) {
            Live.core().blockReact(group.getFirst().place.world, cells, placed, neighbours);
        }
    }
}
