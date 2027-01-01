// Arrays.sort, Arrays.binarySearch and the parallel variants.
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Comparator;
import java.util.List;
import java.util.Locale;
import java.util.Random;

public class Sorts {
    static final class SortsEntry implements Comparable<SortsEntry> {
        final int key;
        final String tag;

        SortsEntry(int key, String tag) {
            this.key = key;
            this.tag = tag;
        }

        public int compareTo(SortsEntry other) {
            return Integer.compare(key, other.key);
        }

        public String toString() {
            return tag + key;
        }
    }

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void b(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void l(String label, long value) {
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

    static int[] seeded(int count, int bound) {
        Random random = new Random(20250102L);
        int[] values = new int[count];
        for (int k = 0; k < count; k++) {
            values[k] = random.nextInt(bound) - bound / 2;
        }
        return values;
    }

    static long checksum(int[] values) {
        long total = 0;
        for (int k = 0; k < values.length; k++) {
            total += values[k] * (k + 1L);
        }
        return total;
    }

    static boolean ascending(int[] values) {
        for (int k = 1; k < values.length; k++) {
            if (values[k - 1] > values[k]) {
                return false;
            }
        }
        return true;
    }


    public static void main(String[] args) {
        primitiveSorts();
        floatAndDouble();
        edgeCases();
        largeArrays();
        objectSorts();
        comparators();
        brokenComparators();
        binarySearch();
        parallelSorts();
        System.out.println("sorts.done: 1");
    }

    static void primitiveSorts() {
        int[] ints = {5, 2, 9, 2, -7, 0};
        Arrays.sort(ints);
        s("ints.sort", Arrays.toString(ints));
        i("ints.ascending", ascending(ints) ? 1 : 0);
        Arrays.sort(ints);
        s("ints.sort.again", Arrays.toString(ints));
        int[] empty = new int[0];
        Arrays.sort(empty);
        i("ints.empty.length", empty.length);
        int[] one = {42};
        Arrays.sort(one);
        s("ints.one", Arrays.toString(one));
        int[] equal = {3, 3, 3, 3, 3};
        Arrays.sort(equal);
        s("ints.equal", Arrays.toString(equal));
        int[] reversed = {9, 7, 5, 3, 1};
        Arrays.sort(reversed);
        s("ints.reversed", Arrays.toString(reversed));
        long[] longs = {Long.MAX_VALUE, -5L, Long.MIN_VALUE, 0L};
        Arrays.sort(longs);
        s("longs.sort", Arrays.toString(longs));
        l("longs.min", longs[0]);
        l("longs.max", longs[3]);
        short[] shorts = {Short.MAX_VALUE, (short) -3, 0, Short.MIN_VALUE};
        Arrays.sort(shorts);
        s("shorts.sort", Arrays.toString(shorts));
        char[] chars = {'z', 'A', 'é', 0, 'a'};
        Arrays.sort(chars);
        s("chars.sort", new String(chars));
        i("chars.first", chars[0]);
        i("chars.last", chars[chars.length - 1]);
        byte[] bytes = {127, -128, 0, 5, -5};
        Arrays.sort(bytes);
        s("bytes.sort", Arrays.toString(bytes));
        i("bytes.first", bytes[0]);
        byte[] bytesCopy = bytes.clone();
        Arrays.sort(bytesCopy);
        s("bytes.sort.again", Arrays.toString(bytesCopy));
        int[] ranges = {7, 1, 4, 1, 9};
        Arrays.sort(ranges, 1, 4);
        s("ranges.sort.partial", Arrays.toString(ranges));
        int[] untouched = ranges.clone();
        Arrays.sort(untouched, 3, 3);
        s("ranges.sort.empty", Arrays.toString(untouched));
        run("ranges.bad", () -> Arrays.sort(untouched, 2, 1));
        int[] withRange = {5, 3, 8, 1};
        Arrays.sort(withRange, 0, 2);
        s("ranges.sort.head", Arrays.toString(withRange));
    }

    static void floatAndDouble() {
        float[] floats = {3.5f, -1.25f, 0.0f, Float.MAX_VALUE, Float.MIN_VALUE};
        Arrays.sort(floats);
        s("floats.sort", Arrays.toString(floats));
        float[] withNaN = {Float.NaN, 1.0f, Float.NEGATIVE_INFINITY, Float.POSITIVE_INFINITY};
        Arrays.sort(withNaN);
        s("floats.nan", Arrays.toString(withNaN));
        b("floats.nan.first", withNaN[0] != withNaN[0]);
        float[] signedZero = {0.0f, -0.0f};
        Arrays.sort(signedZero);
        s("floats.signedZero", Arrays.toString(signedZero));
        i("floats.zero.compare", Float.compare(signedZero[0], signedZero[1]));
        double[] doubles = {2.5d, -0.5d, Double.MAX_VALUE, Double.MIN_VALUE};
        Arrays.sort(doubles);
        s("doubles.sort", Arrays.toString(doubles));
        double[] nanDoubles = {Double.NaN, 0.0d, Double.NEGATIVE_INFINITY};
        Arrays.sort(nanDoubles);
        s("doubles.nan", Arrays.toString(nanDoubles));
        b("doubles.nan.first", nanDoubles[0] != nanDoubles[0]);
        b("doubles.nan.last", nanDoubles[2] != nanDoubles[2]);
        double[] infinities = {Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY, 1.0d};
        Arrays.sort(infinities);
        s("doubles.infinities", Arrays.toString(infinities));
        double[] zeros = {-0.0d, 0.0d};
        Arrays.sort(zeros);
        s("doubles.zeros", Arrays.toString(zeros));
        i("doubles.zero.bitCompare", Double.compare(-0.0d, 0.0d));
        double[] many = new double[64];
        Random random = new Random(7);
        for (int k = 0; k < many.length; k++) {
            many[k] = random.nextDouble() * 100 - 50;
        }
        Arrays.sort(many);
        i("doubles.ascending", sortedDouble(many) ? 1 : 0);
        i("doubles.first", many[0] < 0 ? 1 : 0);
        i("doubles.last", many[63] > 0 ? 1 : 0);
        double[] copy = many.clone();
        Arrays.sort(copy);
        b("doubles.stable", Arrays.equals(copy, many));
    }

    static boolean sortedDouble(double[] values) {
        for (int k = 1; k < values.length; k++) {
            if (values[k - 1] > values[k]) {
                return false;
            }
        }
        return true;
    }

    static void edgeCases() {
        int[] extremes = {Integer.MAX_VALUE, Integer.MIN_VALUE, 0, -1, 1};
        Arrays.sort(extremes);
        s("extremes.sort", Arrays.toString(extremes));
        i("extremes.first", extremes[0] == Integer.MIN_VALUE ? 1 : 0);
        int sum = 0;
        for (int value : extremes) {
            sum += value;
        }
        i("extremes.sum", sum);
        int[] nearlySorted = {1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 0};
        Arrays.sort(nearlySorted);
        s("nearlySorted", Arrays.toString(nearlySorted));
        int[] reverseSorted = new int[300];
        for (int k = 0; k < reverseSorted.length; k++) {
            reverseSorted[k] = reverseSorted.length - k;
        }
        Arrays.sort(reverseSorted);
        i("reverseSorted.ascending", ascending(reverseSorted) ? 1 : 0);
        i("reverseSorted.first", reverseSorted[0]);
        i("reverseSorted.last", reverseSorted[299]);
        int[] duplicateHeavy = new int[400];
        for (int k = 0; k < duplicateHeavy.length; k++) {
            duplicateHeavy[k] = k % 3;
        }
        Arrays.sort(duplicateHeavy);
        i("duplicateHeavy.first", duplicateHeavy[0]);
        i("duplicateHeavy.middle", duplicateHeavy[200]);
        i("duplicateHeavy.last", duplicateHeavy[399]);
        int[] allSame = new int[500];
        Arrays.fill(allSame, 7);
        Arrays.sort(allSame);
        i("allSame.first", allSame[0]);
        i("allSame.last", allSame[499]);
        int[] zigzag = new int[256];
        for (int k = 0; k < zigzag.length; k++) {
            zigzag[k] = (k % 2 == 0) ? k : -k;
        }
        Arrays.sort(zigzag);
        i("zigzag.ascending", ascending(zigzag) ? 1 : 0);
        i("zigzag.first", zigzag[0]);
        l("zigzag.checksum", checksum(zigzag));
    }

    static void largeArrays() {
        int[] large = seeded(4096, 10000);
        i("large.length", large.length);
        l("large.checksum.before", checksum(large));
        Arrays.sort(large);
        b("large.ascending", ascending(large));
        l("large.checksum", checksum(large));
        i("large.first", large[0]);
        i("large.middle", large[2048]);
        i("large.last", large[4095]);
        int[] second = seeded(4096, 10000);
        Arrays.sort(second);
        b("large.deterministic", Arrays.equals(large, second));
        long[] bigLongs = new long[2048];
        for (int k = 0; k < bigLongs.length; k++) {
            bigLongs[k] = ((k * 37L) % 1000L) - 500L;
        }
        Arrays.sort(bigLongs);
        i("bigLongs.ascending", sortedLongs(bigLongs) ? 1 : 0);
        l("bigLongs.first", bigLongs[0]);
        l("bigLongs.last", bigLongs[2047]);
        int[] pattern = new int[1024];
        for (int k = 0; k < pattern.length; k++) {
            pattern[k] = (k * 7919) % 1024;
        }
        Arrays.sort(pattern);
        i("pattern.first", pattern[0]);
        i("pattern.last", pattern[1023]);
        int expected = 0;
        for (int k = 0; k < pattern.length; k++) {
            expected += pattern[k];
        }
        i("pattern.sum", expected);
        int[] sortedCopy = pattern.clone();
        Arrays.sort(sortedCopy);
        b("pattern.idempotent", Arrays.equals(sortedCopy, pattern));
    }

    static boolean sortedLongs(long[] values) {
        for (int k = 1; k < values.length; k++) {
            if (values[k - 1] > values[k]) {
                return false;
            }
        }
        return true;
    }

    static void objectSorts() {
        String[] words = {"pear", "Apple", "fig", "apple", "Cherry"};
        Arrays.sort(words);
        s("strings.sort", Arrays.toString(words));
        String[] caseSensitive = words.clone();
        Arrays.sort(caseSensitive);
        s("strings.sort.again", Arrays.toString(caseSensitive));
        String[] single = {"only"};
        Arrays.sort(single);
        s("strings.single", Arrays.toString(single));
        String[] empty = new String[0];
        Arrays.sort(empty);
        i("strings.empty", empty.length);
        Integer[] boxed = {5, 3, 9, 1, 3};
        Arrays.sort(boxed);
        s("boxed.sort", Arrays.toString(boxed));
        Integer[] descending = {5, 3, 9, 1, 3};
        Arrays.sort(descending, Comparator.reverseOrder());
        s("boxed.reverse", Arrays.toString(descending));
        Integer[] withNulls = {3, null, 1};
        Arrays.sort(withNulls, Comparator.nullsFirst(Comparator.naturalOrder()));
        s("boxed.nullsFirst", Arrays.toString(withNulls));
        Integer[] withNullsLast = {3, null, 1};
        Arrays.sort(withNullsLast, Comparator.nullsLast(Comparator.naturalOrder()));
        s("boxed.nullsLast", Arrays.toString(withNullsLast));
        Integer[] plainWithNulls = {3, null, 1};
        run("boxed.natural.null", () -> Arrays.sort(plainWithNulls));
        SortsEntry[] entries = {new SortsEntry(5, "e"), new SortsEntry(1, "a"), new SortsEntry(5, "b")};
        Arrays.sort(entries);
        s("entries.sort", Arrays.toString(entries));
        s("entries.first", entries[0]);
        s("entries.last", entries[2]);
        SortsEntry[] stable = stableEntries();
        s("entries.stable", Arrays.toString(stable));
        String[] byLength = {"ccc", "a", "bb", "b"};
        Arrays.sort(byLength, Comparator.comparingInt(String::length));
        s("strings.byLength", Arrays.toString(byLength));
        String[] byLengthThenText = {"bb", "a", "ccc", "b"};
        Arrays.sort(byLengthThenText, Comparator.comparingInt(String::length).thenComparing(Comparator.naturalOrder()));
        s("strings.byLengthThenText", Arrays.toString(byLengthThenText));
        String[] reversedLength = {"a", "bb", "ccc"};
        Arrays.sort(reversedLength, Comparator.comparingInt(String::length).reversed());
        s("strings.reversedLength", Arrays.toString(reversedLength));
        String[] byUpper = {"b", "A", "c"};
        Arrays.sort(byUpper, Comparator.comparing(word -> word.toUpperCase(Locale.ROOT)));
        s("strings.byUpper", Arrays.toString(byUpper));
        String[] naturalWithNulls = {"b", null, "a"};
        Arrays.sort(naturalWithNulls, Comparator.nullsFirst(Comparator.naturalOrder()));
        s("strings.nullsFirst", Arrays.toString(naturalWithNulls));
        List<SortsEntry> list = new ArrayList<>();
        list.add(new SortsEntry(2, "x"));
        list.add(new SortsEntry(1, "y"));
        list.sort(null);
        s("list.sort.natural", list.toString());
        List<Integer> numbers = new ArrayList<>(List.of(4, 2, 4, 1));
        numbers.sort(Comparator.reverseOrder());
        s("list.sort.reverse", numbers.toString());
        List<String> caseInsensitive = new ArrayList<>(List.of("b", "A", "a", "B"));
        caseInsensitive.sort(String.CASE_INSENSITIVE_ORDER);
        s("list.caseInsensitive", caseInsensitive.toString());
    }

    static SortsEntry[] stableEntries() {
        SortsEntry[] entries = {
            new SortsEntry(2, "a"), new SortsEntry(1, "b"), new SortsEntry(2, "c"),
            new SortsEntry(1, "d"), new SortsEntry(2, "e"), new SortsEntry(1, "f"),
        };
        Arrays.sort(entries, Comparator.comparingInt(entry -> entry.key));
        return entries;
    }

    static void comparators() {
        Comparator<SortsEntry> byKey = Comparator.comparingInt(entry -> entry.key);
        Comparator<SortsEntry> byTag = Comparator.comparing(entry -> entry.tag);
        SortsEntry[] ordered = {new SortsEntry(1, "a"), new SortsEntry(2, "b")};
        Arrays.sort(ordered, byKey.thenComparing(byTag));
        s("comparators.then", Arrays.toString(ordered));
        i("comparators.compareEqual", byKey.compare(new SortsEntry(1, "a"), new SortsEntry(1, "b")));
        b("comparators.isSorted", byKey.compare(new SortsEntry(1, "a"), new SortsEntry(2, "b")) < 0);
        b("comparators.sign", byTag.compare(new SortsEntry(1, "b"), new SortsEntry(1, "a")) > 0);
        b("comparators.equal", byTag.compare(new SortsEntry(1, "a"), new SortsEntry(1, "a")) == 0);
        s("comparators.min", Arrays.stream(new String[] {"b", "a", "c"}).min(Comparator.naturalOrder()).orElse("none"));
        String[] lengths = {"", "ab", "a", "abc"};
        Arrays.sort(lengths, Comparator.comparingInt(String::length).thenComparing(Comparator.naturalOrder()));
        s("comparators.lengths", Arrays.toString(lengths));
        Integer[] mixed = {10, 9, 100, -1};
        Arrays.sort(mixed, Comparator.comparingInt(Integer::intValue));
        s("comparators.integers", Arrays.toString(mixed));
        Comparator<String> natural = Comparator.naturalOrder();
        b("comparators.naturalOrder", natural.compare("a", "b") < 0);
        b("comparators.reverseOrder", Comparator.<String>reverseOrder().compare("a", "b") > 0);
        String[] nullsFirst = Arrays.stream(new String[] {null, "b", null}).sorted(Comparator.nullsFirst(Comparator.naturalOrder())).toArray(String[]::new);
        i("comparators.nullCount", nullsFirst[0] == null ? 1 : 0);
        SortsEntry[] reversed = {new SortsEntry(1, "a"), new SortsEntry(3, "c"), new SortsEntry(2, "b")};
        Arrays.sort(reversed, Comparator.comparingInt((SortsEntry entry) -> entry.key).reversed());
        s("comparators.reversed", Arrays.toString(reversed));
        SortsEntry[] ties = {new SortsEntry(1, "z"), new SortsEntry(1, "y"), new SortsEntry(1, "x")};
        Arrays.sort(ties, Comparator.comparingInt(entry -> entry.key));
        s("comparators.ties.kept", Arrays.toString(ties));
        s("comparators.ties.tags", tagsOf(ties));
    }

    static String tagsOf(SortsEntry[] entries) {
        StringBuilder out = new StringBuilder();
        for (SortsEntry entry : entries) {
            out.append(entry.tag);
        }
        return out.toString();
    }

    static void brokenComparators() {
        SortsEntry[] broken = {
            new SortsEntry(3, "a"), new SortsEntry(1, "b"), new SortsEntry(2, "c"),
            new SortsEntry(3, "d"), new SortsEntry(1, "e"), new SortsEntry(2, "f"),
            new SortsEntry(3, "g"), new SortsEntry(1, "h"),
        };
        Comparator<SortsEntry> inconsistent = (left, right) -> (left.key - right.key) * 3;
        run("broken.inconsistent", () -> Arrays.sort(broken, inconsistent));
        s("broken.inconsistent.result", tagsOf(broken));
        SortsEntry[] notTransitive = {
            new SortsEntry(1, "a"), new SortsEntry(2, "b"), new SortsEntry(3, "c"),
            new SortsEntry(2, "d"), new SortsEntry(1, "e"),
        };
        run("broken.notTransitive", () -> Arrays.sort(notTransitive, (left, right) -> {
            if (left.key == 2) {
                return right.key - left.key;
            }
            return left.key - right.key;
        }));
        s("broken.notTransitive.result", tagsOf(notTransitive));
        SortsEntry[] symmetric = {new SortsEntry(1, "a"), new SortsEntry(1, "b"), new SortsEntry(2, "c")};
        run("broken.symmetric", () -> Arrays.sort(symmetric, (left, right) -> left.key - right.key));
        s("broken.symmetric.result", tagsOf(symmetric));
        List<SortsEntry> list = new ArrayList<>(Arrays.asList(
            new SortsEntry(1, "a"), new SortsEntry(2, "b"), new SortsEntry(1, "c"),
            new SortsEntry(3, "d"), new SortsEntry(2, "e"), new SortsEntry(1, "f")));
        run("broken.timsort", () -> list.sort((left, right) -> {
            int diff = left.key - right.key;
            return diff == 0 ? right.tag.compareTo(left.tag) : -diff;
        }));
        s("broken.timsort.result", list.toString());
        SortsEntry[] selfCompare = {new SortsEntry(1, "a"), new SortsEntry(2, "b")};
        run("broken.sign", () -> Arrays.sort(selfCompare, (left, right) -> left.key > right.key ? 1 : -1));
        s("broken.sign.result", tagsOf(selfCompare));
        Integer[] badBoxed = {3, 1, 2};
        run("broken.boxed", () -> Arrays.sort(badBoxed, (left, right) -> Integer.compare(right, left)));
        s("broken.boxed.result", Arrays.toString(badBoxed));
        String[] withNullComparator = {"b", "a", null};
        run("broken.nullComparator", () -> Arrays.sort(withNullComparator, (left, right) -> left.compareTo(right)));
        s("broken.nullComparator.result", Arrays.toString(withNullComparator));
    }

    static void binarySearch() {
        int[] sorted = {-9, -3, 0, 4, 4, 4, 11, 27};
        i("search.hit", Arrays.binarySearch(sorted, 4));
        i("search.hit.first", Arrays.binarySearch(sorted, -9));
        i("search.hit.last", Arrays.binarySearch(sorted, 27));
        i("search.miss", Arrays.binarySearch(sorted, 5));
        i("search.miss.low", Arrays.binarySearch(sorted, -100));
        i("search.miss.high", Arrays.binarySearch(sorted, 100));
        i("search.insertionPoint", -(Arrays.binarySearch(sorted, 5) + 1));
        i("search.low.insertionPoint", -(Arrays.binarySearch(sorted, -100) + 1));
        i("search.range", Arrays.binarySearch(sorted, 4, 6, 4));
        i("search.range.miss", Arrays.binarySearch(sorted, 4, 6, 5));
        i("search.range.empty", Arrays.binarySearch(sorted, 2, 2, 0));
        run("search.range.bad", () -> i("search.range.bad", Arrays.binarySearch(sorted, 5, 3, 0)));
        i("search.range.keyOut", Arrays.binarySearch(sorted, 0, 2, 30));
        run("search.unsorted", () -> i("search.unsorted", Arrays.binarySearch(new int[] {5, 1, 9}, 1)));
        int[] single = {7};
        i("search.single.hit", Arrays.binarySearch(single, 7));
        i("search.single.miss", Arrays.binarySearch(single, 8));
        int[] empty = new int[0];
        i("search.empty", Arrays.binarySearch(empty, 0));
        String[] words = {"a", "b", "d", "e"};
        i("search.string.hit", Arrays.binarySearch(words, "d"));
        i("search.string.miss", Arrays.binarySearch(words, "c"));
        String[] emptyWords = new String[0];
        i("search.string.empty", Arrays.binarySearch(emptyWords, "a"));
        run("search.string.null", () -> i("search.string.null", Arrays.binarySearch(words, null)));
        Integer[] boxed = {1, 3, 5, 7};
        i("search.boxed.hit", Arrays.binarySearch(boxed, 5));
        i("search.boxed.miss", Arrays.binarySearch(boxed, 4));
        Integer[] boxedNulls = {1, null, 5};
        i("search.boxed.comparator", Arrays.binarySearch(boxedNulls, 3, Comparator.nullsFirst(Comparator.naturalOrder())));
        i("search.boxed.comparator.miss", Arrays.binarySearch(boxedNulls, 0, Comparator.nullsFirst(Comparator.naturalOrder())));
        run("search.boxed.nullKey", () -> i("search.boxed.nullKey", Arrays.binarySearch(boxed, null)));
        int[] duplicates = {2, 2, 2, 2, 2};
        int found = Arrays.binarySearch(duplicates, 2);
        i("search.duplicates.inRange", found >= 0 && found < 5 ? 1 : 0);
        int[] large = seeded(2000, 40000);
        Arrays.sort(large);
        i("search.large.first", Arrays.binarySearch(large, large[0]));
        i("search.large.last", Arrays.binarySearch(large, large[large.length - 1]));
        i("search.large.miss", -(Arrays.binarySearch(large, large[large.length - 1] + 1) + 1));
        long[] longs = {1L, 3L, 5L};
        i("search.longs.hit", Arrays.binarySearch(longs, 3L));
        double[] doubles = {1.5d, 2.5d, 3.5d};
        i("search.doubles.hit", Arrays.binarySearch(doubles, 2.5d));
        i("search.doubles.miss", Arrays.binarySearch(doubles, 2.4d));
    }

    static void parallelSorts() {
        int[] large = seeded(20000, 100000);
        l("parallel.checksum.before", checksum(large));
        Arrays.parallelSort(large);
        b("parallel.ascending", ascending(large));
        l("parallel.checksum", checksum(large));
        i("parallel.first", large[0]);
        i("parallel.last", large[19999]);
        int[] again = seeded(20000, 100000);
        Arrays.parallelSort(again);
        b("parallel.deterministic", Arrays.equals(large, again));
        int[] ranged = seeded(5000, 1000);
        Arrays.parallelSort(ranged, 100, 4000);
        i("parallel.range.ascending", ascendingRange(ranged, 100, 4000) ? 1 : 0);
        i("parallel.range.head", ranged[0] <= ranged[100] ? 1 : 0);
        i("parallel.range.tail", ranged[3999] <= ranged[4999] ? 1 : 0);
        long[] bigLongs = new long[10000];
        for (int k = 0; k < bigLongs.length; k++) {
            bigLongs[k] = ((k * 61L) % 5000L) - 2500L;
        }
        Arrays.parallelSort(bigLongs);
        i("parallel.longs.ascending", sortedLongs(bigLongs) ? 1 : 0);
        l("parallel.longs.first", bigLongs[0]);
        l("parallel.longs.last", bigLongs[9999]);
        double[] doubles = new double[1000];
        Random random = new Random(11);
        for (int k = 0; k < doubles.length; k++) {
            doubles[k] = random.nextDouble();
        }
        Arrays.parallelSort(doubles);
        i("parallel.doubles.ascending", sortedDouble(doubles) ? 1 : 0);
        i("parallel.doubles.first", doubles[0] < 0.5 ? 1 : 0);
        int[] tiny = {3, 1, 2};
        Arrays.parallelSort(tiny);
        s("parallel.tiny", Arrays.toString(tiny));
        int[] one = {9};
        Arrays.parallelSort(one);
        i("parallel.one", one[0]);
        String[] words = {"pear", "apple", "fig", "banana"};
        Arrays.parallelSort(words);
        s("parallel.strings", Arrays.toString(words));
        Integer[] boxed = {5, 3, 9, 1};
        Arrays.parallelSort(boxed, Comparator.reverseOrder());
        s("parallel.boxed.reverse", Arrays.toString(boxed));
        Integer[] boxedNulls = {5, null, 1};
        Arrays.parallelSort(boxedNulls, Comparator.nullsFirst(Comparator.naturalOrder()));
        s("parallel.boxed.nulls", Arrays.toString(boxedNulls));
        SortsEntry[] entries = {new SortsEntry(3, "a"), new SortsEntry(1, "b"), new SortsEntry(2, "c")};
        Arrays.parallelSort(entries, Comparator.comparingInt(entry -> entry.key));
        s("parallel.entries", Arrays.toString(entries));
        int[] sortedInput = {1, 2, 3, 4, 5};
        Arrays.parallelSort(sortedInput);
        s("parallel.alreadySorted", Arrays.toString(sortedInput));
        int[] reverseInput = {5, 4, 3, 2, 1};
        Arrays.parallelSort(reverseInput);
        s("parallel.reverseSorted", Arrays.toString(reverseInput));
    }

    static boolean ascendingRange(int[] values, int from, int to) {
        for (int k = from + 1; k < to; k++) {
            if (values[k - 1] > values[k]) {
                return false;
            }
        }
        return true;
    }
}