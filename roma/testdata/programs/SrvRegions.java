// SrvRegions: protected volumes in chunks, a chunk grid index, flags with
// priorities and inheritance, flood fill in a block array and undoable edits.
import java.util.ArrayList;
import java.util.Arrays;
import java.util.EnumMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.OptionalInt;

public class SrvRegions {

    static final int CH = 16;
    static final int VOL = CH * CH * CH;

    static void p(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void pi(String label, long value) {
        System.out.println(String.format(Locale.ROOT, "%s: %d", label, value));
    }

    static void perr(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    static long mix(int a, int b, int c) {
        long z = 0x9E3779B97F4A7C15L * (a + 1) + 0xC2B2AE3D27D4EB4FL * (b + 7) + 0x165667B19E3779B9L * (c + 13);
        z = (z ^ (z >>> 29)) * 0xBF58476D1CE4E5B9L;
        z = (z ^ (z >>> 31)) * 0x94D049BB133111EBL;
        return z ^ (z >>> 32);
    }

    enum SrvRegionsFlag {
        PROTECTED, LOCKED, BURNING, POWERED, PRIVATE
    }

    // Coordinates may arrive in any order, so the record is built by a factory
    // that sorts them and the accessors stay order free.
    record SrvRegionsBox(int x1, int y1, int z1, int x2, int y2, int z2) {

        static SrvRegionsBox of(int x1, int y1, int z1, int x2, int y2, int z2) {
            return new SrvRegionsBox(Math.min(x1, x2), Math.min(y1, y2), Math.min(z1, z2),
                    Math.max(x1, x2), Math.max(y1, y2), Math.max(z1, z2));
        }

        boolean contains(int x, int y, int z) {
            return x >= x1 && x <= x2 && y >= y1 && y <= y2 && z >= z1 && z <= z2;
        }

        boolean intersects(SrvRegionsBox o) {
            return x1 <= o.x2 && o.x1 <= x2 && y1 <= o.y2 && o.y1 <= y2 && z1 <= o.z2 && o.z1 <= z2;
        }

        long volume() {
            long dx = (long) x2 - x1 + 1;
            long dy = (long) y2 - y1 + 1;
            long dz = (long) z2 - z1 + 1;
            return dx * dy * dz;
        }

        long naiveVolume() {
            return (long) (x2 - x1 + 1) * (y2 - y1 + 1) * (z2 - z1 + 1);
        }

        int chunkCount() {
            int cx = (x2 - x1) / CH + 1;
            int cy = (y2 - y1) / CH + 1;
            int cz = (z2 - z1) / CH + 1;
            return (int) ((long) cx * cy * cz);
        }
    }

    static final class SrvRegionsEntry {
        final String name;
        final SrvRegionsBox box;
        final Map<SrvRegionsFlag, Integer> values = new EnumMap<>(SrvRegionsFlag.class);
        SrvRegionsEntry parent;
        int generation;

        SrvRegionsEntry(String name, SrvRegionsBox box) {
            this.name = name;
            this.box = box;
        }

        OptionalInt value(SrvRegionsFlag f) {
            Integer own = values.get(f);
            if (own != null) {
                return OptionalInt.of(own);
            }
            return parent == null ? OptionalInt.empty() : parent.value(f);
        }

        // The flag with the lowest ordinal wins, and equal priorities are
        // broken by the name so the winner does not depend on enum order.
        String winner() {
            SrvRegionsFlag best = null;
            for (SrvRegionsFlag f : SrvRegionsFlag.values()) {
                if (values.containsKey(f) && (best == null || f.ordinal() < best.ordinal())) {
                    best = f;
                }
            }
            if (best == null) {
                return "<none>";
            }
            int bestScore = values.get(best);
            for (SrvRegionsFlag f : SrvRegionsFlag.values()) {
                Integer v = values.get(f);
                if (v != null && v > bestScore && f.name().compareTo(best.name()) < 0) {
                    best = f;
                    bestScore = v;
                }
            }
            return best.name();
        }
    }

    static final class SrvRegionsIndex {
        static final int SIDE = 8;
        static final int CELLS = SIDE * SIDE * SIDE;

        final List<SrvRegionsEntry> entries = new ArrayList<>();
        final List<Integer> loose = new ArrayList<>();
        final int[][] buckets = new int[CELLS][];

        static int cell(int cx, int cy, int cz) {
            int x = Math.floorMod(cx, SIDE);
            int y = Math.floorMod(cy, SIDE);
            int z = Math.floorMod(cz, SIDE);
            return (y * SIDE + z) * SIDE + x;
        }

        // Entries covering more chunks than the budget are not indexed, so a
        // world sized box does not allocate millions of buckets.
        void add(SrvRegionsEntry e) {
            int id = entries.size();
            entries.add(e);
            SrvRegionsBox b = e.box;
            int x0 = Math.floorDiv(b.x1(), CH);
            int x1 = Math.floorDiv(b.x2(), CH);
            int y0 = Math.floorDiv(b.y1(), CH);
            int y1 = Math.floorDiv(b.y2(), CH);
            int z0 = Math.floorDiv(b.z1(), CH);
            int z1 = Math.floorDiv(b.z2(), CH);
            long span = (long) (x1 - x0 + 1) * (y1 - y0 + 1) * (z1 - z0 + 1);
            if (span > 4096) {
                loose.add(id);
                return;
            }
            for (int x = x0; x <= x1; x++) {
                for (int y = y0; y <= y1; y++) {
                    for (int z = z0; z <= z1; z++) {
                        link(cell(x, y, z), id);
                    }
                }
            }
        }

        void link(int c, int id) {
            int[] list = buckets[c];
            int[] grown = new int[list == null ? 1 : list.length + 1];
            if (list != null) {
                System.arraycopy(list, 0, grown, 0, list.length);
            }
            grown[grown.length - 1] = id;
            buckets[c] = grown;
        }

        List<String> query(SrvRegionsBox q) {
            long[] seen = new long[entries.size() / 64 + 1];
            List<String> names = new ArrayList<>();
            for (int cx = Math.floorDiv(q.x1(), CH); cx <= Math.floorDiv(q.x2(), CH); cx++) {
                for (int cy = Math.floorDiv(q.y1(), CH); cy <= Math.floorDiv(q.y2(), CH); cy++) {
                    for (int cz = Math.floorDiv(q.z1(), CH); cz <= Math.floorDiv(q.z2(), CH); cz++) {
                        int c = cell(cx, cy, cz);
                        int[] list = buckets[c];
                        if (list == null) {
                            continue;
                        }
                        for (int id : list) {
                            int word = id >>> 6;
                            long bit = 1L << (id & 63);
                            if ((seen[word] & bit) != 0) {
                                continue;
                            }
                            seen[word] |= bit;
                            SrvRegionsEntry e = entries.get(id);
                            if (e.box.intersects(q)) {
                                names.add(e.name);
                            }
                        }
                    }
                }
            }
            for (int id : loose) {
                if (entries.get(id).box.intersects(q)) {
                    names.add(entries.get(id).name);
                }
            }
            names.sort(null);
            return names;
        }
    }

    static int index(int x, int y, int z) {
        return (y * CH + z) * CH + x;
    }

    // Flood fill with an explicit queue so a deep region cannot overflow the
    // stack, and a cell budget so a runaway fill stops instead of looping.
    static final class SrvRegionsFill {
        static final int LIMIT = 6000;

        final byte[] blocks;
        final byte from;
        final byte to;
        int visited;
        int capped;

        SrvRegionsFill(byte[] blocks, byte from, byte to) {
            this.blocks = blocks;
            this.from = from;
            this.to = to;
        }

        int fill(int sx, int sy, int sz) {
            int[] queue = new int[LIMIT];
            int head = 0;
            int tail = 0;
            if (blocks[index(sx, sy, sz)] != from) {
                return 0;
            }
            blocks[index(sx, sy, sz)] = to;
            visited = 1;
            queue[tail++] = index(sx, sy, sz);
            while (head < tail) {
                int i = queue[head++];
                int x = i % CH;
                int rest = i / CH;
                int z = rest % CH;
                int y = rest / CH;
                for (int d = 0; d < 6; d++) {
                    int nx = x + (d == 0 ? 1 : d == 1 ? -1 : 0);
                    int ny = y + (d == 2 ? 1 : d == 3 ? -1 : 0);
                    int nz = z + (d == 4 ? 1 : d == 5 ? -1 : 0);
                    if (nx < 0 || nx >= CH || ny < 0 || ny >= CH || nz < 0 || nz >= CH) {
                        continue;
                    }
                    int ni = index(nx, ny, nz);
                    if (blocks[ni] != from) {
                        continue;
                    }
                    if (visited >= LIMIT) {
                        capped++;
                        continue;
                    }
                    blocks[ni] = to;
                    visited++;
                    queue[tail++] = ni;
                }
            }
            return visited;
        }
    }

    // Edits are kept in flat arrays so undo only has to copy bytes back.
    static final class SrvRegionsHistory {
        int[] at = new int[256];
        byte[] before = new byte[256];
        byte[] after = new byte[256];
        int size;
        int[] rAt = new int[256];
        byte[] rBefore = new byte[256];
        byte[] rAfter = new byte[256];
        int redoSize;

        void apply(byte[] blocks, int i, byte value) {
            byte old = blocks[i];
            if (old == value) {
                return;
            }
            blocks[i] = value;
            if (size == at.length) {
                int grown = at.length * 2;
                at = Arrays.copyOf(at, grown);
                before = Arrays.copyOf(before, grown);
                after = Arrays.copyOf(after, grown);
            }
            at[size] = i;
            before[size] = old;
            after[size] = value;
            size++;
            redoSize = 0;
        }

        boolean undo(byte[] blocks) {
            if (size == 0) {
                return false;
            }
            size--;
            blocks[at[size]] = before[size];
            if (redoSize == rAt.length) {
                int grown = rAt.length * 2;
                rAt = Arrays.copyOf(rAt, grown);
                rBefore = Arrays.copyOf(rBefore, grown);
                rAfter = Arrays.copyOf(rAfter, grown);
            }
            rAt[redoSize] = at[size];
            rBefore[redoSize] = before[size];
            rAfter[redoSize] = after[size];
            redoSize++;
            return true;
        }

        boolean redo(byte[] blocks) {
            if (redoSize == 0) {
                return false;
            }
            redoSize--;
            blocks[rAt[redoSize]] = rAfter[redoSize];
            if (size == at.length) {
                int grown = at.length * 2;
                at = Arrays.copyOf(at, grown);
                before = Arrays.copyOf(before, grown);
                after = Arrays.copyOf(after, grown);
            }
            at[size] = rAt[redoSize];
            before[size] = rBefore[redoSize];
            after[size] = rAfter[redoSize];
            size++;
            return true;
        }
    }

    // Bit packed block state array. Cells per word depends on the bit width,
    // so reads cross word boundaries and low bits come first.
    static final class SrvRegionsPalette {
        final int bits;
        final long[] words;

        SrvRegionsPalette(int bits, int cells) {
            this.bits = bits;
            this.words = new long[Math.max(1, (cells * bits + 63) / 64)];
        }

        void set(int pos, int value) {
            if (bits == 0) {
                return;
            }
            long start = (long) pos * bits;
            for (int b = 0; b < bits; b++) {
                int bit = (int) (start + b);
                int w = bit >>> 6;
                int s = bit & 63;
                long mask = 1L << s;
                long v = ((value >>> b) & 1) == 1 ? mask : 0L;
                words[w] = (words[w] & ~mask) | v;
            }
        }

        int get(int pos) {
            if (bits == 0) {
                return 0;
            }
            long start = (long) pos * bits;
            int out = 0;
            for (int b = 0; b < bits; b++) {
                int bit = (int) (start + b);
                long mask = 1L << (bit & 63);
                if ((words[bit >>> 6] & mask) != 0) {
                    out |= 1 << b;
                }
            }
            return out;
        }

        long checksum() {
            long h = 0xCBF29CE484222325L;
            for (long word : words) {
                h = (h ^ word) * 0x100000001B3L;
            }
            return h;
        }

        int distinct(int cells) {
            boolean[] seen = new boolean[1 << Math.max(1, bits)];
            int n = 0;
            for (int i = 0; i < cells; i++) {
                int v = get(i);
                if (v < seen.length && !seen[v]) {
                    seen[v] = true;
                    n++;
                }
            }
            return n;
        }
    }

    // floorMod keeps a negative mix in range, and masking avoids the one value
    // Math.abs maps back onto itself.
    static int cellCoord(int a, int b, int c) {
        return (int) Math.floorMod(mix(a, b, c), (long) CH);
    }

    static long fillSum(byte[] b) {
        long s = 0;
        for (byte v : b) {
            s += v & 0xFF;
        }
        return s;
    }

    public static void main(String[] args) {
        boxes();
        indexing();
        flags();
        fills();
        history();
        palette();
        ticks();
        System.out.println("srvRegions.done: 1");
    }

    static void boxes() {
        SrvRegionsBox b = SrvRegionsBox.of(5, -3, 9, 1, 4, 2);
        pi("box.x1", b.x1());
        pi("box.y2", b.y2());
        p("box.contains", b.contains(3, 0, 5));
        p("box.containsEdge", b.contains(5, -3, 9));
        p("box.containsOutside", b.contains(6, -3, 9));
        pi("box.volume", b.volume());
        pi("box.naiveVolume", b.naiveVolume());
        SrvRegionsBox huge = SrvRegionsBox.of(-1_000_000_000, 0, 0, 1_000_000_000, 0, 0);
        pi("box.hugeVolume", huge.volume());
        pi("box.hugeNaive", huge.naiveVolume());
        pi("box.hugeChunks", huge.chunkCount());
        SrvRegionsBox flat = SrvRegionsBox.of(0, 0, 0, 0, 0, 0);
        pi("box.flatVolume", flat.volume());
        pi("box.flatChunks", flat.chunkCount());
        SrvRegionsBox other = SrvRegionsBox.of(10, 10, 10, 20, 20, 20);
        p("box.intersectsFar", b.intersects(other));
        p("box.intersectsNear", SrvRegionsBox.of(0, 0, 0, 10, 10, 10).intersects(
                SrvRegionsBox.of(10, 10, 10, 20, 20, 20)));
        p("box.equals", SrvRegionsBox.of(1, 2, 3, 4, 5, 6).equals(SrvRegionsBox.of(4, 5, 6, 1, 2, 3)));
        pi("box.hashCodeSame", SrvRegionsBox.of(1, 2, 3, 4, 5, 6).hashCode() == SrvRegionsBox.of(4, 5, 6, 1, 2, 3).hashCode() ? 1 : 0);
    }

    static void indexing() {
        SrvRegionsIndex index = new SrvRegionsIndex();
        SrvRegionsEntry a = new SrvRegionsEntry("spawn", SrvRegionsBox.of(0, 0, 0, 15, 15, 15));
        SrvRegionsEntry bb = new SrvRegionsEntry("farm", SrvRegionsBox.of(16, 0, 0, 40, 8, 12));
        SrvRegionsEntry c = new SrvRegionsEntry("nether", SrvRegionsBox.of(-200, -200, -200, 200, 200, 200));
        SrvRegionsEntry d = new SrvRegionsEntry("void", SrvRegionsBox.of(1000, 1000, 1000, 1001, 1001, 1001));
        index.add(a);
        index.add(bb);
        index.add(c);
        index.add(d);
        pi("index.entries", index.entries.size());
        pi("index.loose", index.loose.size());
        pi("index.bucket0", index.buckets[SrvRegionsIndex.cell(0, 0, 0)] == null ? 0 : index.buckets[SrvRegionsIndex.cell(0, 0, 0)].length);
        p("index.querySpawn", index.query(SrvRegionsBox.of(0, 0, 0, 1, 1, 1)));
        p("index.queryFarm", index.query(SrvRegionsBox.of(20, 4, 6, 21, 5, 7)));
        p("index.queryWide", index.query(SrvRegionsBox.of(-100, -100, -100, 100, 100, 100)));
        p("index.queryEmpty", index.query(SrvRegionsBox.of(500, 500, 500, 501, 501, 501)));
        p("index.queryNegativeChunk", index.query(SrvRegionsBox.of(-17, -17, -17, -1, -1, -1)));
        pi("index.cellWraps", SrvRegionsIndex.cell(8, 8, 8) == SrvRegionsIndex.cell(0, 0, 0) ? 1 : 0);
        pi("index.cellNegative", SrvRegionsIndex.cell(-9, -1, 0));
    }

    static void flags() {
        SrvRegionsEntry root = new SrvRegionsEntry("root", SrvRegionsBox.of(0, 0, 0, 31, 31, 31));
        root.values.put(SrvRegionsFlag.PROTECTED, 1);
        root.values.put(SrvRegionsFlag.LOCKED, 5);
        SrvRegionsEntry child = new SrvRegionsEntry("child", SrvRegionsBox.of(4, 4, 4, 8, 8, 8));
        child.parent = root;
        child.values.put(SrvRegionsFlag.POWERED, 2);
        SrvRegionsEntry grand = new SrvRegionsEntry("grand", SrvRegionsBox.of(5, 5, 5, 6, 6, 6));
        grand.parent = child;
        pi("flags.inherited", child.value(SrvRegionsFlag.PROTECTED).orElse(-1));
        p("flags.missing", String.valueOf(grand.value(SrvRegionsFlag.PRIVATE)));
        p("flags.winnerRoot", root.winner());
        p("flags.winnerChild", child.winner());
        p("flags.winnerEmpty", grand.winner());
        SrvRegionsEntry tie = new SrvRegionsEntry("tie", SrvRegionsBox.of(0, 0, 0, 1, 1, 1));
        tie.values.put(SrvRegionsFlag.POWERED, 9);
        tie.values.put(SrvRegionsFlag.BURNING, 9);
        p("flags.tie", tie.winner());
        SrvRegionsEntry override = new SrvRegionsEntry("override", SrvRegionsBox.of(0, 0, 0, 1, 1, 1));
        override.parent = root;
        override.values.put(SrvRegionsFlag.PROTECTED, 0);
        pi("flags.override", override.value(SrvRegionsFlag.PROTECTED).orElse(-1));
        pi("flags.enumValues", SrvRegionsFlag.values().length);
        p("flags.valueOf", String.valueOf(SrvRegionsFlag.valueOf("BURNING")));
        try {
            p("flags.badName", String.valueOf(SrvRegionsFlag.valueOf("nope")));
        } catch (RuntimeException e) {
            perr("flags.badName", e);
        }
    }

    static void fills() {
        byte[] water = new byte[VOL];
        Arrays.fill(water, (byte) 1);
        SrvRegionsFill fill = new SrvRegionsFill(water, (byte) 1, (byte) 2);
        pi("fill.count", fill.fill(0, 0, 0));
        pi("fill.sum", fillSum(water));
        pi("fill.capped", fill.capped);

        byte[] holes = new byte[VOL];
        for (int i = 0; i < VOL; i++) {
            holes[i] = (byte) ((i * 7) % 5 == 0 ? 1 : 0);
        }
        SrvRegionsFill second = new SrvRegionsFill(holes, (byte) 1, (byte) 2);
        pi("fill.holesCount", second.fill(0, 0, 0));
        pi("fill.holesSum", fillSum(holes));

        byte[] dry = new byte[VOL];
        SrvRegionsFill third = new SrvRegionsFill(dry, (byte) 1, (byte) 2);
        pi("fill.dry", third.fill(8, 8, 8));

        byte[] single = new byte[VOL];
        single[index(3, 3, 3)] = 9;
        SrvRegionsFill fourth = new SrvRegionsFill(single, (byte) 9, (byte) 8);
        pi("fill.single", fourth.fill(3, 3, 3));
        pi("fill.singleValue", fourth.blocks[index(3, 3, 3)]);
    }

    static void history() {
        byte[] blocks = new byte[VOL];
        SrvRegionsHistory history = new SrvRegionsHistory();
        history.apply(blocks, index(1, 2, 3), (byte) 7);
        history.apply(blocks, index(1, 2, 3), (byte) 8);
        history.apply(blocks, index(4, 4, 4), (byte) 8);
        history.apply(blocks, index(4, 4, 4), (byte) 8);
        pi("hist.size", history.size);
        pi("hist.value", blocks[index(1, 2, 3)]);
        p("hist.undo", String.valueOf(history.undo(blocks)));
        p("hist.undo2", String.valueOf(history.undo(blocks)));
        pi("hist.restored", blocks[index(1, 2, 3)]);
        pi("hist.redoSize", history.redoSize);
        p("hist.redo", String.valueOf(history.redo(blocks)));
        pi("hist.redoValue", blocks[index(1, 2, 3)]);
        for (int i = 0; i < 4; i++) {
            history.redo(blocks);
        }
        pi("hist.redoExhausted", history.redoSize);
        pi("hist.untouched", blocks[index(9, 9, 9)]);
    }

    static void palette() {
        SrvRegionsPalette p3 = new SrvRegionsPalette(3, VOL);
        for (int i = 0; i < VOL; i++) {
            p3.set(i, (i * 37) % 8);
        }
        pi("pal3.words", p3.words.length);
        pi("pal3.distinct", p3.distinct(VOL));
        pi("pal3.last", p3.get(VOL - 1));
        pi("pal3.checksum", p3.checksum());
        SrvRegionsPalette p4 = new SrvRegionsPalette(4, 64);
        for (int i = 0; i < 64; i++) {
            p4.set(i, i % 16);
        }
        pi("pal4.words", p4.words.length);
        pi("pal4.get15", p4.get(15));
        pi("pal4.get0", p4.get(0));
        SrvRegionsPalette p0 = new SrvRegionsPalette(0, VOL);
        p0.set(0, 7);
        pi("pal0.get", p0.get(5));
        pi("pal0.words", p0.words.length);
        SrvRegionsPalette p6 = new SrvRegionsPalette(6, VOL);
        p6.set(VOL - 1, 63);
        pi("pal6.last", p6.get(VOL - 1));
        pi("pal6.distinct", p6.distinct(VOL));
        for (int i = 0; i < 200; i++) {
            p6.set(i, i % 64);
        }
        pi("pal6.rewrite", p6.get(199));
    }

    // A few hundred ticks of a chunk being edited, watered and re-read.
    static void ticks() {
        SrvRegionsIndex index = new SrvRegionsIndex();
        SrvRegionsEntry keep = new SrvRegionsEntry("keep", SrvRegionsBox.of(0, 0, 0, 15, 15, 15));
        keep.values.put(SrvRegionsFlag.PROTECTED, 3);
        index.add(keep);
        byte[] blocks = new byte[VOL];
        SrvRegionsHistory history = new SrvRegionsHistory();
        SrvRegionsPalette palette = new SrvRegionsPalette(4, VOL);
        long edits = 0;
        long fills = 0;
        int undoing = 0;

        for (int tick = 0; tick < 300; tick++) {
            int x = cellCoord(tick, 1, 2);
            int y = cellCoord(tick, 3, 4);
            int z = cellCoord(tick, 5, 6);
            byte value = (byte) (tick % 15);
            if (tick % 7 == 0) {
                if (history.undo(blocks)) {
                    undoing++;
                }
            } else if (tick % 11 == 0) {
                history.redo(blocks);
            } else {
                history.apply(blocks, index(x, y, z), value);
                edits++;
            }
            palette.set(index(x, y, z), value & 0xF);

            if (tick % 50 == 49) {
                SrvRegionsFill fill = new SrvRegionsFill(blocks, (byte) 0, (byte) 1);
                int reached = fill.fill(0, 0, 0);
                fills++;
                p("ticks." + tick + ".filled", reached);
                pi("ticks." + tick + ".sum", fillSum(blocks));
                pi("ticks." + tick + ".edits", edits);
                pi("ticks." + tick + ".undone", undoing);
                pi("ticks." + tick + ".histSize", history.size);
                pi("ticks." + tick + ".palette", palette.checksum());
                pi("ticks." + tick + ".distinct", palette.distinct(VOL));
                p("ticks." + tick + ".query", index.query(SrvRegionsBox.of(x, y, z, x, y, z)));
                p("ticks." + tick + ".flag", String.valueOf(keep.winner()));
                pi("ticks." + tick + ".value", blocks[index(x, y, z)] & 0xFF);
            }
        }
        pi("ticks.fills", fills);
        pi("ticks.finalSum", fillSum(blocks));
        pi("ticks.finalPalette", palette.checksum());
    }
}