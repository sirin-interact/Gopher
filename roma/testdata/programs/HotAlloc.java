// Allocation pressure: short-lived objects that are filled and dropped, a few
// structures that stay alive while much more around them dies, arrays of many
// sizes, strings, closures, boxed numbers and maps that grow and shrink again.
// The checksums at the end cover only what is still alive.
import java.util.Arrays;
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.Locale;
import java.util.Map;

public class HotAlloc {
    static int side = 1024;
    static int blocks = 320000; // more than 300 MB over these blocks
    static int late = 15000;
    static int seed = 987654321;
    static long allocated = 0;

    static class HotAllocNode {
        final int value;
        HotAllocNode next;

        HotAllocNode(int value, HotAllocNode next) {
            this.value = value;
            this.next = next;
        }
    }

    static class HotAllocTree {
        HotAllocTree left;
        HotAllocTree right;
        final int key;

        HotAllocTree(int key) {
            this.key = key;
        }

        void insert(int k) {
            if (k < key) {
                if (left == null) {
                    left = new HotAllocTree(k);
                } else {
                    left.insert(k);
                }
            } else if (k > key) {
                if (right == null) {
                    right = new HotAllocTree(k);
                } else {
                    right.insert(k);
                }
            }
        }

        long checksum() {
            long h = 0;
            if (left != null) {
                h = h * 31 + left.checksum();
            }
            h = h * 31 + key;
            if (right != null) {
                h = h * 31 + right.checksum();
            }
            return h;
        }

        int count() {
            return (left == null ? 0 : left.count()) + 1 + (right == null ? 0 : right.count());
        }

        int depth() {
            int l = left == null ? 0 : left.depth() + 1;
            int r = right == null ? 0 : right.depth() + 1;
            return Math.max(l, r);
        }
    }

    interface HotAllocOp {
        long run(int arg);
    }

    // The few structures that outlive the churn.
    static class HotAllocLive {
        HotAllocNode head;
        HotAllocTree tree;
        int held;
    }

    static final HotAllocOp[] OPS = {
        i -> i * 31 + 1,
        i -> (i * i) % 97,
        Integer::reverse,
        i -> (i % 2 == 0) ? -i : i,
    };

    static final HotAllocLive LIVE = new HotAllocLive();

    // A fixed generator, so that the same trees are built in every run.
    static int next(int bound) {
        seed = seed * 1103515245 + 12345;
        return (seed >>> 9) % bound;
    }

    static void out(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void text(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    interface Body {
        long run(int arg);
    }

    // Drives one method through the calls where a compiler rebuilds it and
    // prints the checksum in steps of 4000 calls.
    static void drive(String label, Body body) {
        long h = 0;
        for (int call = 0; call < 28000; call++) {
            h = h * 31 + body.run(call);
            if (call % 4000 == 0) {
                out(label, h);
            }
        }
        out(label + ".final", h);
    }

    public static void main(String[] args) {
        churn();
        sizes();
        lists();
        trees();
        strings();
        drive("hotalloc.closures", HotAlloc::closures);
        boxes();
        maps();
        living();
        System.out.println("hotalloc.done: 1");
    }

    // Blocks that are filled completely and dropped again, so that the heap has
    // to collect while the loop runs.
    static void churn() {
        long h = 0;
        for (int round = 0; round < blocks; round++) {
            byte[] data = new byte[side];
            for (int i = 0; i < side; i++) {
                data[i] = (byte) (i ^ round);
            }
            for (int i = 0; i < side; i += 7) {
                h = h * 31 + data[i];
            }
            allocated += side + 16L; // header of the array
            if (round % 40000 == 0) {
                out("hotalloc.churn", h);
            }
        }
        out("hotalloc.churn.final", h);
        out("hotalloc.churn.bytes", allocated);
    }

    // Arrays of every size from 0 to 3,000, which are filled and dropped.
    static void sizes() {
        long h = 0;
        for (int size = 0; size <= 3000; size++) {
            int[] a = new int[size];
            for (int i = 0; i < size; i++) {
                a[i] = i * 31 - size;
            }
            for (int i = 0; i < size; i++) {
                h = h * 31 + a[i];
            }
            h = h * 31 + a.length;
            allocated += (long) size * 4 + 16;
            if (size % 1000 == 0) {
                out("hotalloc.sizes", h);
            }
        }
        out("hotalloc.sizes.final", h);
        int[] empty = new int[0];
        out("hotalloc.sizes.empty", empty.length);
        out("hotalloc.sizes.emptyHash", Arrays.hashCode(empty));
        out("hotalloc.sizes.copyOf", Arrays.hashCode(Arrays.copyOf(empty, 3)));
        out("hotalloc.sizes.emptyCopyOf", Arrays.copyOf(empty, 0).length);
        out("hotalloc.sizes.hash", Arrays.hashCode(new int[] {1, 2, 3}));
        out("hotalloc.sizes.copyOfRange", Arrays.hashCode(Arrays.copyOfRange(new int[] {1, 2, 3}, 1, 3)));
    }

    // A list of 5,000 nodes stays alive while many times as many nodes around it
    // are built and dropped.
    static void lists() {
        HotAllocNode head = null;
        for (int i = 0; i < 5000; i++) {
            head = new HotAllocNode(i * 7, head);
            allocated += 24L;
        }
        long live = 0;
        int count = 0;
        for (HotAllocNode n = head; n != null; n = n.next) {
            live = live * 31 + n.value;
            count++;
        }
        out("hotalloc.lists.count", count);
        out("hotalloc.lists.live", live);
        long churned = 0;
        for (int round = 0; round < 200; round++) {
            HotAllocNode node = null;
            for (int i = 0; i < 1000; i++) {
                node = new HotAllocNode(round * 1000 + i, node);
                allocated += 24L;
            }
            long h = 0;
            for (HotAllocNode n = node; n != null; n = n.next) {
                h = h * 31 + n.value;
            }
            churned = churned * 31 + h;
            if (round % 40 == 0) {
                out("hotalloc.lists.churn", churned);
            }
        }
        out("hotalloc.lists.churnFinal", churned);
        LIVE.head = head;
        LIVE.held = count;
    }

    // Trees that are built in a fixed order, one of them kept and the rest
    // dropped.
    static void trees() {
        seed = 987654321;
        HotAllocTree root = new HotAllocTree(1000);
        for (int i = 0; i < 2000; i++) {
            root.insert(next(4000));
            allocated += 32L;
        }
        out("hotalloc.trees.count", root.count());
        out("hotalloc.trees.checksum", root.checksum());
        out("hotalloc.trees.depth", root.depth());
        long dropped = 0;
        for (int round = 0; round < 200; round++) {
            HotAllocTree tmp = new HotAllocTree(round);
            for (int i = 0; i < 200; i++) {
                tmp.insert(next(500));
                allocated += 32L;
            }
            dropped = dropped * 31 + tmp.checksum();
            if (round % 40 == 0) {
                out("hotalloc.trees.dropped", dropped);
            }
        }
        out("hotalloc.trees.droppedFinal", dropped);
        LIVE.tree = root;
    }

    // Strings that are built and dropped, where the case mapping has to follow
    // the root locale.
    static void strings() {
        long h = 0;
        for (int i = 0; i < 20000; i++) {
            String s = "n" + i;
            h = h * 31 + s.hashCode();
            h = h * 31 + s.length();
            h = h * 31 + s.charAt(0);
            h = h * 31 + s.toUpperCase(Locale.ROOT).length();
            if (i >= late) {
                h = h * 31 + s.indexOf('9'); // the rare search, only in the last rounds
            }
            allocated += 40L;
        }
        out("hotalloc.strings.checksum", h);
        String joined = String.join(",", "a", "", "ß");
        text("hotalloc.strings.joined", joined);
        text("hotalloc.strings.upper", joined.toUpperCase(Locale.ROOT));
        text("hotalloc.strings.format", String.format(Locale.ROOT, "%05d/%s", 42, joined));
        out("hotalloc.strings.empty", "".hashCode());
        out("hotalloc.strings.repeat", ("ab".repeat(20)).length());
    }

    // Closures that are made on every round and applied once, so that most of
    // them die at once.
    static long closures(int call) {
        HotAllocOp op = OPS[call % OPS.length];
        long h = 0;
        for (int i = 0; i < 20; i++) {
            h = h * 31 + op.run(call + i);
            HotAllocOp fresh = j -> j * 3 + op.run(j); // a new closure each round
            h = h * 31 + fresh.run(i);
        }
        if (call >= late) {
            h = h * 31 + op.run(call * 3); // the rare path, once the calls are warm
        }
        return h;
    }

    // Boxed numbers, where the small ones are shared and the large ones are not.
    static void boxes() {
        long h = 0;
        int shared = 0;
        for (int i = -200; i < 200; i++) {
            Integer a = Integer.valueOf(i);
            Integer b = Integer.valueOf(i);
            if (a == b) {
                shared++;
            }
            h = h * 31 + a.intValue() + b.intValue() + a.hashCode();
            allocated += 16L;
        }
        out("hotalloc.boxes.shared", shared);
        out("hotalloc.boxes.checksum", h);
        long boxes = 0;
        for (int i = 0; i < 20000; i++) {
            Long l = Long.valueOf((long) i * 1000003L);
            Double d = Double.valueOf(i * 0.5);
            Short s = Short.valueOf((short) i);
            Character c = Character.valueOf((char) ('a' + (i % 26)));
            Boolean f = Boolean.valueOf(i % 3 == 0);
            boxes = boxes * 31 + l.longValue() + s.shortValue() + c.charValue();
            boxes = boxes * 31 + Double.doubleToRawLongBits(d.doubleValue());
            boxes = boxes * 31 + (f.booleanValue() ? 1 : 0);
            allocated += 64L;
        }
        out("hotalloc.boxes.boxes", boxes);
        out("hotalloc.boxes.cacheLow", Integer.valueOf(127) == Integer.valueOf(127) ? 1 : 0);
        out("hotalloc.boxes.cacheHigh", Integer.valueOf(128) == Integer.valueOf(128) ? 1 : 0);
        out("hotalloc.boxes.value", Integer.valueOf(-128) + Integer.valueOf(1000));
    }

    // Maps that grow far beyond what they keep and then give half of it back.
    // The keys are integers, so their hash codes are fixed, and the sums are
    // taken over every entry so that the order cannot matter.
    static void maps() {
        Map<Integer, Long> map = new LinkedHashMap<>();
        long h = 0;
        for (int round = 0; round < 8; round++) {
            for (int i = 0; i < 5000; i++) {
                map.put((round * 5000 + i) % 7000, Long.valueOf(i * 31L + round));
                allocated += 48L;
            }
            out("hotalloc.maps.grown", map.size());
            for (Map.Entry<Integer, Long> e : map.entrySet()) {
                h = h * 31 + e.getKey().intValue() * 31 + e.getValue().longValue();
            }
            out("hotalloc.maps.checksum", h);
            int cut = map.size() / 2;
            Iterator<Integer> it = map.keySet().iterator();
            for (int i = 0; i < cut && it.hasNext(); i++) {
                it.next();
                it.remove();
            }
            out("hotalloc.maps.shrunk", map.size());
        }
        out("hotalloc.maps.finalSize", map.size());
        out("hotalloc.maps.finalChecksum", h);
        out("hotalloc.maps.isEmpty", map.isEmpty() ? 1 : 0);
        map.clear();
        out("hotalloc.maps.cleared", map.size());
    }

    // Checksums over the structures that are still alive at the end.
    static void living() {
        HotAllocNode node = LIVE.head;
        long nodes = 0;
        int count = 0;
        for (; node != null; node = node.next) {
            nodes = nodes * 31 + node.value;
            count++;
        }
        out("hotalloc.living.nodes", count);
        out("hotalloc.living.nodeChecksum", nodes);
        out("hotalloc.living.treeCount", LIVE.tree.count());
        out("hotalloc.living.treeChecksum", LIVE.tree.checksum());
        out("hotalloc.living.treeDepth", LIVE.tree.depth());
        out("hotalloc.living.held", LIVE.held);
        text("hotalloc.living.allocated", String.format(Locale.ROOT, "%d", allocated));
        out("hotalloc.living.megabytes", allocated / (1024 * 1024));
    }
}