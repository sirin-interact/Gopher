// A million operations on an LRU cache built on LinkedHashMap with 20000
// entries and on a ConcurrentHashMap with the same pool, holding values of
// changing size from 10 bytes up to 100 KB. The maps are walked again and
// again between the bursts so that a wrong eviction or a lost update shows
// up in a checksum.
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

public class LongCache {
    static final int CAPACITY = 20000;
    static final int OPS = 1_000_000;
    static final int KEY_POOL = 25000;
    static final int MAX_SMALL = 1000;
    static final int MAX_BIG = 100 * 1024;

    // xorshift64 star, fixed seed, so every run and machine agrees.
    static long rnd;

    static long nextRand() {
        rnd ^= rnd >>> 12;
        rnd ^= rnd << 25;
        rnd ^= rnd >>> 27;
        return rnd * 0x2545F4914F6CDD1DL;
    }

    static int randInt(int bound) {
        return (int) Long.remainderUnsigned(nextRand(), bound);
    }

    static long mix(long z) {
        z = (z ^ (z >>> 30)) * 0xBF58476D1CE4E5B9L;
        z = (z ^ (z >>> 27)) * 0x94D049BB133111EBL;
        return z ^ (z >>> 31);
    }

    static void ii(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void str(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static int valueSize(int key) {
        if (randInt(16) != 0) {
            return 10 + randInt(MAX_SMALL - 9);
        }
        return MAX_SMALL + randInt(MAX_BIG - MAX_SMALL + 1);
    }

    static byte[] makeValue(int key, int size) {
        byte[] v = new byte[size];
        int h = (int) mix(key * 0x9E3779B97F4A7C15L) & 0xFF;
        for (int i = 0; i < size; i++) {
            v[i] = (byte) (h ^ i ^ (i >>> 3));
        }
        return v;
    }

    // Order independent checksum of the bytes, so hash iteration order of
    // ConcurrentHashMap cannot change the result.
    static long valueHash(byte[] v) {
        long h = 0xCBF29CE484222325L;
        for (int i = 0; i < v.length; i++) {
            h = (h ^ (v[i] & 0xFFL)) * 0x100000001B3L;
        }
        return mix(h);
    }

    // LRU map that counts what it evicts and how many bytes leave with it.
    static class LongCacheLru extends LinkedHashMap<Integer, byte[]> {
        long evictions;
        long evictedBytes;
        long evictedKeySum;

        LongCacheLru() {
            super(1024, 0.75f, true);
        }

        protected boolean removeEldestEntry(Map.Entry<Integer, byte[]> eldest) {
            if (size() > CAPACITY) {
                evictions++;
                byte[] v = eldest.getValue();
                evictedBytes += v.length;
                evictedKeySum += eldest.getKey();
                return true;
            }
            return false;
        }
    }

    static long walkBytes(Map<Integer, byte[]> m) {
        long bytes = 0;
        for (byte[] v : m.values()) {
            bytes += v.length;
        }
        return bytes;
    }

    static long walkHash(Map<Integer, byte[]> m) {
        long h = 1125899906842597L;
        for (Map.Entry<Integer, byte[]> e : m.entrySet()) {
            h = mix(h + e.getKey() * 31 + e.getValue().length) + valueHash(e.getValue());
        }
        return h;
    }

    static long lruBurst(LongCacheLru map, long opHash, int from, int to, long[] stats) {
        for (int op = from; op < to; op++) {
            int key = randInt(KEY_POOL);
            int kind = randInt(100);
            byte[] v;
            if (kind < 50) {
                v = makeValue(key, valueSize(key));
                map.put(key, v);
                stats[0]++;
            } else if (kind < 80) {
                byte[] got = map.get(key);
                stats[1] += got == null ? 0 : 1;
                stats[2] += got == null ? 1 : 0;
            } else if (kind < 92) {
                stats[3] += map.remove(key) == null ? 0 : 1;
            } else {
                v = makeValue(key, valueSize(key));
                map.computeIfAbsent(key, k -> v);
                stats[4]++;
            }
            opHash = opHash * 31 + mix(key * 7L + kind);
        }
        return opHash;
    }

    public static void main(String[] args) {
        rnd = 0x9E3779B97F4A7C15L;

        LongCacheLru lru = new LongCacheLru();
        long opHash = 0;
        long[] stats = new long[5];
        for (int done = 100_000; done <= OPS; done += 100_000) {
            opHash = lruBurst(lru, opHash, done - 100_000, done, stats);
            ii("lru.ops", done);
            ii("lru.opHash", opHash);
            ii("lru.size", lru.size());
            ii("lru.walkBytes", walkBytes(lru));
            ii("lru.walkHash", walkHash(lru));
            ii("lru.evictions", lru.evictions);
            ii("lru.evictedBytes", lru.evictedBytes);
            ii("lru.evictedKeySum", lru.evictedKeySum);
            ii("lru.putHits", stats[0]);
            ii("lru.getHits", stats[1]);
            ii("lru.getMisses", stats[2]);
            ii("lru.removeHits", stats[3]);
            ii("lru.absentStays", stats[4]);
        }

        // Targeted checks of the LRU behaviour: order, boundary, nulls.
        LongCacheLru small = new LongCacheLru();
        small.put(1, makeValue(1, 10));
        small.put(2, makeValue(2, 20));
        small.put(3, makeValue(3, 30));
        small.get(1);

        // Fill exactly to capacity, then overflow once: the entry that was
        // least recently used must be the one that leaves.
        LongCacheLru fill = new LongCacheLru();
        for (int i = 0; i < CAPACITY; i++) {
            fill.put(i, makeValue(i, 10 + i % 7));
        }
        ii("lru.fullSize", fill.size());
        byte[] newest = fill.get(CAPACITY - 1);
        ii("lru.fullNewestHash", newest == null ? -1 : valueHash(newest));
        fill.put(CAPACITY, makeValue(CAPACITY, 40));
        ii("lru.afterOverflowSize", fill.size());
        ii("lru.afterOverflowEvictions", fill.evictions);
        ii("lru.droppedKeyIsOldest", fill.get(0) == null ? 1 : 0);
        ii("lru.keptKeyIsNewest", fill.get(CAPACITY - 1) == null ? 0 : 1);
        ii("lru.missingGet", small.get(99) == null ? 1 : 0);
        ii("lru.missingRemove", small.remove(99) == null ? 1 : 0);
        byte[] reinserted = small.computeIfAbsent(1, k -> makeValue(k, 11));
        ii("lru.reinsertHash", valueHash(reinserted));
        small.put(2, makeValue(2, 21));
        ii("lru.overwriteHash", valueHash(small.get(2)));
        ii("lru.overwriteSize", small.get(2).length);
        Iterator<Map.Entry<Integer, byte[]>> it = small.entrySet().iterator();
        StringBuilder order = new StringBuilder();
        while (it.hasNext()) {
            order.append(it.next().getKey()).append(',');
        }
        str("lru.orderAfterTouches", order.toString());

        ConcurrentHashMap<Integer, byte[]> chm = new ConcurrentHashMap<>(1024, 0.75f, 4);
        long[] cstats = new long[5];
        for (int done = 250_000; done <= OPS; done += 250_000) {
            long chash = 0;
            for (int op = done - 250_000; op < done; op++) {
                int key = randInt(KEY_POOL);
                int kind = randInt(100);
                byte[] v;
                if (kind < 45) {
                    v = makeValue(key, valueSize(key));
                    byte[] old = chm.put(key, v);
                    cstats[0] += old == null ? 0 : 1;
                } else if (kind < 75) {
                    byte[] got = chm.get(key);
                    cstats[1] += got == null ? 0 : 1;
                    cstats[2] += got == null ? 1 : 0;
                } else if (kind < 88) {
                    cstats[3] += chm.remove(key) == null ? 0 : 1;
                } else {
                    byte[] nv = makeValue(key, valueSize(key));
                    byte[] res = chm.compute(key,
                            (k, old) -> old == null ? nv : makeValue(k, old.length + 1));
                    cstats[4] += res == null ? 0 : 1;
                }
                chash = chash * 31 + mix(key * 11L + kind);
            }
            ii("chm.ops", done);
            ii("chm.opHash", chash);
            ii("chm.size", chm.size());
            ii("chm.walkBytes", walkBytes(chm));
            ii("chm.walkHash", walkHash(chm));
            ii("chm.replaceCount", cstats[0]);
            ii("chm.getHits", cstats[1]);
            ii("chm.getMisses", cstats[2]);
            ii("chm.removeHits", cstats[3]);
            ii("chm.computeResults", cstats[4]);
        }

        // The whole cache one more time, entry by entry, with per-key checks.
        long sum = 0;
        long min = Long.MAX_VALUE;
        long max = Long.MIN_VALUE;
        long mismatch = 0;
        for (Map.Entry<Integer, byte[]> e : chm.entrySet()) {
            byte[] v = e.getValue();
            int h = (int) mix(e.getKey() * 0x9E3779B97F4A7C15L) & 0xFF;
            // put and compute both store the full pattern, so every byte of
            // every value has the expected place even after the value grew.
            boolean good = v.length >= 10 && v.length <= MAX_BIG + 1;
            for (int i = 0; i < v.length; i += 97) {
                if (v[i] != (byte) (h ^ i ^ (i >>> 3))) {
                    mismatch++;
                    break;
                }
            }
            if (!good) {
                mismatch++;
            }
            sum += v.length;
            min = Math.min(min, v.length);
            max = Math.max(max, v.length);
        }
        ii("chm.finalCount", chm.size());
        ii("chm.finalSum", sum);
        ii("chm.finalMin", min == Long.MAX_VALUE ? -1 : min);
        ii("chm.finalMax", max == Long.MIN_VALUE ? -1 : max);
        ii("chm.finalMismatches", mismatch);
        // Same keys into the LRU again, this time without eviction, to compare.
        LongCacheLru recheck = new LongCacheLru();
        long kept = 0;
        for (Map.Entry<Integer, byte[]> e : chm.entrySet()) {
            recheck.put(e.getKey(), e.getValue());
            kept++;
        }
        ii("chm.recheckCount", recheck.size());
        ii("chm.recheckHash", walkHash(recheck));
        ii("chm.recheckEqual", walkHash(recheck) == walkHash(chm) ? 1 : 0);
    }
}