package gopher.command;

import com.google.common.collect.Range;
import java.util.function.Function;

/** Ranges as commands write them: 5, 1..5, ..5 and 1.. */
final class Ranges {
    private static final String DOTS = "..";

    private Ranges() {}

    static Range<Integer> integers(String text) {
        return parse(text, Integer::valueOf);
    }

    static Range<Double> doubles(String text) {
        return parse(text, Double::valueOf);
    }

    private static <T extends Comparable<?>> Range<T> parse(String text, Function<String, T> number) {
        int dots = text.indexOf(DOTS);
        if (dots < 0) {
            return Range.singleton(number.apply(text));
        }
        String from = text.substring(0, dots);
        String to = text.substring(dots + DOTS.length());
        if (from.isEmpty() && to.isEmpty()) {
            throw new IllegalArgumentException("Expected value or range of values");
        }
        if (from.isEmpty()) {
            return Range.atMost(number.apply(to));
        }
        return to.isEmpty() ? Range.atLeast(number.apply(from)) : Range.closed(number.apply(from), number.apply(to));
    }
}
