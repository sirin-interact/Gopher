// Reference kinds and the collections built on them: WeakHashMap, soft,
// phantom and weak references with queues, and a Cleaner. Only facts that
// hold in every run are printed: referents that are strongly held stay, and
// dropped referents are gone after a bounded number of gc rounds.
import java.lang.ref.Cleaner;
import java.lang.ref.PhantomReference;
import java.lang.ref.Reference;
import java.lang.ref.ReferenceQueue;
import java.lang.ref.SoftReference;
import java.lang.ref.WeakReference;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.WeakHashMap;

public class LongWeak {
    static final int MB = 1024 * 1024;

    static void ii(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void bl(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void ss(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        ss(label, t.getClass().getName() + " " + t.getMessage());
    }

    // A resource whose Cleaner action records an event in the shared list.
    static class LongWeakResource implements AutoCloseable {
        final List<String> events;
        final String name;

        LongWeakResource(List<String> events, String name) {
            this.events = events;
            this.name = name;
        }

        public void close() {
            events.add("closed:" + name);
        }
    }

    // A value that anchors its key, the classic WeakHashMap trap.
    static class LongWeakVal {
        final Integer anchor;

        LongWeakVal(Integer anchor) {
            this.anchor = anchor;
        }
    }

    static long sum(byte[] a) {
        long s = 0;
        for (int i = 0; i < a.length; i++) s += a[i] * (i + 1);
        return s;
    }

    static void weakMaps() {
        WeakHashMap<Integer, LongWeakVal> map = new WeakHashMap<>();
        Integer[] kept = new Integer[4];
        for (int i = 0; i < 4; i++) {
            kept[i] = Integer.valueOf(i);
            map.put(kept[i], new LongWeakVal(kept[i]));
        }
        for (int i = 10; i < 14; i++) map.put(Integer.valueOf(i), new LongWeakVal(Integer.valueOf(i)));
        ii("weakmap.initialSize", 4);
        ii("weakmap.filledSize", map.size());
        for (int i = 0; i < 4; i++) Reference.reachabilityFence(kept[i]);
        for (int i = 0; i < 3; i++) System.gc();
        bl("weakmap.keptKeysStay", map.containsKey(kept[0]) && map.containsKey(kept[3]));
        bl("weakmap.droppedKeysGone", !map.containsKey(10) && !map.containsKey(13));
        ii("weakmap.sizeAfterGc", map.size());
        map.remove(kept[0]);
        bl("weakmap.removeTakesEffect", !map.containsKey(kept[0]));
        map.clear();
        for (int i = 0; i < 2; i++) System.gc();
        ii("weakmap.sizeAfterClear", map.size());
        bl("weakmap.clearEmpties", map.isEmpty());
        map.put(Integer.valueOf(5), null);
        bl("weakmap.nullValueStored", map.containsKey(5) && map.get(5) == null);
        boolean[] wanted = new boolean[2000];
        WeakHashMap<Integer, Integer> big = new WeakHashMap<>();
        for (int i = 0; i < 2000; i++) {
            Integer key = Integer.valueOf(i);
            big.put(key, Integer.valueOf(i * 7));
            if (i % 2 == 0) {
                wanted[i] = true;
                Reference.reachabilityFence(key);
            }
        }
        for (int i = 0; i < 3; i++) System.gc();
        big.size();
        for (int i = 0; i < 2; i++) System.gc();
        int keptNow = 0;
        long keySum = 0;
        for (Map.Entry<Integer, Integer> e : big.entrySet()) {
            int k = e.getKey();
            if (wanted[k]) keptNow++;
            keySum += k;
        }
        ii("weakmap.bigKept", keptNow);
        ii("weakmap.bigKeySum", keySum);
        bl("weakmap.bigExactlyKeptHalf", keptNow == 1000);
    }

    static SoftReference<byte[]> makeSoft() {
        byte[] referent = new byte[64];
        SoftReference<byte[]> ref = new SoftReference<>(referent);
        Reference.reachabilityFence(referent);
        return ref;
    }

    static void softReferences() {
        byte[] held = new byte[32];
        SoftReference<byte[]> soft = new SoftReference<>(held);
        for (int i = 0; i < 2; i++) System.gc();
        bl("soft.heldGetIsSame", soft.get() == held);
        Reference.reachabilityFence(held);
        SoftReference<byte[]> soft2 = makeSoft();
        boolean cleared = false;
        ArrayList<byte[]> hog = new ArrayList<>();
        for (int i = 0; i < 12 && !cleared; i++) {
            System.gc();
            cleared = soft2.get() == null;
            if (cleared) break;
            hog.add(new byte[16 * MB]);
        }
        bl("soft.droppedClearedUnderPressure", cleared);
        bl("soft.getNullAfterClear", soft2.get() == null);
        soft2.clear();
        bl("soft.explicitClear", soft2.get() == null);
        ReferenceQueue<byte[]> q = new ReferenceQueue<>();
        byte[] held2 = new byte[16];
        SoftReference<byte[]> soft3 = new SoftReference<>(held2, q);
        for (int i = 0; i < 2; i++) System.gc();
        bl("soft.queuedOnlyWhenCleared", q.poll() == null && soft3.get() == held2);
        Reference.reachabilityFence(held2);
        soft3.clear();
        boolean enqueued = false;
        for (int i = 0; i < 10 && !enqueued; i++) {
            System.gc();
            enqueued = q.poll() == soft3;
        }
        bl("soft.clearEnqueues", enqueued);
    }

    static PhantomReference<byte[]> makePhantom(ReferenceQueue<byte[]> q) {
        byte[] referent = new byte[128];
        PhantomReference<byte[]> p = new PhantomReference<>(referent, q);
        Reference.reachabilityFence(referent);
        return p;
    }

    static boolean awaitEnqueued(ReferenceQueue<?> q, Reference<?> r, int rounds) {
        for (int i = 0; i < rounds; i++) {
            System.gc();
            Reference<?> x;
            while ((x = q.poll()) != null) {
                if (x == r) return true;
            }
        }
        return false;
    }

    static void phantomReferences() {
        ReferenceQueue<byte[]> q = new ReferenceQueue<>();
        byte[] held = new byte[128];
        for (int i = 0; i < held.length; i++) held[i] = (byte) (i * 7 + 3);
        PhantomReference<byte[]> p = new PhantomReference<>(held, q);
        for (int i = 0; i < 2; i++) System.gc();
        bl("phantom.getIsNull", p.get() == null);
        bl("phantom.heldNotQueued", q.poll() == null);
        ii("phantom.heldChecksum", sum(held));
        Reference.reachabilityFence(held);
        ReferenceQueue<byte[]> q2 = new ReferenceQueue<>();
        PhantomReference<byte[]> p2 = makePhantom(q2);
        bl("phantom.droppedQueued", awaitEnqueued(q2, p2, 20));
        int extra = 0;
        while (q2.poll() != null) extra++;
        ii("phantom.noDoubleEnqueue", extra);
        ReferenceQueue<byte[]> q3 = new ReferenceQueue<>();
        byte[] held3 = new byte[8];
        PhantomReference<byte[]> p3 = new PhantomReference<>(held3, q3);
        p3.clear();
        boolean enqueued = false;
        for (int i = 0; i < 10 && !enqueued; i++) {
            System.gc();
            enqueued = q3.poll() == p3;
        }
        bl("phantom.clearEnqueues", enqueued);
        Reference.reachabilityFence(held3);
    }

    static void cleanerSection() {
        List<String> events = new ArrayList<>();
        Cleaner cleaner = Cleaner.create();
        LongWeakResource two = new LongWeakResource(events, "two");
        Cleaner.Cleanable cleanableTwo = cleaner.register(two, () -> events.add("cleaned:two"));
        LongWeakResource three = new LongWeakResource(events, "three");
        Cleaner.Cleanable cleanableThree = cleaner.register(three, () -> events.add("cleaned:three"));
        two.close();
        bl("cleaner.closeEventFirst", events.size() == 1 && events.get(0).equals("closed:two"));
        cleanableTwo.clean();
        cleanableTwo.clean();
        bl("cleaner.twoCleanedOnce", events.contains("cleaned:two"));
        cleanableThree.clean();
        bl("cleaner.threeCleaned", events.contains("cleaned:three"));
        ii("cleaner.eventCount", events.size());
        List<String> events2 = new ArrayList<>();
        Cleaner cleaner2 = Cleaner.create();
        LongWeakResource four = new LongWeakResource(events2, "four");
        Cleaner.Cleanable cleanableFour = cleaner2.register(four, () -> events2.add("cleaned:four"));
        four = null;
        boolean dropped = false;
        long end = System.nanoTime() + 500_000_000L;
        while (!dropped && System.nanoTime() < end) {
            System.gc();
            dropped = events2.contains("cleaned:four");
        }
        bl("cleaner.dropEventuallyCleaned", dropped);
        if (!dropped) cleanableFour.clean();
        ii("cleaner.finalCount", events2.size());
    }

    static void rounds() {
        for (int round = 1; round <= 16; round++) {
            byte[] keep = new byte[256];
            for (int i = 0; i < keep.length; i++) keep[i] = (byte) (i * 13 + 1);
            ReferenceQueue<byte[]> q = new ReferenceQueue<>();
            WeakReference<byte[]> weakKeep = new WeakReference<>(keep, q);
            WeakReference<byte[]> weakDrop = new WeakReference<>(new byte[256], q);
            long churn = 0;
            for (int c = 0; c < 4; c++) {
                byte[] junk = new byte[MB];
                for (int i = 0; i < junk.length; i += 4099) junk[i] = (byte) (i + round);
                churn += junk[0] & 0xFF;
            }
            for (int g = 0; g < 3; g++) System.gc();
            bl("weak.round" + round + ".keepAlive", weakKeep.get() == keep);
            bl("weak.round" + round + ".dropGone", weakDrop.get() == null);
            ii("weak.round" + round + ".keepSum", sum(keep));
            ii("weak.round" + round + ".churn", churn);
            Reference.reachabilityFence(keep);
            Reference.reachabilityFence(weakKeep);
        }
    }

    static Reference<?>[] makeShared(ReferenceQueue<byte[]> q) {
        byte[] referent = new byte[8];
        Reference<?> a = new WeakReference<>(referent, q);
        Reference<?> b = new SoftReference<>(referent, q);
        Reference<?> c = new PhantomReference<>(referent, q);
        Reference.reachabilityFence(referent);
        return new Reference<?>[] {a, b, c};
    }

    static void edges() {
        byte[] o = new byte[4];
        ReferenceQueue<byte[]> q = new ReferenceQueue<>();
        WeakReference<byte[]> w = new WeakReference<>(o, q);
        WeakReference<byte[]> w2 = new WeakReference<>(o, q);
        bl("edge.weakGetIsSame", w.get() == o);
        bl("edge.referenceEqualsIdentity", !w.equals(w2));
        Reference.reachabilityFence(o);
        bl("edge.weakGetAfterFence", w.get() == o);
        w.clear();
        boolean enqueued = awaitEnqueued(q, w, 10);
        bl("edge.clearThenEnqueued", enqueued);
        bl("edge.isEnqueuedFlag", w.isEnqueued());
        ReferenceQueue<byte[]> empty = new ReferenceQueue<>();
        bl("edge.pollOnEmptyIsNull", empty.poll() == null);
        try {
            empty.remove(10);
            ii("edge.removeTimesOut", -1);
        } catch (RuntimeException e) {
            // TimeoutException is package private, so its name comes from the class.
            err("edge.removeTimesOut", e);
        } catch (InterruptedException e) {
            err("edge.removeInterrupted", e);
        }
        ReferenceQueue<byte[]> shared = new ReferenceQueue<>();
        Reference<?>[] refs = makeShared(shared);
        for (Reference<?> r : refs) r.clear();
        int count = 0;
        boolean allSeen = true;
        for (int g = 0; g < 10; g++) {
            System.gc();
            Reference<?> x;
            while ((x = shared.poll()) != null) {
                count++;
                boolean known = false;
                for (Reference<?> r : refs) {
                    if (r == x) known = true;
                }
                if (!known) allSeen = false;
            }
            if (count == refs.length) break;
        }
        ii("edge.threeEnqueued", count);
        bl("edge.allKnownReferences", allSeen && count == 3);
        WeakHashMap<Integer, Integer> m = new WeakHashMap<>();
        try {
            m.put(null, 1);
            ii("edge.nullKeySize", m.size());
        } catch (Throwable t) {
            err("edge.nullKeyPut", t);
        }
        bl("edge.nullKeyLookup", m.containsKey(null));
    }

    public static void main(String[] args) {
        weakMaps();
        softReferences();
        phantomReferences();
        cleanerSection();
        rounds();
        edges();
    }
}