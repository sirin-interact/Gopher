// Hash maps, tree bins, ordered maps and the java.util.Map default methods.
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.IdentityHashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.NavigableMap;
import java.util.TreeMap;
import java.util.WeakHashMap;

public class Maps {
    // Enough colliding keys to fill a table that is big enough for tree bins.
    static final int COLLIDING = 80;
    static final class MapsKey implements Comparable<MapsKey> {
        final int rank;

        MapsKey(int rank) {
            this.rank = rank;
        }

        public int hashCode() {
            return 7;
        }

        public int compareTo(MapsKey other) {
            return Integer.compare(rank, other.rank);
        }

        public String toString() {
            return "k" + rank;
        }
    }

    // Keys with the same hash but an equals method, so both bucket paths can be probed.
    static final class MapsNamed {
        final String name;

        MapsNamed(String name) {
            this.name = name;
        }

        public int hashCode() {
            return 7;
        }

        public boolean equals(Object other) {
            return other instanceof MapsNamed && name.equals(((MapsNamed) other).name);
        }

        public String toString() {
            return name;
        }
    }


    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void b(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void s(String label, Object value) {
        if (value == null) {
            System.out.println(label + ": null");
        } else {
            System.out.println(label + ": " + value);
        }
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    static void run(String label, Runnable body) {
        try {
            body.run();
        } catch (Throwable t) {
            err(label, t);
        }
    }

    public static void main(String[] args) {
        hashMap();
        collidingKeys();
        resizing();
        mapDefaults();
        computeAndMerge();
        linkedHashMaps();
        treeMaps();
        identityMaps();
        weakHashMaps();
        System.out.println("maps.done: 1");
    }

    static void hashMap() {
        Map<String, Integer> counts = new HashMap<>();
        counts.put("b", 2);
        counts.put("a", 1);
        counts.put("b", 3);
        i("hashmap.size", counts.size());
        i("hashmap.b", counts.get("b"));
        i("hashmap.missing", counts.getOrDefault("z", 0));
        s("hashmap.get.null", counts.get("zz"));
        b("hashmap.containsKey", counts.containsKey("a"));
        b("hashmap.containsValue", counts.containsValue(3));
        counts.put(null, 0);
        i("hashmap.nullKey", counts.get(null));
        i("hashmap.nullKey.size", counts.size());
        run("hashmap.nullValue", () -> s("hashmap.nullValue", counts.get(null)));
        Map<String, String> withNull = new HashMap<>();
        withNull.put("k", null);
        i("hashmap.nullValue.size", withNull.size());
        b("hashmap.nullValue.contains", withNull.containsKey("k"));
        b("hashmap.nullValue.has", withNull.containsValue(null));
        withNull.remove("k");
        i("hashmap.nullValue.removed", withNull.size());
        Map<String, Integer> table = new HashMap<>();
        table.put("one", 1);
        table.put("two", 2);
        table.put("three", 3);
        i("hashmap.table.size", table.size());
        i("hashmap.table.get", table.get("two"));
        b("hashmap.table.equals", table.equals(new HashMap<>(Map.of("one", 1, "two", 2, "three", 3))));
        i("hashmap.table.hashcode", table.hashCode() == Map.of("one", 1, "two", 2, "three", 3).hashCode() ? 1 : 0);
        i("hashmap.remove.key", table.remove("one") == null ? 1 : 0);
        i("hashmap.remove.value", table.remove("two", 2) ? 1 : 0);
        b("hashmap.remove.wrongValue", table.remove("two", 5));
        i("hashmap.remove.missing", table.remove("zz") == null ? 1 : 0);
        i("hashmap.after.removes", table.size());
        i("hashmap.replace.key", table.replace("three", 30));
        i("hashmap.replace.value", table.get("three"));
        b("hashmap.replace.conditional", table.replace("three", 3, 33));
        i("hashmap.replace.conditional.value", table.get("three"));
        b("hashmap.replace.conditional.miss", table.replace("four", 1, 4));
        b("hashmap.putIfAbsent", table.putIfAbsent("four", 4) == null);
        b("hashmap.putIfAbsent.again", table.putIfAbsent("four", 44) == null);
        i("hashmap.putIfAbsent.value", table.get("four"));
        b("hashmap.putIfAbsent.nullValue", table.putIfAbsent("five", null) == null);
        b("hashmap.putIfAbsent.nullAgain", table.putIfAbsent("five", 5) == null);
        i("hashmap.putIfAbsent.nullSize", table.get("five") == null ? 0 : 1);
        table.clear();
        i("hashmap.cleared", table.size());
        b("hashmap.cleared.empty", table.isEmpty());
        run("hashmap.empty.get", () -> s("hashmap.empty.get", table.get("a")));
        run("hashmap.empty.remove", () -> i("hashmap.empty.remove", table.remove("a") == null ? 1 : 0));
    }

    static void collidingKeys() {
        Map<MapsKey, String> collisions = new HashMap<>();
        for (int k = 0; k < COLLIDING; k++) {
            collisions.put(new MapsKey(k), "v" + k);
        }
        i("collisions.size", collisions.size());
        List<MapsKey> keys = new ArrayList<>(collisions.keySet());
        i("collisions.snapshot.count", keys.size());
        i("collisions.snapshot.first", keys.get(0).rank);
        i("collisions.snapshot.last", keys.get(keys.size() - 1).rank);
        b("collisions.ascending", ascendingCollisions(collisions));
        i("collisions.equals", collisions.equals(buildCollisions()) ? 1 : 0);
        i("collisions.remove", collisions.remove(keys.get(5)).equals("v5") ? 1 : 0);
        i("collisions.size.after", collisions.size());
        b("collisions.stillHolds", collisions.containsKey(keys.get(4)));
        StringBuilder order = new StringBuilder();
        for (MapsKey key : collisions.keySet()) {
            order.append(key.rank);
            order.append(",");
        }
        i("collisions.ordered.first", order.charAt(0) - '0');
        i("collisions.ordered.count", order.length() / 2);
        Map<MapsKey, String> same = new HashMap<>();
        same.put(new MapsKey(100), "first");
        same.put(new MapsKey(100), "second");
        i("collisions.same.size", same.size());
        Map<MapsNamed, String> named = new HashMap<>();
        named.put(new MapsNamed("a"), "first");
        named.put(new MapsNamed("a"), "second");
        i("collisions.named.size", named.size());
        s("collisions.named.value", named.get(new MapsNamed("a")));
        Map<MapsNamed, String> namedColliding = new HashMap<>();
        for (int k = 0; k < COLLIDING; k++) {
            namedColliding.put(new MapsNamed("k" + k), "v" + k);
        }
        i("collisions.namedColliding.size", namedColliding.size());
        s("collisions.namedColliding.get", namedColliding.get(new MapsNamed("k9")));
        b("collisions.namedColliding.equals", namedColliding.equals(buildNamed()));
        Map<String, String> stringHash = new HashMap<>();
        stringHash.put("Aa", "one");
        stringHash.put("aA", "two");
        i("collisions.stringHash", "Aa".hashCode() == "aA".hashCode() ? 1 : 0);
        i("collisions.stringSize", stringHash.size());
        s("collisions.stringAa", stringHash.get("Aa"));
        Map<String, String> longEqual = new HashMap<>();
        String left = repeat("ab", 4);
        String right = repeat("ab", 4);
        b("collisions.equal.strings", left.equals(right));
        longEqual.put(left, "l");
        longEqual.put(right, "r");
        i("collisions.equal.size", longEqual.size());
        s("collisions.equal.value", longEqual.get(left));
    }

    static Map<MapsNamed, String> buildNamed() {
        Map<MapsNamed, String> built = new HashMap<>();
        for (int k = 0; k < COLLIDING; k++) {
            built.put(new MapsNamed("k" + k), "v" + k);
        }
        return built;
    }

    static Map<MapsKey, String> buildCollisions() {
        Map<MapsKey, String> built = new HashMap<>();
        for (int k = 0; k < COLLIDING; k++) {
            built.put(new MapsKey(k), "v" + k);
        }
        return built;
    }

    static boolean ascendingCollisions(Map<MapsKey, String> map) {
        int previous = Integer.MIN_VALUE;
        for (MapsKey key : map.keySet()) {
            if (key.rank < previous) {
                return false;
            }
            previous = key.rank;
        }
        return true;
    }

    static String repeat(String part, int times) {
        StringBuilder out = new StringBuilder();
        for (int k = 0; k < times; k++) {
            out.append(part);
        }
        return out.toString();
    }

    static void resizing() {
        Map<Integer, String> grown = new HashMap<>();
        for (int k = 0; k < 512; k++) {
            grown.put(k, "v" + k);
        }
        i("resize.size", grown.size());
        int total = 0;
        for (Map.Entry<Integer, String> entry : grown.entrySet()) {
            total += entry.getKey();
        }
        i("resize.total", total);
        b("resize.contains", grown.containsKey(511));
        b("resize.missing", grown.containsKey(512));
        for (int k = 0; k < 512; k += 2) {
            grown.remove(k);
        }
        i("resize.after.remove", grown.size());
        int remaining = 0;
        for (Integer key : grown.keySet()) {
            remaining += key;
        }
        i("resize.remaining", remaining);
        Map<Integer, String> copy = new HashMap<>(grown);
        copy.putAll(grown);
        i("resize.putAll", copy.size());
        Map<Integer, String> small = new HashMap<>(4, 0.5f);
        for (int k = 0; k < 8; k++) {
            small.put(k * 32, "x" + k);
        }
        i("resize.small.size", small.size());
        i("resize.small.get", Integer.parseInt(small.get(96).substring(1)));
        Map<Integer, String> negated = new HashMap<>();
        for (int k = -5; k <= 5; k++) {
            negated.put(k, "v" + k);
        }
        s("resize.negative", negated.get(-3));
        i("resize.negative.size", negated.size());
        Map<Integer, Integer> collapsed = new HashMap<>();
        for (int k = 0; k < 64; k++) {
            collapsed.put(k << 24, k);
        }
        i("resize.collapsed.size", collapsed.size());
        i("resize.collapsed.get", collapsed.get(1 << 24));
        run("resize.missing", () -> s("resize.missing", collapsed.get(3)));
        Map<String, String> replaced = new HashMap<>();
        for (int k = 0; k < 100; k++) {
            replaced.put("key" + (k % 10), "old" + k);
        }
        i("resize.replaced.size", replaced.size());
        i("resize.replaced.value", Integer.parseInt(replaced.get("key3").substring(3)));
    }

    static void mapDefaults() {
        Map<String, Integer> base = new HashMap<>(Map.of("a", 1, "b", 2));
        i("defaults.size", base.size());
        i("defaults.get", base.get("a"));
        i("defaults.merge", base.merge("a", 10, Integer::sum));
        i("defaults.merge.value", base.get("a"));
        i("defaults.merge.new", base.merge("c", 5, Integer::sum));
        i("defaults.merge.size", base.size());
        run("defaults.merge.nullValue", () -> base.merge("d", null, Integer::sum));
        i("defaults.merge.nullSize", base.size());
        base.put("g", null);
        run("defaults.merge.nullDelta", () -> base.merge("g", null, Integer::sum));
        base.put("e", null);
        base.merge("e", 1, Integer::sum);
        i("defaults.merge.nullExisting", base.get("e"));
        base.putAll(Map.of("f", 6));
        i("defaults.putAll.size", base.size());
        b("defaults.toString", base.toString().contains("f=6"));
        i("defaults.forEach.count", forEachCount(base));
        int sum = 0;
        for (Map.Entry<String, Integer> entry : base.entrySet()) {
            sum += entry.getValue() == null ? 0 : entry.getValue();
        }
        i("defaults.entrySet.sum", sum);
        int keys = 0;
        for (String key : base.keySet()) {
            if (key != null) {
                keys++;
            }
        }
        i("defaults.keySet.count", keys);
        b("defaults.equals", base.equals(new HashMap<>(base)));
        List<String> sortedKeys = new ArrayList<>(base.keySet());
        Collections.sort(sortedKeys);
        s("defaults.sortedKeys", sortedKeys.toString());
        Map<String, Integer> unmodifiable = Map.of("only", 1);
        run("defaults.unmodifiable.put", () -> unmodifiable.put("two", 2));
        b("defaults.of.empty", Map.of().isEmpty());
        run("defaults.of.null", () -> Map.of("k", null));
        run("defaults.of.duplicate", () -> Map.of("k", 1, "k", 2));
        Map<String, String> copied = Map.copyOf(new HashMap<>(Map.of("a", "1", "b", "2")));
        i("defaults.copyOf.size", copied.size());
        s("defaults.copyOf.get", copied.get("b"));
        b("defaults.copyOf.equals", copied.equals(Map.of("a", "1", "b", "2")));
        Map<String, Integer> single = Map.of("k", 7);
        i("defaults.single", single.get("k"));
        b("defaults.single.missing", single.containsKey("j"));
        s("defaults.single.getOrDefault", single.getOrDefault("j", -1));
        Map<String, String> nested = new HashMap<>();
        nested.put("outer", new HashMap<>(Map.of("inner", "value")).toString());
        b("defaults.nested", nested.get("outer").contains("inner"));
        Map<String, String> values = new HashMap<>();
        values.put("a", "1");
        values.replaceAll((key, value) -> value.toUpperCase(Locale.ROOT) + key);
        s("defaults.replaceAll", values.get("a"));
        values.replaceAll((key, value) -> null);
        s("defaults.replaceAllNull", values.get("a"));
    }

    static int forEachCount(Map<String, Integer> map) {
        int[] count = {0};
        map.forEach((key, value) -> {
            count[0]++;
        });
        return count[0];
    }

    static void computeAndMerge() {
        Map<String, Integer> words = new HashMap<>();
        for (String word : new String[] {"a", "b", "a", "c", "b", "a"}) {
            words.merge(word, 1, Integer::sum);
        }
        i("compute.a", words.get("a"));
        i("compute.b", words.get("b"));
        i("compute.c", words.get("c"));
        i("compute.size", words.size());
        words.compute("a", (key, value) -> value + 100);
        i("compute.update", words.get("a"));
        words.compute("z", (key, value) -> value == null ? 9 : value + 1);
        i("compute.absent", words.get("z"));
        words.compute("b", (key, value) -> null);
        b("compute.removed", words.containsKey("b"));
        words.computeIfAbsent("n", key -> key.length() * 3);
        i("compute.computeIfAbsent", words.get("n"));
        words.computeIfAbsent("n", key -> 999);
        i("compute.computeIfAbsent.stable", words.get("n"));
        words.computeIfAbsent("m", key -> null);
        b("compute.computeIfAbsent.null", words.containsKey("m"));
        words.computeIfPresent("a", (key, value) -> value * 2);
        i("compute.computeIfPresent", words.get("a"));
        words.computeIfPresent("missing", (key, value) -> value * 2);
        b("compute.computeIfPresent.miss", words.containsKey("missing"));
        words.computeIfPresent("z", (key, value) -> null);
        b("compute.computeIfPresent.removed", words.containsKey("z"));
        Map<String, String> merged = new HashMap<>();
        merged.put("a", "x");
        merged.put("b", "y");
        merged.merge("a", "z", (left, right) -> left + right);
        s("compute.merge.remap", merged.get("a"));
        merged.merge("c", "n", (left, right) -> left + right);
        s("compute.merge.absent", merged.get("c"));
        run("compute.merge.nullValue", () -> merged.merge("d", null, (left, right) -> left + right));
        b("compute.merge.nullSize", merged.containsKey("d"));
        run("compute.merge.badRemap", () -> merged.merge("a", "q", (left, right) -> null));
        s("compute.merge.badResult", merged.get("a"));
        Map<String, List<String>> grouped = new HashMap<>();
        for (String word : new String[] {"pear", "plum", "apple"}) {
            grouped.computeIfAbsent(word.substring(0, 1), key -> new ArrayList<>()).add(word);
        }
        i("compute.grouped.size", grouped.size());
        s("compute.grouped.p", grouped.get("p"));
        s("compute.grouped.a", grouped.get("a"));
        Map<String, Integer> counts = new HashMap<>();
        counts.compute("a", (key, value) -> Integer.sum(value == null ? 0 : value, 1));
        counts.compute("a", (key, value) -> Integer.sum(value == null ? 0 : value, 1));
        i("compute.count", counts.get("a"));
        Map<String, String> nullKeys = new HashMap<>();
        nullKeys.compute(null, (key, value) -> "was " + value);
        s("compute.nullKey", nullKeys.get(null));
        nullKeys.computeIfAbsent(null, key -> "new");
        s("compute.nullKey.stable", nullKeys.get(null));
    }

    static void linkedHashMaps() {
        LinkedHashMap<String, Integer> insertion = new LinkedHashMap<>();
        insertion.put("c", 3);
        insertion.put("a", 1);
        insertion.put("b", 2);
        s("linked.insertion", insertion.toString());
        s("linked.insertion.keys", insertion.keySet().toString());
        insertion.put("a", 9);
        s("linked.insertion.replace", insertion.toString());
        LinkedHashMap<String, Integer> access = new LinkedHashMap<>(16, 0.75f, true);
        access.put("a", 1);
        access.put("b", 2);
        access.put("c", 3);
        access.get("a");
        s("linked.accessOrder.get", access.keySet().toString());
        access.put("b", 20);
        s("linked.accessOrder.put", access.keySet().toString());
        access.get("c");
        s("linked.accessOrder.after", access.keySet().toString());
        access.get("a");
        access.get("b");
        access.get("c");
        s("linked.accessOrder.cycle", access.keySet().toString());
        access.remove("a");
        s("linked.accessOrder.remove", access.keySet().toString());
        access.put("a", 1);
        s("linked.accessOrder.readd", access.keySet().toString());
        LinkedHashMap<String, String> tail = new LinkedHashMap<>();
        for (int k = 0; k < 5; k++) {
            tail.put("k" + k, "v" + k);
        }
        tail.get("k0");
        s("linked.tail.first", tail.keySet().iterator().next());
        s("linked.tail.last", lastOf(tail.keySet()));
        LinkedHashMap<String, String> evicted = new LinkedHashMap<>(4, 0.75f, false) {
            protected boolean removeEldestEntry(Map.Entry<String, String> eldest) {
                return size() > 3;
            }
        };
        for (int k = 0; k < 5; k++) {
            evicted.put("e" + k, "v" + k);
        }
        i("linked.evicted.size", evicted.size());
        s("linked.evicted.keys", evicted.keySet().toString());
        LinkedHashMap<String, String> accessLimit = new LinkedHashMap<>(4, 0.75f, true) {
            protected boolean removeEldestEntry(Map.Entry<String, String> eldest) {
                return size() > 2;
            }
        };
        accessLimit.put("x", "1");
        accessLimit.put("y", "2");
        accessLimit.put("z", "3");
        accessLimit.get("x");
        s("linked.accessLimit.keys", accessLimit.keySet().toString());
        LinkedHashMap<String, Integer> nullValues = new LinkedHashMap<>();
        nullValues.put("n", null);
        i("linked.nullValues.size", nullValues.size());
        b("linked.nullValues.contains", nullValues.containsKey("n"));
        s("linked.nullValues.first", nullValues.values().iterator().next());
    }

    static String lastOf(Iterable<String> values) {
        String last = null;
        for (String value : values) {
            last = value;
        }
        return last;
    }

    static void treeMaps() {
        NavigableMap<String, Integer> tree = new TreeMap<>();
        tree.put("m", 13);
        tree.put("a", 1);
        tree.put("s", 19);
        tree.put("e", 5);
        s("tree.keys", tree.keySet().toString());
        s("tree.firstKey", tree.firstKey());
        s("tree.lastKey", tree.lastKey());
        s("tree.lowerKey", tree.lowerKey("c"));
        s("tree.floorKey", tree.floorKey("c"));
        s("tree.ceilingKey", tree.ceilingKey("c"));
        s("tree.higherKey", tree.higherKey("c"));
        s("tree.floorKey.exact", tree.floorKey("e"));
        s("tree.ceilingKey.exact", tree.ceilingKey("e"));
        s("tree.lowerKey.exact", tree.lowerKey("e"));
        s("tree.higherKey.exact", tree.higherKey("e"));
        run("tree.lowerKey.none", () -> s("tree.lowerKey.none", tree.lowerKey("a")));
        run("tree.ceilingKey.none", () -> s("tree.ceilingKey.none", tree.ceilingKey("z")));
        s("tree.floorKey.first", tree.floorKey("a"));
        s("tree.ceilingKey.last", tree.ceilingKey("s"));
        s("tree.subMap", tree.subMap("b", "s").keySet().toString());
        s("tree.headMap", tree.headMap("e").keySet().toString());
        s("tree.tailMap", tree.tailMap("e").keySet().toString());
        s("tree.subMap.inclusive", tree.subMap("a", true, "e", true).keySet().toString());
        i("tree.subMap.size", tree.subMap("a", "s").size());
        s("tree.navigableKeySet.first", tree.navigableKeySet().first());
        s("tree.descendingKeySet", tree.descendingKeySet().toString());
        s("tree.descendingMap", tree.descendingMap().keySet().toString());
        s("tree.headMap.empty", tree.headMap("0").keySet().toString());
        s("tree.tailMap.empty", tree.tailMap("z").keySet().toString());
        s("tree.comparator.null", tree.comparator());
        NavigableMap<String, Integer> reversed = tree.descendingMap();
        s("tree.reversed.firstKey", reversed.firstKey());
        s("tree.reversed.ceilingKey", reversed.ceilingKey("c"));
        run("tree.reversed.ceilingKey.miss", () -> s("tree.reversed.miss", reversed.ceilingKey("zz")));
        TreeMap<String, Integer> mutating = new TreeMap<>(Map.of("b", 2, "a", 1));
        s("tree.mutating.subMap", mutating.subMap("a", true, "b", true).keySet().toString());
        mutating.put("c", 3);
        s("tree.mutating.afterPut", mutating.subMap("a", true, "c", true).keySet().toString());
        mutating.put("a", 11);
        s("tree.mutating.afterReplace", mutating.keySet().toString());
        s("tree.remove.first", mutating.firstKey());
        s("tree.ceilingEntry", tree.ceilingEntry("b").getValue());
        s("tree.higherEntry", tree.higherEntry("s") == null ? "none" : tree.higherEntry("s").getValue().toString());
        s("tree.firstEntry", tree.firstEntry().getValue());
        s("tree.pollFirstEntry", tree.pollFirstEntry().getValue());
        s("tree.pollLastEntry", tree.pollLastEntry().getValue());
        i("tree.afterPolls", tree.size());
        s("tree.remaining", tree.keySet().toString());
        run("tree.pollEmpty", () -> s("tree.pollEmpty", new TreeMap<String, Integer>().pollFirstEntry()));
        run("tree.firstOnEmpty", () -> s("tree.firstOnEmpty", new TreeMap<String, Integer>().firstKey()));
        TreeMap<Integer, String> numeric = new TreeMap<>();
        for (int k = 0; k < 10; k += 3) {
            numeric.put(k, "v" + k);
        }
        s("numeric.keys", numeric.keySet().toString());
        i("numeric.ceiling", numeric.ceilingKey(4));
        i("numeric.floor", numeric.floorKey(4));
        s("numeric.tailMap", numeric.tailMap(3).keySet().toString());
        TreeMap<MapsKey, String> byCompare = new TreeMap<>();
        byCompare.put(new MapsKey(3), "c");
        byCompare.put(new MapsKey(1), "a");
        byCompare.put(new MapsKey(2), "b");
        i("tree.comparable.size", byCompare.size());
        i("tree.comparable.first", byCompare.firstEntry().getKey().rank);
        s("tree.comparable.lower", byCompare.lowerKey(new MapsKey(2)));
        TreeMap<String, String> custom = new TreeMap<>(Collections.reverseOrder());
        custom.put("a", "1");
        custom.put("b", "2");
        s("tree.reverseOrder", custom.keySet().toString());
        s("tree.reverseOrder.first", custom.firstKey());
    }

    static void identityMaps() {
        Integer first = Integer.valueOf(1000);
        Integer second = Integer.valueOf(1000);
        Map<Integer, String> identity = new IdentityHashMap<>();
        identity.put(first, "same");
        identity.put(second, "other");
        i("identity.size", identity.size());
        s("identity.first", identity.get(first));
        s("identity.second", identity.get(second));
        b("identity.equals.boxed", first.equals(second));
        b("identity.identical", first == second);
        Map<Integer, String> normal = new HashMap<>();
        normal.put(first, "same");
        normal.put(second, "other");
        i("identity.hashmap.size", normal.size());
        s("identity.hashmap.value", normal.get(second));
        identity.clear();
        i("identity.cleared", identity.size());
        b("identity.cleared.empty", identity.isEmpty());
        run("identity.empty.get", () -> s("identity.empty.get", identity.get(first)));
        IdentityHashMap<String, String> strings = new IdentityHashMap<>();
        String left = new String("key");
        String right = new String("key");
        strings.put(left, "L");
        strings.put(right, "R");
        strings.put(left.intern(), "I");
        i("identity.strings.size", strings.size());
        s("identity.strings.left", strings.get(left));
        s("identity.strings.interned", strings.get(left.intern()));
        b("identity.strings.equal", left.equals(right));
        IdentityHashMap<Object, String> objects = new IdentityHashMap<>();
        Object plain = new Object();
        objects.put(plain, "value");
        s("identity.objects.get", objects.get(plain));
        objects.put(new Object(), "other");
        i("identity.objects.size", objects.size());
        IdentityHashMap<Object, String> constants = new IdentityHashMap<>();
        Object[] keys = new Object[8];
        for (int k = 0; k < 8; k++) {
            keys[k] = new Object();
            constants.put(keys[k], "v" + k);
        }
        i("identity.constants.size", constants.size());
        int total = 0;
        for (int k = 0; k < 8; k++) {
            total += Integer.parseInt(constants.get(keys[k]).substring(1));
        }
        i("identity.constants.total", total);
        constants.remove(keys[3]);
        i("identity.constants.after", constants.size());
        b("identity.constants.contains", constants.containsKey(keys[3]));
        i("identity.hashcode.differs", identity.hashCode() != normal.hashCode() ? 1 : 0);
        s("identity.nullKey", constants.get(null));
    }

    static void weakHashMaps() {
        WeakHashMap<StringBuilder, String> weak = new WeakHashMap<>();
        StringBuilder strong = new StringBuilder("keep");
        weak.put(strong, "alive");
        i("weak.size", weak.size());
        b("weak.containsKey", weak.containsKey(strong));
        s("weak.get", weak.get(strong));
        strong.append(" more");
        s("weak.get.afterChange", weak.get(strong));
        b("weak.stillPresent", weak.containsKey(strong));
        i("weak.valueAfterChange", weak.get(strong) == null ? 0 : weak.size());
        StringBuilder kept = strong;
        b("weak.strongReference", kept == strong);
        weak.clear();
        i("weak.afterClear", weak.size());
        b("weak.empty", weak.isEmpty());
        run("weak.empty.get", () -> s("weak.empty.get", weak.get(new StringBuilder("none"))));
        StringBuilder removed = new StringBuilder("gone");
        weak.put(removed, "x");
        i("weak.beforeRemove", weak.size());
        weak.remove(removed);
        i("weak.afterRemove", weak.size());
        b("weak.keyGone", weak.containsKey(removed));
        WeakHashMap<StringBuilder, String> replaced = new WeakHashMap<>();
        StringBuilder key = new StringBuilder("k");
        replaced.put(key, "old");
        replaced.put(key, "new");
        i("weak.replaced.size", replaced.size());
        s("weak.replaced.value", replaced.get(key));
        WeakHashMap<Integer, String> boxed = new WeakHashMap<>();
        boxed.put(Integer.valueOf(3000), "big");
        i("weak.boxed.size", boxed.size());
        i("weak.boxed.get", Integer.parseInt(boxed.get(Integer.valueOf(3000)) == null ? "-1" : "1"));
        boxed.put(Integer.valueOf(3000), "other");
        i("weak.boxed.sizeAfter", boxed.size());
        s("weak.boxed.valueAfter", boxed.get(Integer.valueOf(3000)));
    }
}