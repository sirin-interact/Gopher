// SrvInventory: item stacks with metadata, merging and splitting, moving
// between inventories, recipes and a binary encoding of stacks.
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Optional;
import java.util.OptionalInt;

public class SrvInventory {

    static final int SLOTS = 36;

    static void p(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void pi(String label, long value) {
        System.out.println(String.format(Locale.ROOT, "%s: %d", label, value));
    }

    static void perr(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    // A stack is compared by id, count and metadata only, so the record gives
    // the equality the inventories rely on.
    record SrvInventoryStack(String id, int count, int meta) {}

    record SrvInventoryShaped(List<String> rows, Map<String, String> keys, String out) {}

    record SrvInventoryShapeless(List<String> in, String out) {}

    // Fixed seed generator so every machine sees the same items.
    static final class SrvInventoryRng {
        long state;

        SrvInventoryRng(long seed) {
            state = seed;
        }

        int next(int bound) {
            state ^= state << 13;
            state ^= state >>> 7;
            state ^= state << 17;
            int v = (int) (state >>> 33);
            int b = bound <= 0 ? 1 : bound;
            return (v < 0 ? -v : v) % b;
        }
    }

    static final class SrvInventoryChest {
        final String name;
        final SrvInventoryStack[] slots = new SrvInventoryStack[SLOTS];

        SrvInventoryChest(String name) {
            this.name = name;
        }

        int used() {
            int n = 0;
            for (SrvInventoryStack s : slots) {
                if (s != null) {
                    n++;
                }
            }
            return n;
        }

        long mass(int max) {
            long m = 0;
            for (SrvInventoryStack s : slots) {
                if (s != null) {
                    m += (long) s.count() * (1 + s.meta());
                }
            }
            return m;
        }

        // Merges into a matching slot first and only then into a free slot, so
        // the leftover is the part that does not fit.
        int add(SrvInventoryStack s, int max) {
            if (s == null || s.count() <= 0) {
                return s == null ? 0 : s.count();
            }
            int left = s.count();
            for (int i = 0; i < SLOTS && left > 0; i++) {
                SrvInventoryStack cur = slots[i];
                if (cur == null) {
                    continue;
                }
                if (!cur.id().equals(s.id()) || cur.meta() != s.meta()) {
                    continue;
                }
                int room = max - cur.count();
                if (room <= 0) {
                    continue;
                }
                int moved = Math.min(room, left);
                slots[i] = new SrvInventoryStack(cur.id(), cur.count() + moved, cur.meta());
                left -= moved;
            }
            for (int i = 0; i < SLOTS && left > 0; i++) {
                if (slots[i] == null) {
                    int moved = Math.min(max, left);
                    slots[i] = new SrvInventoryStack(s.id(), moved, s.meta());
                    left -= moved;
                }
            }
            return left;
        }

        SrvInventoryStack take(String id, int n) {
            for (int i = 0; i < SLOTS; i++) {
                SrvInventoryStack cur = slots[i];
                if (cur == null || !cur.id().equals(id) || cur.count() < n) {
                    continue;
                }
                slots[i] = cur.count() == n ? null : new SrvInventoryStack(cur.id(), cur.count() - n, cur.meta());
                return new SrvInventoryStack(id, n, cur.meta());
            }
            return null;
        }

        List<SrvInventoryStack> snapshot() {
            List<SrvInventoryStack> out = new ArrayList<>();
            for (SrvInventoryStack s : slots) {
                if (s != null) {
                    out.add(s);
                }
            }
            out.sort((a, b) -> {
                int c = a.id().compareTo(b.id());
                if (c != 0) {
                    return c;
                }
                c = Integer.compare(a.meta(), b.meta());
                return c != 0 ? c : Integer.compare(a.count(), b.count());
            });
            return out;
        }

        void dump(String prefix) {
            for (SrvInventoryStack s : snapshot()) {
                System.out.println(prefix + "." + s.id() + ":" + s.meta() + " x" + s.count());
            }
        }
    }

    // Merges two stacks into {merged, left}. The arithmetic is done in long
    // because two counts of Integer.MAX_VALUE would wrap as ints.
    static Object[] mergeTwo(SrvInventoryStack a, SrvInventoryStack b, int max) {
        if (a == null) {
            return new Object[] {b, null};
        }
        if (b == null) {
            return new Object[] {a, null};
        }
        long sum = (long) a.count() + (long) b.count();
        long cap = max;
        long merged = Math.min(sum, cap);
        long left = sum - merged;
        int meta = a.meta();
        SrvInventoryStack head = new SrvInventoryStack(a.id(), (int) merged, meta);
        SrvInventoryStack tail = left > 0 ? new SrvInventoryStack(a.id(), (int) left, meta) : null;
        return new Object[] {head, tail};
    }

    static List<SrvInventoryStack> split(SrvInventoryStack s, int[] parts) {
        List<SrvInventoryStack> out = new ArrayList<>();
        if (s == null) {
            return out;
        }
        long left = s.count();
        for (int i = 0; i < parts.length; i++) {
            if (left <= 0) {
                out.add(new SrvInventoryStack(s.id(), 0, s.meta()));
                continue;
            }
            int want = Math.max(0, parts[i]);
            int give = (int) Math.min(left, want);
            out.add(new SrvInventoryStack(s.id(), give, s.meta()));
            left -= give;
        }
        if (left > 0) {
            out.add(new SrvInventoryStack(s.id(), (int) left, s.meta()));
        }
        return out;
    }

    static final class SrvInventoryGrid {
        final String[] cells = new String[9];

        void set(int x, int y, String id) {
            if (x < 0 || x > 2 || y < 0 || y > 2) {
                throw new IllegalArgumentException("bad grid cell " + x + "," + y);
            }
            cells[y * 3 + x] = id;
        }

        int filled() {
            int n = 0;
            for (String s : cells) {
                if (s != null) {
                    n++;
                }
            }
            return n;
        }

        List<String> filledIds() {
            List<String> ids = new ArrayList<>();
            for (String s : cells) {
                if (s != null) {
                    ids.add(s);
                }
            }
            ids.sort(null);
            return ids;
        }
    }

    static OptionalInt matchShaped(SrvInventoryShaped r, SrvInventoryGrid g) {
        int rows = r.rows().size();
        int cols = 0;
        for (String row : r.rows()) {
            cols = Math.max(cols, row.length());
        }
        for (int oy = 0; oy <= 3 - rows; oy++) {
            for (int ox = 0; ox <= 3 - cols; ox++) {
                if (fits(r, g, ox, oy, rows, cols)) {
                    return OptionalInt.of(oy * 3 + ox);
                }
            }
        }
        return OptionalInt.empty();
    }

    static boolean fits(SrvInventoryShaped r, SrvInventoryGrid g, int ox, int oy, int rows, int cols) {
        for (int y = 0; y < 3; y++) {
            for (int x = 0; x < 3; x++) {
                String want = null;
                int ry = y - oy;
                int rx = x - ox;
                if (ry >= 0 && ry < rows && rx >= 0 && rx < cols) {
                    String row = r.rows().get(ry);
                    if (rx < row.length()) {
                        char c = row.charAt(rx);
                        String key = c == ' ' ? null : r.keys().get(String.valueOf(c));
                        want = key;
                    }
                }
                String have = g.cells[y * 3 + x];
                if (want == null ? have != null : !want.equals(have)) {
                    return false;
                }
            }
        }
        return true;
    }

    static Optional<String> matchShapeless(SrvInventoryShapeless r, SrvInventoryGrid g) {
        if (r.in().size() > g.filled()) {
            return Optional.empty();
        }
        String[] need = r.in().toArray(new String[0]);
        List<String> have = g.filledIds();
        if (matches(need, 0, have, 0)) {
            return Optional.of(r.out());
        }
        return Optional.empty();
    }

    static boolean matches(String[] need, int at, List<String> have, int hi) {
        if (at == need.length) {
            return true;
        }
        for (int i = hi; i < have.size(); i++) {
            if (need[at].equals(have.get(i))) {
                String[] rest = have.toArray(new String[0]);
                String[] shrunk = new String[rest.length - 1];
                int k = 0;
                for (int j = 0; j < rest.length; j++) {
                    if (j == i) {
                        continue;
                    }
                    shrunk[k++] = rest[j];
                }
                List<String> smaller = Arrays.asList(shrunk);
                if (matches(need, at + 1, smaller, 0)) {
                    return true;
                }
            }
        }
        return false;
    }

    static int writeVarInt(DataOutputStream out, int v) throws IOException {
        int bytes = 0;
        int zig = (v << 1) ^ (v >> 31);
        while (true) {
            if ((zig & ~0x7F) == 0) {
                out.writeByte(zig);
                bytes++;
                return bytes;
            }
            out.writeByte((zig & 0x7F) | 0x80);
            zig >>>= 7;
            bytes++;
        }
    }

    static int readVarInt(DataInputStream in) throws IOException {
        int result = 0;
        for (int shift = 0; shift <= 28; shift += 7) {
            int b = in.readUnsignedByte();
            result |= (b & 0x7F) << shift;
            if ((b & 0x80) == 0) {
                return (result >>> 1) ^ -(result & 1);
            }
        }
        throw new IOException("varInt does not fit in 32 bits");
    }

    static byte[] encode(List<SrvInventoryStack> stacks) throws IOException {
        ByteArrayOutputStream buf = new ByteArrayOutputStream();
        DataOutputStream out = new DataOutputStream(buf);
        out.writeByte(stacks.size());
        for (SrvInventoryStack s : stacks) {
            byte[] id = s.id().getBytes(StandardCharsets.US_ASCII);
            out.writeShort(id.length);
            out.write(id);
            writeVarInt(out, s.count());
            out.writeShort(s.meta());
        }
        out.flush();
        return buf.toByteArray();
    }

    static List<SrvInventoryStack> decode(byte[] bytes) throws IOException {
        DataInputStream in = new DataInputStream(new ByteArrayInputStream(bytes));
        int n = in.readUnsignedByte();
        List<SrvInventoryStack> out = new ArrayList<>();
        for (int i = 0; i < n; i++) {
            int len = in.readUnsignedShort();
            byte[] id = new byte[len];
            in.readFully(id);
            int count = readVarInt(in);
            int meta = in.readShort();
            out.add(new SrvInventoryStack(new String(id, StandardCharsets.US_ASCII), count, meta));
        }
        return out;
    }

    public static void main(String[] args) {
        merging();
        splitting();
        moving();
        recipes();
        encoding();
        ticks();
        System.out.println("srvInventory.done: 1");
    }

    static void merging() {
        SrvInventoryStack a = new SrvInventoryStack("iron.ingot", 5, 0);
        SrvInventoryStack b = new SrvInventoryStack("iron.ingot", 59, 0);
        Object[] res = mergeTwo(a, b, 64);
        pi("merge.count", ((SrvInventoryStack) res[0]).count());
        p("merge.left", String.valueOf(res[1]));
        p("merge.naiveInt", (int) 5 + (int) 0 + (64 - 9));
        pi("merge.overflowNaive", Integer.MAX_VALUE + Integer.MAX_VALUE);
        Object[] big = mergeTwo(new SrvInventoryStack("iron.ingot", Integer.MAX_VALUE, 0),
                new SrvInventoryStack("iron.ingot", Integer.MAX_VALUE, 0), Integer.MAX_VALUE);
        pi("merge.maxCount", ((SrvInventoryStack) big[0]).count());
        pi("merge.maxLeft", ((SrvInventoryStack) big[1]).count());
        Object[] meta = mergeTwo(new SrvInventoryStack("wool", 10, 3), new SrvInventoryStack("wool", 10, 4), 64);
        p("merge.otherMeta", String.valueOf(meta[0]) + " " + meta[1]);
        Object[] empty = mergeTwo(new SrvInventoryStack("wool", 0, 1), new SrvInventoryStack("wool", 0, 1), 64);
        p("merge.zero", String.valueOf(empty[0]) + " " + empty[1]);
        Object[] none = mergeTwo(null, null, 64);
        p("merge.bothNull", String.valueOf(none[0]) + " " + none[1]);
        Object[] capped = mergeTwo(new SrvInventoryStack("stone", 40, 0), new SrvInventoryStack("stone", 40, 0), 64);
        p("merge.capped", String.valueOf(capped[0]) + " " + capped[1]);
    }

    static void splitting() {
        SrvInventoryStack s = new SrvInventoryStack("oak.log", 17, 2);
        for (SrvInventoryStack part : split(s, new int[] {5, 5, 5, 5})) {
            p("split.part." + part.count(), part);
        }
        for (SrvInventoryStack part : split(s, new int[] {-3, 0, 100})) {
            p("split.neg." + part.count(), part);
        }
        for (SrvInventoryStack part : split(new SrvInventoryStack("oak.log", 4, 0), new int[0])) {
            p("split.none", part);
        }
        p("split.null", split(null, new int[] {2}));
        pi("split.sum", split(s, new int[] {3, 3, 3}).stream().mapToInt(SrvInventoryStack::count).sum());
    }

    static void moving() {
        SrvInventoryChest from = new SrvInventoryChest("from");
        SrvInventoryChest to = new SrvInventoryChest("to");
        int leftover = 0;
        for (int i = 0; i < 40; i++) {
            int added = to.add(new SrvInventoryStack("iron.ingot", 24, 0), 64);
            if (i < 3) {
                pi("move.firstAdd", added);
            }
            leftover += added;
            from.add(new SrvInventoryStack("iron.ingot", 8, 0), 64);
        }
        pi("move.slots", to.used());
        pi("move.leftover", leftover);
        to.dump("move.inv");
        from.dump("move.src");
        SrvInventoryStack taken = to.take("iron.ingot", 64);
        p("move.take", taken);
        p("move.takeMissing", String.valueOf(to.take("diamond", 1)));
        to.take("iron.ingot", 1);
        to.dump("move.afterTake");
        pi("move.mass", to.mass(64));
        pi("move.massMeta", new SrvInventoryChest("m").add(new SrvInventoryStack("wool", 10, 7), 64) == 0 ? 77 : 0);
    }

    static void recipes() {
        Map<String, String> keys = new LinkedHashMap<>();
        keys.put("I", "iron.ingot");
        keys.put("S", "stick");
        SrvInventoryShaped pick = new SrvInventoryShaped(List.of("ISI", " I ", " I "), keys, "iron.pickaxe");
        SrvInventoryShaped sword = new SrvInventoryShaped(List.of("I", "I", "S"), keys, "iron.sword");

        SrvInventoryGrid g = new SrvInventoryGrid();
        g.set(0, 0, "iron.ingot");
        g.set(2, 0, "iron.ingot");
        g.set(1, 1, "iron.ingot");
        g.set(1, 2, "iron.ingot");
        g.set(1, 0, "stick");
        OptionalInt hit = matchShaped(pick, g);
        p("recipe.shaped.present", hit.isPresent());
        pi("recipe.shaped.offset", hit.isPresent() ? hit.getAsInt() : -1);
        p("recipe.shaped.sword", String.valueOf(matchShaped(sword, g)));

        SrvInventoryGrid partial = new SrvInventoryGrid();
        partial.set(0, 2, "iron.ingot");
        partial.set(1, 2, "iron.ingot");
        p("recipe.shaped.partial", String.valueOf(matchShaped(pick, partial)));

        SrvInventoryGrid emptyGrid = new SrvInventoryGrid();
        p("recipe.shaped.empty", String.valueOf(matchShaped(pick, emptyGrid)));
        pi("recipe.shaped.filled", g.filled());
        p("recipe.shaped.ids", g.filledIds());

        SrvInventoryShapeless torches = new SrvInventoryShapeless(List.of("coal", "stick"), "torch");
        SrvInventoryShapeless extra = new SrvInventoryShapeless(List.of("coal", "stick", "iron.ingot"), "bundle");
        SrvInventoryGrid mat = new SrvInventoryGrid();
        mat.set(0, 0, "coal");
        mat.set(2, 1, "stick");
        p("recipe.shapeless.hit", matchShapeless(torches, mat).orElse("<none>"));
        p("recipe.shapeless.miss", matchShapeless(extra, mat).orElse("<none>"));
        p("recipe.shapeless.empty", matchShapeless(torches, new SrvInventoryGrid()).orElse("<none>"));
        SrvInventoryGrid dup = new SrvInventoryGrid();
        dup.set(0, 0, "coal");
        dup.set(1, 0, "coal");
        dup.set(0, 1, "stick");
        dup.set(2, 2, "stick");
        p("recipe.shapeless.dups", matchShapeless(torches, dup).orElse("<none>"));

        try {
            SrvInventoryGrid bad = new SrvInventoryGrid();
            bad.set(3, 0, "coal");
            p("recipe.grid.bad", "no exception");
        } catch (RuntimeException e) {
            perr("recipe.grid.bad", e);
        }
    }

    static void encoding() {
        List<SrvInventoryStack> stacks = List.of(
                new SrvInventoryStack("iron.ingot", 0, 0),
                new SrvInventoryStack("iron.ingot", 64, 32767),
                new SrvInventoryStack("oak.log", Integer.MAX_VALUE, Integer.MIN_VALUE),
                new SrvInventoryStack("tiny", -1, -2));
        try {
            byte[] bytes = encode(stacks);
            List<SrvInventoryStack> back = decode(bytes);
            pi("codec.bytes", bytes.length);
            pi("codec.same", back.equals(stacks) ? 1 : 0);
            for (SrvInventoryStack s : back) {
                p("codec.read." + s.id(), s);
            }
            byte[] truncated = Arrays.copyOf(bytes, bytes.length - 3);
            p("codec.truncated", String.valueOf(decode(truncated)));
        } catch (IOException e) {
            perr("codec.truncated", e);
        }
        try {
            byte[] empty = encode(List.of());
            pi("codec.emptyLen", empty.length);
            pi("codec.emptyBack", decode(empty).size());
        } catch (IOException e) {
            perr("codec.empty", e);
        }
        try {
            ByteArrayOutputStream buf = new ByteArrayOutputStream();
            DataOutputStream out = new DataOutputStream(buf);
            pi("codec.varIntMax", writeVarInt(out, Integer.MAX_VALUE));
            pi("codec.varIntMin", writeVarInt(out, Integer.MIN_VALUE));
            pi("codec.varIntNeg", writeVarInt(out, -12345));
            DataInputStream in = new DataInputStream(new ByteArrayInputStream(buf.toByteArray()));
            pi("codec.varIntMax2", readVarInt(in));
            pi("codec.varIntMin2", readVarInt(in));
            pi("codec.varIntNeg2", readVarInt(in));
        } catch (IOException e) {
            perr("codec.varInt", e);
        }
        try {
            ByteArrayOutputStream buf = new ByteArrayOutputStream();
            for (int i = 0; i < 6; i++) {
                buf.write(0xFF);
            }
            DataInputStream in = new DataInputStream(new ByteArrayInputStream(buf.toByteArray()));
            pi("codec.varIntBad", readVarInt(in));
        } catch (IOException e) {
            perr("codec.varIntBad", e);
        }
        try {
            DataInputStream in = new DataInputStream(new ByteArrayInputStream(new byte[] {2, 1}));
            pi("codec.eof", in.readUnsignedByte() + (int) readVarInt(in));
        } catch (IOException e) {
            perr("codec.eof", e);
        }
    }

    // A few hundred ticks of a collector filling a chest, crafting what it can
    // and encoding the result, so the state is printed at many points.
    static void ticks() {
        SrvInventoryRng rng = new SrvInventoryRng(0x5EEDL);
        String[] kinds = {"iron.ingot", "oak.log", "coal", "stick", "wool"};
        SrvInventoryChest chest = new SrvInventoryChest("chest");
        Map<String, Integer> produced = new LinkedHashMap<>();
        long dropped = 0;
        int crafts = 0;
        int encoded = 0;

        Map<String, String> keys = new LinkedHashMap<>();
        keys.put("I", "iron.ingot");
        keys.put("S", "stick");
        keys.put("C", "coal");
        SrvInventoryShaped tool = new SrvInventoryShaped(List.of("ICI", " S "), keys, "iron.tool");
        SrvInventoryShapeless torch = new SrvInventoryShapeless(List.of("coal", "stick"), "torch");

        for (int tick = 0; tick < 240; tick++) {
            String kind = kinds[rng.next(kinds.length)];
            int meta = kind.equals("wool") ? rng.next(16) : 0;
            int count = 1 + rng.next(30);
            int leftover = chest.add(new SrvInventoryStack(kind, count, meta), 64);
            dropped += leftover;

            if (tick % 40 == 39) {
                SrvInventoryGrid grid = new SrvInventoryGrid();
                grid.set(0, 0, "iron.ingot");
                grid.set(2, 0, "iron.ingot");
                grid.set(1, 0, "coal");
                grid.set(1, 1, "stick");
                OptionalInt shaped = matchShaped(tool, grid);
                SrvInventoryGrid craft = new SrvInventoryGrid();
                craft.set(0, 1, "coal");
                craft.set(2, 2, "stick");
                Optional<String> shapeless = matchShapeless(torch, craft);
                if (shaped.isPresent()) {
                    crafts++;
                    produced.merge("iron.tool", 1, Integer::sum);
                    chest.take("iron.ingot", 2);
                    chest.take("coal", 1);
                    chest.take("stick", 1);
                }
                if (shapeless.isPresent() && tick % 80 == 79) {
                    crafts++;
                    produced.merge("torch", 1, Integer::sum);
                }
                List<SrvInventoryStack> snap = chest.snapshot();
                System.out.println("ticks." + tick + ".slots: " + snap.size());
                System.out.println("ticks." + tick + ".mass: " + chest.mass(64));
                System.out.println("ticks." + tick + ".dropped: " + dropped);
                System.out.println("ticks." + tick + ".crafts: " + crafts);
                try {
                    byte[] bytes = encode(snap);
                    pi("ticks." + tick + ".encoded", decode(bytes).size());
                    encoded += bytes.length;
                } catch (IOException e) {
                    perr("ticks." + tick + ".encoded", e);
                }
                for (Map.Entry<String, Integer> e : produced.entrySet()) {
                    System.out.println("ticks.made." + e.getKey() + ": " + e.getValue());
                }
                int shown = 0;
                for (SrvInventoryStack s : snap) {
                    if (shown++ == 4) {
                        System.out.println("ticks." + tick + ".more: " + (snap.size() - 4));
                        break;
                    }
                    System.out.println("ticks." + tick + "." + s.id() + ":" + s.meta() + " x" + s.count());
                }
            }
        }
        pi("ticks.finalSlots", chest.used());
        pi("ticks.encoded", encoded);
        p("ticks.finalDump", chest.snapshot().size());
    }
}