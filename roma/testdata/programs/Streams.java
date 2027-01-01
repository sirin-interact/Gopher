// Stream, IntStream and the collectors of the java.util.stream package.
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.Comparator;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.NoSuchElementException;
import java.util.OptionalInt;
import java.util.TreeMap;
import java.util.stream.Collector;
import java.util.stream.Collectors;
import java.util.stream.DoubleStream;
import java.util.stream.IntStream;
import java.util.stream.LongStream;
import java.util.stream.Stream;

public class Streams {
    static final class StreamsWord {
        final String text;
        final int weight;

        StreamsWord(String text, int weight) {
            this.text = text;
            this.weight = weight;
        }

        public String toString() {
            return text + weight;
        }
    }

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void i(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void l(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void d(String label, double value) {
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

    static List<String> words() {
        return new ArrayList<>(List.of("pear", "Apple", "fig", "apple", "cherry"));
    }

    public static void main(String[] args) {
        streamBasics();
        primitiveStreams();
        limitsOnInfinite();
        collectOperations();
        reduceOperations();
        gatherers();
        parallelStreams();
        System.out.println("streams.done: 1");
    }

    static void streamBasics() {
        List<String> mapped = words().stream().map(String::toUpperCase).collect(Collectors.toList());
        s("basics.map", mapped.toString());
        s("basics.map.sorted", words().stream().map(String::toUpperCase).sorted().collect(Collectors.toList()).toString());
        i("basics.filter", words().stream().filter(word -> word.length() == 5).count());
        s("basics.filter.list", words().stream().filter(word -> word.startsWith("a")).collect(Collectors.toList()).toString());
        i("basics.filter.none", words().stream().filter(word -> word.startsWith("z")).count());
        s("basics.flatMap", words().stream().flatMap(word -> Stream.of(word, word + "!")).collect(Collectors.toList()).toString());
        i("basics.distinct", words().stream().map(word -> word.charAt(0)).distinct().count());
        s("basics.distinct.list", Stream.of("a", "b", "a", "c", "b").distinct().collect(Collectors.toList()).toString());
        s("basics.sorted", Stream.of("c", "a", "b").sorted().collect(Collectors.toList()).toString());
        s("basics.sorted.reverse", Stream.of("c", "a", "b").sorted(Comparator.reverseOrder()).collect(Collectors.toList()).toString());
        i("basics.limit", Stream.of(1, 2, 3, 4, 5).limit(3).count());
        i("basics.limit.more", Stream.of(1, 2).limit(9).count());
        s("basics.skip", Stream.of(1, 2, 3, 4).skip(2).collect(Collectors.toList()).toString());
        i("basics.skip.all", Stream.of(1, 2).skip(5).count());
        i("basics.empty.count", Stream.empty().count());
        s("basics.empty.list", Stream.empty().collect(Collectors.toList()).toString());
        i("basics.single", Stream.of("only").count());
        i("basics.concat", Stream.concat(Stream.of(1, 2), Stream.of(3)).count());
        i("basics.peek.count", Stream.of(1, 2, 3).peek(value -> {
        }).count());
        l("basics.mapToLong", Stream.of("1", "22", "333").mapToLong(Long::parseLong).sum());
        l("basics.mapToInt.boxed", Stream.of(1, 2, 3).mapToInt(Integer::intValue).sum());
        i("basics.boxed.count", IntStream.of(1, 2).boxed().count());
        s("basics.of.array", Arrays.stream(new String[] {"a", "b"}).collect(Collectors.toList()).toString());
        i("basics.of.emptyArray", Arrays.stream(new String[0]).count());
        i("basics.of.nulls", Stream.of("a", null).count());
        run("basics.of.nullElement", () -> i("basics.of.nullElement", Stream.of("a", null).findFirst().orElse("x").length()));
        run("basics.sorted.null", () -> s("basics.sorted.null", Stream.of("b", null).sorted().findFirst().orElse("x")));
        s("basics.map.ints", Stream.of("a", "bb").map(word -> word.length()).collect(Collectors.toList()).toString());
        s("basics.mapObjects", Arrays.stream(new int[] {1, 2}).boxed().collect(Collectors.toList()).toString());
        i("basics.countAfterTerminal", words().stream().count());
        s("basics.toList.mutability", words().stream().collect(Collectors.toList()).getClass().getSimpleName());
        s("basics.filterChain", Stream.of(1, 2, 3, 4, 5).filter(value -> value % 2 == 0).map(value -> value * 10).sorted().collect(Collectors.toList()).toString());
        b("basics.anyMatch", words().stream().anyMatch(word -> word.length() > 8));
        b("basics.allMatch", words().stream().allMatch(word -> word.length() > 2));
        b("basics.noneMatch", words().stream().noneMatch(word -> word.startsWith("z")));
        s("basics.findFirst", Stream.of("c", "a", "b").sorted().findFirst().orElse("none"));
        s("basics.findAny.ofTwo", Stream.of("a", "b").findFirst().orElse("none"));
        b("basics.max.isPresent", Stream.of("a", "c").max(Comparator.naturalOrder()).isPresent());
        s("basics.max.orElse", Stream.of("a", "c").max(Comparator.naturalOrder()).orElse("none"));
        run("basics.max.empty", () -> s("basics.max.empty", Stream.<String>empty().max(Comparator.naturalOrder()).orElseThrow()));
        i("basics.toList.size", words().stream().collect(Collectors.toList()).size());
    }

    static void primitiveStreams() {
        l("ints.range.sum", IntStream.range(0, 10).sum());
        l("ints.rangeClosed.sum", IntStream.rangeClosed(1, 10).sum());
        i("ints.range.empty.count", IntStream.range(5, 5).count());
        l("ints.map.sum", IntStream.of(1, 2, 3).map(value -> value * value).sum());
        i("ints.filter.count", IntStream.range(0, 20).filter(value -> value % 3 == 0).count());
        s("ints.summary", IntStream.of(1, 5, 9).summaryStatistics().toString());
        d("ints.average", IntStream.of(1, 2, 3, 10).average().orElse(-1));
        i("ints.average.empty", IntStream.empty().average().isPresent() ? 1 : 0);
        i("ints.max", IntStream.of(4, 9, 2).max().orElse(0));
        i("ints.min", IntStream.of(4, 9, 2).min().orElse(0));
        OptionalInt missing = IntStream.empty().max();
        i("ints.max.missing", missing.isPresent() ? 1 : 0);
        run("ints.max.orElseThrow", () -> i("ints.max.orElseThrow", IntStream.empty().max().getAsInt()));
        s("ints.summary.empty", IntStream.empty().summaryStatistics().toString());
        d("ints.asDouble", IntStream.of(1, 2).asDoubleStream().sum());
        l("ints.asLong.sum", IntStream.of(1, 2).asLongStream().sum());
        i("ints.takingWhile", IntStream.range(1, 100).takeWhile(value -> value < 7).sum());
        i("ints.dropWhile", IntStream.range(1, 10).dropWhile(value -> value < 5).sum());
        l("longs.range.sum", LongStream.rangeClosed(1L, 10L).sum());
        d("doubles.sum", DoubleStream.of(1.5, 2.5).sum());
        d("doubles.summary.average", DoubleStream.of(2.0, 4.0).summaryStatistics().getAverage());
        d("doubles.summary.withNan", DoubleStream.of(Double.NaN, 1.0).summaryStatistics().getSum());
        i("doubles.count", DoubleStream.of(1.0, 2.0, 3.0).count());
        s("doubles.boxed", DoubleStream.of(1.0, 2.0).boxed().collect(Collectors.toList()).toString());
        d("doubles.round", IntStream.of(1, 2, 3).mapToDouble(value -> value / 2.0).sum());
        i("ints.parallel.sum", IntStream.rangeClosed(1, 100000).parallel().sum());
        l("ints.parallel.longSum", IntStream.rangeClosed(1, 100).mapToLong(value -> (long) value * value).sum());
        i("ints.parallel.count", IntStream.range(0, 50000).parallel().filter(value -> value % 2 == 0).count());
        s("ints.ascending", IntStream.range(0, 10).map(value -> 9 - value).sorted().boxed().collect(Collectors.toList()).toString());
        i("ints.distinct", IntStream.of(1, 1, 2, 2, 3).distinct().sum());
        i("ints.limit", IntStream.range(0, 100).limit(5).sum());
    }

    static void limitsOnInfinite() {
        l("infinite.iterate.sum", Stream.iterate(1L, value -> value * 2).limit(20).mapToLong(Long::longValue).sum());
        i("infinite.iterate.count", Stream.iterate(7, value -> value + 3).limit(10).count());
        s("infinite.iterate.firstTen", Stream.iterate(5, value -> value - 1).limit(6).collect(Collectors.toList()).toString());
        i("infinite.iterate.takeWhile", Stream.iterate(1, value -> value * 3).takeWhile(value -> value < 1000).count());
        i("infinite.generate.count", Stream.generate(() -> 4).limit(5).mapToInt(Integer::intValue).sum());
        i("infinite.generate.distinct", Stream.generate(() -> 4).limit(5).distinct().count());
        l("infinite.fibonacci", fibonacci(30));
        s("infinite.concat.limited", Stream.concat(Stream.of(1, 2), Stream.iterate(3, value -> value + 1)).limit(5).collect(Collectors.toList()).toString());
        i("infinite.limit.zero", Stream.iterate(1, value -> value + 1).limit(0).count());
        i("infinite.limit.beyond", Stream.iterate(1, value -> value + 1).limit(4).mapToInt(value -> value * value).sum());
        l("infinite.intStream.iterate", IntStream.iterate(1, value -> value * 2).limit(32).sum());
        s("infinite.intStream.range.limit", IntStream.iterate(10, value -> value - 1).limit(4).boxed().collect(Collectors.toList()).toString());
        d("infinite.double.average", Stream.generate(() -> 2.5).limit(4).mapToDouble(Double::doubleValue).average().orElse(-1));
        i("infinite.findFirst", Stream.iterate(2, value -> value * value).findFirst().orElse(0));
        s("infinite.dropWhile.infinite", Stream.iterate(1, value -> value + 1).dropWhile(value -> value < 5).limit(3).collect(Collectors.toList()).toString());
    }

    static long fibonacci(int limit) {
        return Stream.iterate(new long[] {0L, 1L}, pair -> new long[] {pair[1], pair[0] + pair[1]})
                .limit(limit)
                .mapToLong(pair -> pair[0])
                .sum();
    }

    static void collectOperations() {
        s("collect.toList", words().stream().collect(Collectors.toList()).toString());
        b("collect.toList.isList", words().stream().collect(Collectors.toList()) instanceof ArrayList);
        i("collect.counting", words().stream().collect(Collectors.counting()));
        l("collect.summingInt", words().stream().collect(Collectors.summingInt(String::length)));
        l("collect.summingLong", Stream.of("ab", "cde").collect(Collectors.summingLong(String::length)));
        d("collect.averagingInt", Stream.of("ab", "cde", "f").collect(Collectors.averagingInt(String::length)));
        s("collect.joining", words().stream().collect(Collectors.joining(", ")));
        s("collect.joining.delimited", Stream.of("a", "b").collect(Collectors.joining("[", "<", ">")));
        i("collect.joining.empty", Stream.<String>empty().collect(Collectors.joining(",")).length());
        s("collect.joining.upper", Stream.of("a", "b").map(String::toUpperCase).collect(Collectors.joining("-")));
        s("collect.groupingBy", groupByLength());
        s("collect.groupingBy.sorted", groupByLengthSorted());
        i("collect.groupingBy.size", groupByLength().size());
        i("collect.groupingBy.downstream", Stream.of("a", "bb", "cc", "ddd").collect(Collectors.groupingBy(String::length, Collectors.counting())).get(3).longValue());
        i("collect.groupingBy.mapping", Stream.of("a", "bb").collect(Collectors.groupingBy(String::length, Collectors.mapping(String::length, Collectors.toList()))).size());
        s("collect.groupingBy.list", Stream.of("a", "b", "cc").collect(Collectors.groupingBy(String::length)).toString());
        s("collect.groupingBy.tree", Stream.of("c", "a", "b").collect(Collectors.groupingBy(String::length, TreeMap::new, Collectors.toList())).keySet().toString());
        s("collect.partitioningBy", Stream.of("a", "bb", "c", "ddd").collect(Collectors.partitioningBy(word -> word.length() > 1)).toString());
        s("collect.partitioningBy.counting", Stream.of("a", "bb").collect(Collectors.partitioningBy(word -> word.length() > 1, Collectors.counting())).toString());
        i("collect.partitioningBy.keys", Stream.of("a").collect(Collectors.partitioningBy(word -> true)).size());
        s("collect.toMap", toMapOfLengths());
        i("collect.toMap.size", toMapOfLengths().size());
        s("collect.toMap.merged", Stream.of("a", "bb", "cc").collect(Collectors.toMap(String::length, word -> word, (left, right) -> left + "|" + right)).toString());
        run("collect.toMap.duplicate", () -> s("collect.toMap.duplicate", Stream.of("a", "bb").collect(Collectors.toMap(String::length, word -> word)).toString()));
        s("collect.toCollection", Stream.of("b", "a").collect(Collectors.toCollection(ArrayList::new)).toString());
        s("collect.toConcurrentMap", joined(Stream.of("a", "b").collect(Collectors.toConcurrentMap(word -> word, word -> word.length())).keySet()));
        i("collect.mapping", Stream.of("a", "bb").collect(Collectors.mapping(String::length, Collectors.summingInt(Integer::intValue))));
        i("collect.filtering", Stream.of("a", "bb", "ccc").collect(Collectors.filtering(word -> word.length() > 1, Collectors.counting())));
        s("collect.filtering.list", Stream.of("a", "bb").collect(Collectors.filtering(word -> word.length() > 1, Collectors.toList())).toString());
        s("collect.flatMapping", Stream.of("a", "bb").collect(Collectors.flatMapping(word -> Stream.of(word, word), Collectors.toList())).toString());
        s("collect.maxBy", Stream.of("a", "ccc", "bb").collect(Collectors.maxBy(Comparator.comparingInt(String::length))).toString());
        run("collect.maxBy.empty", () -> s("collect.maxBy.empty", Stream.<String>empty().collect(Collectors.maxBy(Comparator.naturalOrder()))));
        s("collect.reducing", Stream.of("a", "bb").collect(Collectors.reducing((left, right) -> left + right)).toString());
        s("collect.collectedAndThen", Stream.of("a", "b").collect(Collectors.collectingAndThen(Collectors.toList(), List::size)).toString());
        s("collect.teeing", Stream.of("a", "bb").collect(Collectors.teeing(
                Collectors.counting(), Collectors.toList(), (count, list) -> count + "/" + list.size())).toString());
        i("collect.teeing.total", Stream.of("a", "bb", "ccc").collect(Collectors.summingInt(String::length)));
        s("collect.ofStrings", Stream.of("a", "b").map(word -> new StreamsWord(word, word.length())).collect(Collectors.mapping(StreamsWord::toString, Collectors.toList())).toString());
        Map<Integer, String> nullValues = Stream.of("a").collect(Collectors.toMap(word -> word.length(), word -> word));
        i("collect.toMap.keys", nullValues.size());
    }

    static Map<Integer, List<String>> groupByLength() {
        return words().stream().collect(Collectors.groupingBy(String::length));
    }

    static Map<Integer, List<String>> groupByLengthSorted() {
        return words().stream().collect(Collectors.groupingBy(String::length, TreeMap::new, Collectors.toList()));
    }

    static Map<Integer, String> toMapOfLengths() {
        return Stream.of("a", "bb", "ccc").collect(Collectors.toMap(String::length, word -> word.toUpperCase(Locale.ROOT)));
    }

    static void b(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void reduceOperations() {
        i("reduce.sum", Stream.of(1, 2, 3, 4).reduce(0, Integer::sum));
        i("reduce.product", Stream.of(1, 2, 3, 4).reduce(1, (left, right) -> left * right));
        s("reduce.identity.empty", Stream.<Integer>empty().reduce(7, Integer::sum));
        s("reduce.optional", Stream.of(1, 5, 3).reduce(Integer::max).toString());
        s("reduce.optional.empty", Stream.<Integer>empty().reduce(Integer::max).toString());
        s("reduce.optional.empty.get", Stream.<Integer>empty().reduce(Integer::max));
        i("reduce.max", Stream.of(1, 9, 4).reduce(0, Integer::max));
        i("reduce.min", Stream.of(1, 9, 4).reduce(0, Integer::min));
        s("reduce.strings", Stream.of("a", "bb", "ccc").reduce("", String::concat));
        s("reduce.strings.first", Stream.of("a", "bb").reduce((left, right) -> left).toString());
        l("reduce.mapToLong", Stream.of("1", "22", "333").mapToLong(Long::parseLong).reduce(0L, Long::sum));
        i("reduce.combine", Stream.of(1, 2, 3).reduce(0, Integer::sum, Integer::sum));
        s("reduce.collect", Stream.of("a", "bb").reduce(new ArrayList<String>(), (list, word) -> {
            list.add(word);
            return list;
        }, (left, right) -> {
            left.addAll(right);
            return left;
        }).toString());
        i("reduce.countAbove", Stream.of(1, 5, 9).reduce(0, (count, value) -> value > 3 ? count + 1 : count));
        d("reduce.averageOf", Stream.of(2, 4).mapToDouble(Integer::doubleValue).reduce(0D, Double::sum) / 2);
        i("reduce.negatives", Stream.of(-3, 7, -1).reduce(0, Integer::sum));
        i("reduce.overflow", Integer.MAX_VALUE + Integer.MAX_VALUE);
        l("reduce.longOverflow", (long) Integer.MAX_VALUE * 3L);
        s("reduce.ofOne", Stream.of("only").reduce((left, right) -> left + right).toString());
        run("reduce.concat.ofOne", () -> s("reduce.concat.ofOne", Stream.of("only").reduce(String::concat).toString()));
        i("reduce.parallel", IntStream.rangeClosed(1, 10000).parallel().reduce(0, Integer::sum));
        i("reduce.parallel.combine", IntStream.rangeClosed(1, 1000).parallel().mapToObj(Integer::valueOf).reduce(0, Integer::sum, Integer::sum));
        s("reduce.parallel.collect", joined(Stream.of("d", "a", "c", "b").parallel().map(word -> word.toUpperCase(Locale.ROOT)).collect(Collectors.toList())));
        i("reduce.mapToInt.sum", Stream.of("1", "2", "3").mapToInt(Integer::parseInt).sum());
        l("reduce.mapToLong.average", Stream.of(1, 2, 3, 4).mapToLong(Integer::longValue).average().orElse(-1) > 0 ? 1 : 0);
    }

    static void gatherers() {
        s("gatherer.sum", Stream.of(1, 2, 3).collect(summing()).toString());
        s("gatherer.sum.empty", Stream.<Integer>empty().collect(summing()).toString());
        s("gatherer.toImmutable", Stream.of("b", "a").collect(Collectors.toUnmodifiableList()).toString());
        run("gatherer.immutable.add", () -> Stream.of("a").collect(Collectors.toUnmodifiableList()).add("b"));
        s("gatherer.unmodifiableSet", joined(Stream.of("b", "a", "b").collect(Collectors.toUnmodifiableSet())));
        i("gatherer.unmodifiableSet.size", Stream.of("b", "a", "b").collect(Collectors.toUnmodifiableSet()).size());
        s("gatherer.unmodifiableMap", joined(Stream.of("a", "b").collect(Collectors.toUnmodifiableMap(word -> word, word -> word.length())).keySet()));
        run("gatherer.unmodifiableMap.put", () -> Stream.of("a").collect(Collectors.toUnmodifiableMap(word -> word, word -> word.length())).put("c", 1));
        i("gatherer.toUnmodifiableList.size", Stream.of("a", "b").collect(Collectors.toUnmodifiableList()).size());
        i("gatherer.of", Stream.of(1, 2, 3).collect(Collector.of(
                () -> new int[] {0},
                (accumulator, value) -> accumulator[0] += value,
                (left, right) -> {
                    left[0] += right[0];
                    return left;
                },
                accumulator -> accumulator[0])));
        i("gatherer.of.otherStream", Stream.of(4, 5).collect(Collector.of(
                () -> new int[] {0},
                (accumulator, value) -> accumulator[0] += value,
                (left, right) -> {
                    left[0] += right[0];
                    return left;
                },
                accumulator -> accumulator[0])));
        s("gatherer.of.combiner", Stream.of(4, 5).collect(Collector.of(
                () -> new StringBuilder(),
                StringBuilder::append,
                StringBuilder::append,
                StringBuilder::toString)));
        i("gatherer.of.parallel", Stream.of(1, 2, 3, 4, 5, 6).parallel().collect(Collector.of(
                () -> new int[] {0},
                (accumulator, value) -> accumulator[0] += value,
                (left, right) -> {
                    left[0] += right[0];
                    return left;
                },
                accumulator -> accumulator[0])));
        s("gatherer.finished", Stream.of("a", "bb").collect(Collector.of(
                ArrayList::new,
                List::add,
                (left, right) -> {
                    left.addAll(right);
                    return left;
                },
                list -> list.size())));
        s("gatherer.characteristics", Collector.of(
                ArrayList::new,
                List::add,
                (left, right) -> {
                    left.addAll(right);
                    return left;
                }).characteristics().toString());
        i("gatherer.teeing.count", Stream.of("a", "bb").collect(Collectors.teeing(
                Collectors.counting(),
                Collectors.summingInt(String::length),
                (count, total) -> count.intValue() + total)));
        s("gatherer.toListUnmodifiable", Stream.of("a").collect(Collectors.toUnmodifiableList()).getClass().getSimpleName());
        i("gatherer.toList.size", Stream.of("a", "b").collect(Collectors.toList()).size());
        List<String> collected = Stream.of("a", "b").collect(Collectors.toCollection(ArrayList::new));
        collected.add("c");
        i("gatherer.mutable", collected.size());
        s("gatherer.streamOfWords", Stream.of("a", "bb").map(word -> word.toUpperCase(Locale.ROOT)).collect(Collectors.toList()).toString());
        i("gatherer.nested", Stream.of("ab", "c").collect(Collectors.groupingBy(String::length, Collectors.counting())).get(2).longValue());
    }

    static void parallelStreams() {
        List<Integer> numbers = IntStream.rangeClosed(1, 2000).boxed().collect(Collectors.toList());
        l("parallel.sum", numbers.parallelStream().mapToLong(Integer::longValue).sum());
        s("parallel.sorted", sortedSample(numbers.parallelStream().sorted().collect(Collectors.toList())));
        s("parallel.toList", firstLast(numbers.parallelStream().collect(Collectors.toList())));
        i("parallel.count", numbers.parallelStream().filter(value -> value % 7 == 0).count());
        i("parallel.reduce", numbers.parallelStream().reduce(0, Integer::sum));
        i("parallel.reduce.combine", numbers.parallelStream().reduce(0, Integer::sum, Integer::sum));
        s("parallel.forEachOrdered", orderedSample(numbers.parallelStream()));
        s("parallel.map.ordered", mappedSample(numbers.parallelStream()));
        i("parallel.flatMap", numbers.parallelStream().flatMap(value -> Stream.of(value, value)).collect(Collectors.toList()).size());
        i("parallel.distinct", IntStream.range(0, 4000).map(value -> value % 10).parallel().distinct().count());
        s("parallel.grouping", numbers.parallelStream().collect(Collectors.groupingBy(value -> value % 3, TreeMap::new, Collectors.counting())).toString());
        s("parallel.partition", numbers.parallelStream().collect(Collectors.partitioningBy(value -> value % 2 == 0, Collectors.counting())).toString());
        i("parallel.min", numbers.parallelStream().min(Integer::compare).orElse(0));
        i("parallel.max", numbers.parallelStream().max(Integer::compare).orElse(0));
        i("parallel.collect.mapping", numbers.parallelStream().collect(Collectors.mapping(value -> value * 2, Collectors.toList())).size());
        l("parallel.average", numbers.parallelStream().mapToLong(Integer::longValue).average().orElse(-1) > 0 ? 1 : 0);
        i("parallel.takeWhile", numbers.parallelStream().takeWhile(value -> value < 100).count());
        s("parallel.limit", numbers.parallelStream().limit(5).collect(Collectors.toList()).toString());
        i("parallel.nested", numbers.parallelStream().map(value -> IntStream.rangeClosed(1, value).sum()).mapToLong(Integer::longValue).sum());
        i("parallel.nestedSmall", IntStream.rangeClosed(1, 20).parallel().mapToObj(value -> IntStream.rangeClosed(1, value).sum()).mapToInt(Integer::intValue).sum());
        s("parallel.sortWords", words().parallelStream().sorted().collect(Collectors.toList()).toString());
        i("parallel.sortWords.size", words().parallelStream().sorted().collect(Collectors.toList()).size());
        s("parallel.stringConcat", Stream.of("a", "b", "c").parallel().map(word -> word.toUpperCase(Locale.ROOT)).collect(Collectors.joining(",")));
        b("parallel.allMatch", numbers.parallelStream().allMatch(value -> value > 0));
        s("parallel.sequential.fallback", numbers.stream().mapToLong(Integer::longValue).sum() == numbers.parallelStream().mapToLong(Integer::longValue).sum() ? "same" : "different");
        s("parallel.iterateLimit", Stream.iterate(1, value -> value + 1).parallel().limit(10).mapToInt(value -> value * value).sum() > 0 ? "positive" : "zero");
        l("parallel.intStream.range", IntStream.rangeClosed(1, 50000).parallel().mapToLong(value -> value).sum());
    }

    static String sortedSample(List<Integer> values) {
        return values.get(0) + "," + values.get(999) + "," + values.get(values.size() - 1);
    }

    static String firstLast(List<Integer> values) {
        return values.size() + ":" + values.get(0) + ":" + values.get(values.size() - 1);
    }

    static String orderedSample(Stream<Integer> stream) {
        StringBuilder out = new StringBuilder();
        stream.forEachOrdered(value -> {
            if (out.length() < 12) {
                out.append(value);
                out.append(",");
            }
        });
        return out.toString();
    }

    static String mappedSample(Stream<Integer> stream) {
        return stream.map(value -> value * 2).sorted().limit(4).collect(Collectors.toList()).toString();
    }

    static String joined(Collection<String> values) {
        List<String> sorted = new ArrayList<>(values);
        sorted.sort(Comparator.naturalOrder());
        return sorted.toString();
    }

    static Collector<Integer, int[], Integer> summing() {
        return Collector.of(
                () -> new int[] {0},
                (accumulator, value) -> accumulator[0] += value,
                (left, right) -> {
                    left[0] += right[0];
                    return left;
                },
                accumulator -> accumulator[0]);
    }
}