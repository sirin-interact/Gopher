// SrvStorage: an in-memory table store with indexes, transactions that roll
// back, a fluent query builder, one worker thread and a cache with expiry.
import java.util.ArrayList;
import java.util.Comparator;
import java.util.EnumMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Optional;
import java.util.OptionalLong;
import java.util.TreeMap;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CompletionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

public class SrvStorage {

    static void p(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void pi(String label, long value) {
        System.out.println(String.format(Locale.ROOT, "%s: %d", label, value));
    }

    static void perr(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    enum SrvStorageColumn {
        KEY, NAME, LEVEL
    }

    record SrvStorageRow(long key, String name, int level) {}

    // A clock counted by the caller keeps the expiry tests reproducible.
    static final class SrvStorageClock {
        long now;

        void advance(long by) {
            now += by;
        }

        long now() {
            return now;
        }
    }

    static final class SrvStorageCache {
        static final int MISSING = -1;

        final SrvStorageClock clock;
        final long ttl;
        final long[] keys = new long[64];
        final int[] levels = new int[64];
        final long[] expiry = new long[64];
        int size;
        long hits;
        long misses;
        long expired;

        SrvStorageCache(SrvStorageClock clock, long ttl) {
            this.clock = clock;
            this.ttl = ttl;
        }

        SrvStorageLevel get(long key) {
            for (int i = 0; i < size; i++) {
                if (keys[i] != key) {
                    continue;
                }
                if (expiry[i] <= clock.now()) {
                    expired++;
                    remove(i);
                    misses++;
                    return new SrvStorageLevel(MISSING);
                }
                hits++;
                return new SrvStorageLevel(levels[i]);
            }
            misses++;
            return new SrvStorageLevel(MISSING);
        }

        void put(long key, int level) {
            for (int i = 0; i < size; i++) {
                if (keys[i] == key) {
                    levels[i] = level;
                    expiry[i] = clock.now() + ttl;
                    hits++;
                    return;
                }
            }
            if (size == keys.length) {
                evictOldest();
            }
            keys[size] = key;
            levels[size] = level;
            expiry[size] = clock.now() + ttl;
            size++;
        }

        void remove(int i) {
            size--;
            keys[i] = keys[size];
            levels[i] = levels[size];
            expiry[i] = expiry[size];
        }

        // The entry with the earliest expiry goes first, ties by key.
        void evictOldest() {
            int worst = 0;
            for (int i = 1; i < size; i++) {
                if (expiry[i] < expiry[worst] || (expiry[i] == expiry[worst] && keys[i] < keys[worst])) {
                    worst = i;
                }
            }
            remove(worst);
        }
    }

    record SrvStorageLevel(int value) {
        boolean present() {
            return value != SrvStorageCache.MISSING;
        }
    }

    static final class SrvStorageTable {
        final String name;
        final List<SrvStorageRow> rows = new ArrayList<>();
        final Map<SrvStorageColumn, TreeMap<Long, List<Long>>> indexes = new EnumMap<>(SrvStorageColumn.class);
        final SrvStorageClock clock;
        final SrvStorageCache cache;

        SrvStorageTable(String name, SrvStorageClock clock, long ttl) {
            this.name = name;
            this.clock = clock;
            this.cache = new SrvStorageCache(clock, ttl);
        }

        void put(SrvStorageRow row) {
            for (int i = 0; i < rows.size(); i++) {
                if (rows.get(i).key() == row.key()) {
                    applyUndo(rows.get(i));
                    rows.set(i, row);
                    reindex(row.key());
                    return;
                }
            }
            rows.add(row);
            index(row);
        }

        void index(SrvStorageRow row) {
            for (SrvStorageColumn c : SrvStorageColumn.values()) {
                TreeMap<Long, List<Long>> map = indexes.get(c);
                if (map == null) {
                    map = new TreeMap<>();
                    indexes.put(c, map);
                }
                Long tag = tagOf(c, row);
                map.computeIfAbsent(tag, k -> new ArrayList<>()).add(row.key());
            }
        }

        void reindex(long key) {
            for (int i = 0; i < rows.size(); i++) {
                if (rows.get(i).key() == key) {
                    index(rows.get(i));
                    return;
                }
            }
        }

        static Long tagOf(SrvStorageColumn c, SrvStorageRow row) {
            switch (c) {
                case KEY:
                    return row.key();
                case NAME:
                    return (long) row.name().hashCode();
                default:
                    return (long) row.level();
            }
        }

        void applyUndo(SrvStorageRow old) {
            for (SrvStorageColumn c : SrvStorageColumn.values()) {
                TreeMap<Long, List<Long>> map = indexes.get(c);
                if (map == null) {
                    continue;
                }
                Long tag = tagOf(c, old);
                List<Long> list = map.get(tag);
                if (list != null) {
                    list.remove((Long) old.key());
                    if (list.isEmpty()) {
                        map.remove(tag);
                    }
                }
            }
        }

        Optional<SrvStorageRow> byKey(long key) {
            for (SrvStorageRow r : rows) {
                if (r.key() == key) {
                    return Optional.of(r);
                }
            }
            return Optional.empty();
        }

        List<Long> lookup(SrvStorageColumn c, Long tag) {
            TreeMap<Long, List<Long>> map = indexes.get(c);
            if (map == null) {
                return List.of();
            }
            List<Long> list = map.get(tag);
            return list == null ? List.of() : List.copyOf(list);
        }
    }

    // Every filter narrows the rows, so the order of the calls does not change
    // the result but each one can be counted.
    static final class SrvStorageQuery {
        final SrvStorageTable table;
        int minLevel = Integer.MIN_VALUE;
        int maxLevel = Integer.MAX_VALUE;
        String prefix;
        boolean requireName;
        int limit = -1;
        boolean byKeyOrder;
        int filters;

        SrvStorageQuery(SrvStorageTable table) {
            this.table = table;
        }

        SrvStorageQuery whereLevel(int min, int max) {
            minLevel = min;
            maxLevel = max;
            filters++;
            return this;
        }

        SrvStorageQuery whereName(String p) {
            prefix = p;
            filters++;
            return this;
        }

        SrvStorageQuery named() {
            requireName = true;
            filters++;
            return this;
        }

        SrvStorageQuery limit(int n) {
            limit = n;
            return this;
        }

        SrvStorageQuery byKey() {
            byKeyOrder = true;
            return this;
        }

        List<SrvStorageRow> results() {
            List<SrvStorageRow> out = new ArrayList<>();
            for (SrvStorageRow r : table.rows) {
                if (r.level() < minLevel || r.level() > maxLevel) {
                    continue;
                }
                if (prefix != null && !r.name().startsWith(prefix)) {
                    continue;
                }
                if (requireName && r.name().isEmpty()) {
                    continue;
                }
                out.add(r);
            }
            if (byKeyOrder) {
                out.sort(Comparator.comparingLong(SrvStorageRow::key));
            }
            if (limit >= 0 && out.size() > limit) {
                return new ArrayList<>(out.subList(0, limit));
            }
            return out;
        }

        OptionalLong total() {
            long sum = 0;
            for (SrvStorageRow r : results()) {
                sum += r.level();
            }
            return limit >= 0 ? OptionalLong.of(sum) : (table.rows.isEmpty() ? OptionalLong.empty() : OptionalLong.of(sum));
        }

        int filters() {
            return filters;
        }
    }

    // Rows changed inside a transaction are recorded so a rollback can put the
    // table back, including rows the transaction removed.
    static final class SrvStorageTx {
        final SrvStorageTable table;
        final List<SrvStorageRow> undoRows = new ArrayList<>();
        final List<Long> undoKeys = new ArrayList<>();
        boolean open;

        SrvStorageTx(SrvStorageTable table) {
            this.table = table;
        }

        void begin() {
            open = true;
        }

        void insert(SrvStorageRow row) {
            require();
            table.put(row);
        }

        void remove(long key) {
            require();
            Optional<SrvStorageRow> found = table.byKey(key);
            if (found.isPresent()) {
                undoRows.add(found.get());
                undoKeys.add(key);
                table.rows.removeIf(r -> r.key() == key);
            }
        }

        void require() {
            if (!open) {
                throw new IllegalStateException("no open transaction on " + table.name);
            }
        }

        void commit() {
            require();
            open = false;
            undoRows.clear();
            undoKeys.clear();
        }

        int rollback() {
            require();
            for (int i = 0; i < undoRows.size(); i++) {
                table.rows.add(undoRows.get(i));
                table.index(undoRows.get(i));
            }
            int restored = undoRows.size();
            undoRows.clear();
            undoKeys.clear();
            open = false;
            return restored;
        }

        boolean open() {
            return open;
        }
    }

    static long levelOf(int tick, int i) {
        long h = 0x9E3779B97F4A7C15L * (tick + 1) + 0xC2B2AE3D27D4EB4FL * (i + 7);
        h = (h ^ (h >>> 31)) * 0x94D049BB133111EBL;
        return (h ^ (h >>> 29)) & 0x7FFFFFFFFFFFFFFFL;
    }

    public static void main(String[] args) throws Exception {
        SrvStorageClock clock = new SrvStorageClock();
        SrvStorageTable table = new SrvStorageTable("players", clock, 40);
        seed(table);
        indexes();
        transactions(table);
        queries(table);
        cache(clock, table);
        worker(table);
        ticks(clock, table);
        System.out.println("srvStorage.done: 1");
    }

    static void seed(SrvStorageTable table) {
        for (int i = 0; i < 40; i++) {
            String name = (i % 7 == 3 ? "" : i % 3 == 0 ? "ore." : "log.") + (char) ('a' + i % 26);
            table.put(new SrvStorageRow(i * 3L + 1, name, (int) (levelOf(i, 0) % 64)));
        }
        pi("seed.rows", table.rows.size());
    }

    static void indexes() {
        SrvStorageTable t = new SrvStorageTable("idx", new SrvStorageClock(), 10);
        t.put(new SrvStorageRow(1, "a", 5));
        t.put(new SrvStorageRow(2, "a", 5));
        t.put(new SrvStorageRow(3, "b", 7));
        p("idx.byLevel", t.lookup(SrvStorageColumn.LEVEL, 5L));
        p("idx.byLevelMissing", t.lookup(SrvStorageColumn.LEVEL, 99L));
        p("idx.byKey", t.lookup(SrvStorageColumn.KEY, 3L));
        p("idx.byName", t.lookup(SrvStorageColumn.NAME, (long) "a".hashCode()));
        p("idx.byKeyEmpty", t.lookup(SrvStorageColumn.KEY, 40L));
        p("idx.find", t.byKey(2));
        p("idx.findMissing", t.byKey(400));
        pi("idx.indexColumns", t.indexes.size());
    }

    static void transactions(SrvStorageTable table) {
        int before = table.rows.size();
        SrvStorageTx tx = new SrvStorageTx(table);
        try {
            tx.commit();
            p("tx.commitClosed", "no exception");
        } catch (RuntimeException e) {
            perr("tx.commitClosed", e);
        }
        tx.begin();
        tx.insert(new SrvStorageRow(999, "new", 1));
        tx.remove(1L);
        pi("tx.size", table.rows.size());
        p("tx.rollback", tx.rollback());
        pi("tx.restored", table.rows.size());
        pi("tx.sameCount", table.rows.size() == before ? 1 : 0);
        p("tx.keyBack", table.byKey(1));

        SrvStorageTx second = new SrvStorageTx(table);
        second.begin();
        second.insert(new SrvStorageRow(1000, "kept", 2));
        second.remove(3L);
        pi("tx.secondSize", table.rows.size());
        second.commit();
        pi("tx.afterCommit", table.rows.size());
        pi("tx.openAfterCommit", second.open() ? 1 : 0);
        try {
            second.insert(new SrvStorageRow(1001, "late", 3));
            p("tx.late", "no exception");
        } catch (RuntimeException e) {
            perr("tx.late", e);
        }
        SrvStorageTx third = new SrvStorageTx(table);
        third.begin();
        third.insert(new SrvStorageRow(1000, "kept", 9));
        p("tx.overwrite", table.byKey(1000));
        third.rollback();
        pi("tx.overwriteAfterRollback", table.byKey(1000).map(SrvStorageRow::level).orElse(-1));
        pi("tx.finalRows", table.rows.size());
    }

    static void queries(SrvStorageTable table) {
        SrvStorageQuery q = new SrvStorageQuery(table).whereLevel(4, 40).whereName("log");
        pi("query.rows", q.results().size());
        pi("query.filters", q.filters());
        pi("query.total", q.total().orElse(-1));
        pi("query.limited", new SrvStorageQuery(table).whereLevel(0, 64).limit(3).results().size());
        pi("query.byKey", new SrvStorageQuery(table).byKey().limit(1).results().get(0).key());
        p("query.emptyPrefix", new SrvStorageQuery(table).whereName("zz").results().size());
        pi("query.named", new SrvStorageQuery(table).named().results().size());
        SrvStorageQuery none = new SrvStorageQuery(new SrvStorageTable("blank", new SrvStorageClock(), 5));
        p("query.noRowsTotal", String.valueOf(none.total()));
        pi("query.allLevels", new SrvStorageQuery(table).whereLevel(-1, Integer.MAX_VALUE).results().size());
        pi("query.negative", new SrvStorageQuery(table).whereLevel(-30, -5).results().size());
        try {
            new SrvStorageQuery(table).limit(-1).results().size();
            new SrvStorageQuery(table).limit(-5).results();
            p("query.badLimit", "no exception");
        } catch (RuntimeException e) {
            perr("query.badLimit", e);
        }
    }

    static void cache(SrvStorageClock clock, SrvStorageTable table) {
        SrvStorageCache cache = table.cache;
        cache.put(5, 1);
        p("cache.hit", String.valueOf(cache.get(5).value()));
        clock.advance(39);
        p("cache.stillLive", String.valueOf(cache.get(5).value()));
        clock.advance(1);
        p("cache.expired", String.valueOf(cache.get(5).value()));
        p("cache.miss", String.valueOf(cache.get(500).value()));
        pi("cache.hits", cache.hits);
        pi("cache.misses", cache.misses);
        pi("cache.expiredCount", cache.expired);
        for (int i = 0; i < 70; i++) {
            cache.put(1000 + i, i);
        }
        pi("cache.sizeAfterOverflow", cache.size);
        p("cache.evicted", String.valueOf(cache.get(1000).value()));
        p("cache.kept", String.valueOf(cache.get(1069).value()));
        pi("cache.clock", clock.now());
        clock.advance(Long.MAX_VALUE - 1);
        cache.put(2000, 1);
        clock.advance(1);
        p("cache.wrap", String.valueOf(cache.get(2000).value()));
    }

    static void worker(SrvStorageTable table) throws Exception {
        ExecutorService pool = Executors.newSingleThreadExecutor();
        try {
            List<CompletableFuture<Long>> futures = new ArrayList<>();
            for (int i = 0; i < 24; i++) {
                long seed = levelOf(i, 5);
                CompletableFuture<Long> f = CompletableFuture.supplyAsync(() -> seed * 2, pool)
                        .thenApply(v -> v + 3)
                        .thenApply(v -> v % 1000);
                futures.add(f);
            }
            long sum = 0;
            for (int i = 0; i < futures.size(); i++) {
                sum += futures.get(i).join();
            }
            pi("worker.sum", sum);
            pi("worker.first", futures.get(0).join());
            pi("worker.last", futures.get(23).join());

            CompletableFuture<String> bad = CompletableFuture.supplyAsync(() -> 1, pool)
                    .thenApply(v -> {
                        if (v == 1) {
                            throw new IllegalStateException("broken at " + v);
                        }
                        return "fine";
                    })
                    .thenApply(v -> v + "!");
            try {
                p("worker.bad", bad.join());
            } catch (CompletionException e) {
                perr("worker.bad", e);
                perr("worker.badCause", e.getCause());
            }
            CompletableFuture<String> recovered = bad.handle((v, e) -> e == null ? v : "recovered:" + e.getMessage());
            p("worker.recovered", recovered.join());

            CompletableFuture<Long> chained = CompletableFuture.supplyAsync(() -> 7L, pool)
                    .thenCompose(v -> CompletableFuture.supplyAsync(() -> v * v, pool));
            pi("worker.chained", chained.join());

            List<CompletableFuture<Long>> many = new ArrayList<>();
            for (int i = 0; i < 8; i++) {
                final int slot = i;
                many.add(CompletableFuture.supplyAsync(() -> levelOf(slot, 9) % 97, pool));
            }
            CompletableFuture.allOf(many.toArray(new CompletableFuture[0])).join();
            long max = 0;
            for (CompletableFuture<Long> f : many) {
                max = Math.max(max, f.join());
            }
            pi("worker.max", max);
            pi("worker.poolShuttingDown", pool.isShutdown() ? 1 : 0);
        } finally {
            // close waits for the worker to finish, so the printed state does
            // not depend on how long the machine takes.
            pool.shutdown();
            pool.close();
            pi("worker.terminated", pool.isTerminated() ? 1 : 0);
        }
        pi("worker.tableRows", table.rows.size());
    }

    // A few hundred ticks of writes, queries and cache reads on the store.
    static void ticks(SrvStorageClock clock, SrvStorageTable table) {
        long writes = 0;
        long rolls = 0;
        long hits = 0;
        for (int tick = 0; tick < 240; tick++) {
            long key = 5000 + levelOf(tick, 1) % 200;
            int level = (int) (levelOf(tick, 2) % 64);
            table.put(new SrvStorageRow(key, tick % 5 == 0 ? "" : "t." + (tick % 97), level));
            writes++;
            clock.advance(1);
            SrvStorageCache cache = table.cache;
            if (cache.get(key).present()) {
                hits++;
            } else {
                cache.put(key, level);
            }
            if (tick % 17 == 0) {
                SrvStorageTx tx = new SrvStorageTx(table);
                tx.begin();
                tx.remove(key);
                tx.rollback();
                rolls++;
            }
            if (tick % 30 == 29) {
                SrvStorageQuery q = new SrvStorageQuery(table).whereLevel(0, 31).limit(10).byKey();
                List<SrvStorageRow> rows = q.results();
                p("ticks." + tick + ".rows", rows.size());
                if (!rows.isEmpty()) {
                    p("ticks." + tick + ".first", rows.get(0));
                    p("ticks." + tick + ".last", rows.get(rows.size() - 1));
                }
                pi("ticks." + tick + ".levels", q.results().stream().mapToInt(SrvStorageRow::level).sum());
                pi("ticks." + tick + ".storeRows", table.rows.size());
                pi("ticks." + tick + ".writes", writes);
                pi("ticks." + tick + ".rolls", rolls);
                pi("ticks." + tick + ".hits", hits);
                pi("ticks." + tick + ".cacheHits", cache.hits);
                pi("ticks." + tick + ".cacheMisses", cache.misses);
                p("ticks." + tick + ".levelIndex", table.lookup(SrvStorageColumn.LEVEL, (long) level));
                pi("ticks." + tick + ".clock", clock.now());
            }
        }
        pi("ticks.finalRows", table.rows.size());
        pi("ticks.finalCacheSize", table.cache.size);
        pi("ticks.finalClock", clock.now());
    }
}