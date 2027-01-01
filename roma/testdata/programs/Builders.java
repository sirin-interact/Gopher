// Builders: StringBuilder and StringBuffer with insert, delete and reverse
// over surrogates, append of every type, and string concatenation.
import java.util.Locale;

public class Builders {

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    static void tryIt(String label, java.util.function.Supplier<Object> body) {
        try {
            s(label, body.get());
        } catch (Throwable t) {
            err(label, t);
        }
    }

    static String units(StringBuilder sb) {
        int[] values = new int[sb.length()];
        for (int i = 0; i < sb.length(); i++) {
            values[i] = sb.charAt(i);
        }
        return sb.length() + ":" + java.util.Arrays.toString(values);
    }

    /** A value whose text is fixed, so concatenation prints the same everywhere. */
    static final class BuildersValue {
        @Override
        public String toString() {
            return "BuildersValue";
        }
    }

    static int sideEffect(String name, int value) {
        System.out.println("order: " + name);
        return value;
    }

    public static void main(String[] args) {
        basics();
        appends();
        appendsWithOffsets();
        inserts();
        deletes();
        reverses();
        buffers();
        growth();
        concatenation();
        evaluationOrder();
    }

    static void basics() {
        StringBuilder sb = new StringBuilder();
        s("empty.length", sb.length());
        s("empty.capacity", sb.capacity());
        s("empty.toString", sb.toString().isEmpty());
        s("empty.isEmpty", sb.length() == 0);
        StringBuilder fromText = new StringBuilder("abc");
        s("fromText.length", fromText.length());
        s("fromText.capacity", fromText.capacity());
        s("fromText.toString", fromText.toString());
        s("fromText.charAt", fromText.charAt(1));
        s("fromText.indexOf", fromText.indexOf("b"));
        s("fromText.indexOf.missing", fromText.indexOf("z"));
        s("fromText.lastIndexOf", fromText.lastIndexOf("c"));
        s("fromText.lastIndexOf.none", fromText.lastIndexOf("z", 2));
        s("fromText.substring", fromText.substring(1));
        s("fromText.subSequence", fromText.subSequence(0, 2).toString());
        s("fromText.subSequence.equals", fromText.subSequence(0, 2).equals("ab"));
        s("fromText.isEmpty", fromText.length() == 0);
        StringBuilder copy = new StringBuilder(fromText);
        s("copy.toString", copy.toString());
        s("copy.equals.text", copy.toString().equals(fromText.toString()));
        s("copy.append", copy.append('!').toString());
        s("original.unchanged", fromText.toString());
        StringBuilder mutated = new StringBuilder("abc");
        mutated.setCharAt(0, 'X');
        s("setChar", mutated.toString());
        s("toString.isStable", new StringBuilder("ab").append("cd").toString());
        s("charAt.negative", tryCatch(() -> new StringBuilder("ab").charAt(-1)));
        s("charAt.past", tryCatch(() -> new StringBuilder("ab").charAt(2)));
        s("charAt.empty", tryCatch(() -> new StringBuilder().charAt(0)));
        s("substring.bad", tryCatch(() -> new StringBuilder("ab").substring(3)));
        StringBuilder grown = new StringBuilder("ab");
        grown.setLength(4);
        s("setLength.grow", grown.length());
        s("setLength.grow.chars", units(grown));
        StringBuilder shrunk = new StringBuilder("abcd");
        shrunk.setLength(2);
        s("setLength.shrink", shrunk.toString());
        StringBuilder cleared = new StringBuilder("abcd");
        cleared.setLength(0);
        s("setLength.zero", cleared.length());
        s("setLength.negative", tryCatch(() -> {
            StringBuilder negative = new StringBuilder("ab");
            negative.setLength(-1);
            return negative.length();
        }));
        s("deleteCharAt.past", tryCatch(() -> {
            StringBuilder past = new StringBuilder("ab");
            past.deleteCharAt(2);
            return past.length();
        }));
        s("chained", new StringBuilder().append("a").append(1).append(true).toString());
    }

    static String tryCatch(java.util.function.Supplier<Object> body) {
        try {
            return String.valueOf(body.get());
        } catch (Throwable t) {
            return t.getClass().getSimpleName() + " " + t.getMessage();
        }
    }

    static void appends() {
        s("append.bool", new StringBuilder().append(true).append(false).toString());
        s("append.char", new StringBuilder().append('x').toString());
        s("append.int", new StringBuilder().append(42).append(-7).toString());
        s("append.int.min", new StringBuilder().append(Integer.MIN_VALUE).toString());
        s("append.long", new StringBuilder().append(Long.MAX_VALUE).append(Long.MIN_VALUE).toString());
        s("append.float", new StringBuilder().append(1.5f).append(Float.NaN).append(Float.NEGATIVE_INFINITY).toString());
        s("append.double", new StringBuilder().append(-0.0d).append(Double.NaN).toString());
        s("append.float.negzero", new StringBuilder().append(-0.0f).toString());
        s("append.string", new StringBuilder().append("text").toString());
        s("append.string.null", new StringBuilder().append((String) null).toString());
        s("append.chars", new StringBuilder().append("ab".toCharArray()).toString());
        s("append.chars.null", tryCatch(() -> new StringBuilder().append((char[]) null)));
        s("append.object", new StringBuilder().append(new BuildersValue()).toString());
        s("append.object.null", new StringBuilder().append((Object) null).toString());
        s("append.int.object", new StringBuilder().append((Object) Integer.valueOf(5)).toString());
        s("append.builder", new StringBuilder().append(new StringBuilder("inner")).toString());
        s("append.builder.null", tryCatch(() -> new StringBuilder().append((StringBuilder) null)));
        s("append.buffer", new StringBuilder().append(new StringBuffer("buf")).toString());
        s("append.charSequence", new StringBuilder().append((CharSequence) "seq").toString());
        s("append.charSequence.null", new StringBuilder().append((CharSequence) null).toString());
        s("append.returned", new StringBuilder().append("a").append("b").length());
        s("append.self", new StringBuilder("ab").append(new StringBuilder("ab")).toString());
        s("append.empty", new StringBuilder("ab").append("").toString());
        s("append.empty.string", new StringBuilder().append("").length());
        s("append.empty.builder", new StringBuilder("x").append(new StringBuilder()).toString());
        s("append.surrogates", new StringBuilder().append("\ud83d\ude00").toString().length());
        s("append.nul", units(new StringBuilder().append('a').append('\u0000')));
        s("append.unicode", new StringBuilder().append("caf\u00e9").toString());
        s("append.double.round", new StringBuilder().append(0.1d + 0.2d).toString());
        s("append.float.round", new StringBuilder().append(0.1f + 0.2f).toString());
        s("append.int.overflow", new StringBuilder().append(Integer.MAX_VALUE + 1L).toString());
        s("append.chain", new StringBuilder().append(1).append(2)
                .append(3).append('4').toString());
    }

    static void appendsWithOffsets() {
        s("append.chars.range", new StringBuilder().append("abcde".toCharArray(), 1, 3).toString());
        s("append.chars.zero", new StringBuilder().append("abc".toCharArray(), 0, 0).toString());
        s("append.chars.whole", new StringBuilder().append("abc".toCharArray(), 0, 3).toString());
        s("append.chars.past", tryCatch(() ->
                new StringBuilder().append("abc".toCharArray(), 2, 3)));
        s("append.chars.negative", tryCatch(() ->
                new StringBuilder().append("abc".toCharArray(), -1, 2)));
        s("append.chars.overrun", tryCatch(() ->
                new StringBuilder().append("abc".toCharArray(), 1, 5)));
        s("append.string.range", new StringBuilder().append("abcde", 2, 4).toString());
        s("append.string.range.empty", new StringBuilder().append("abc", 1, 1).toString());
        s("append.string.range.past", tryCatch(() ->
                new StringBuilder().append("abc", 1, 9)));
        s("append.string.range.negative", tryCatch(() ->
                new StringBuilder().append("abc", -1, 2)));
        s("append.string.null.range", tryCatch(() ->
                new StringBuilder().append((String) null, 0, 1)));
        s("append.builder.range", new StringBuilder()
                .append(new StringBuilder("hello"), 1, 3).toString());
        s("append.buffer.range", new StringBuilder()
                .append(new StringBuffer("hello"), 0, 2).toString());
        s("append.charSequence.range", new StringBuilder()
                .append((CharSequence) "hello", 1, 2).toString());
        s("append.surrogates.range", new StringBuilder()
                .append("\ud83d\ude00x".toCharArray(), 1, 2).length());
    }

    static void inserts() {
        s("insert.begin", new StringBuilder("bc").insert(0, 'a').toString());
        s("insert.middle", new StringBuilder("ac").insert(1, 'b').toString());
        s("insert.end", new StringBuilder("ab").insert(2, 'c').toString());
        s("insert.empty", new StringBuilder().insert(0, 'a').toString());
        s("insert.beyond", tryCatch(() -> new StringBuilder("ab").insert(3, 'c')));
        s("insert.negative", tryCatch(() -> new StringBuilder("ab").insert(-1, 'c')));
        s("insert.string", new StringBuilder("ac").insert(1, "bb").toString());
        s("insert.string.null", new StringBuilder("ac").insert(1, (String) null).toString());
        s("insert.int", new StringBuilder().insert(0, 7).toString());
        s("insert.double", new StringBuilder().insert(0, -0.0d).toString());
        s("insert.builder", new StringBuilder("ad").insert(1, new StringBuilder("bc")).toString());
        s("insert.builder.self", new StringBuilder("ab").insert(0, new StringBuilder("ab")).toString());
        s("insert.chars", new StringBuilder("ad").insert(1, "bc".toCharArray()).toString());
        s("insert.chars.range", new StringBuilder("ae").insert(1, "bcd".toCharArray(), 1, 2).toString());
        s("insert.chars.past", tryCatch(() ->
                new StringBuilder("a").insert(1, "bcd".toCharArray(), 2, 9)));
        s("insert.string.range", new StringBuilder("ae").insert(1, "bcde", 1, 2).toString());
        s("insert.object", new StringBuilder("ad").insert(1, new BuildersValue()).toString());
        s("insert.chain", new StringBuilder().insert(0, "c").insert(0, "b").insert(0, "a").toString());
        s("insert.surrogate", new StringBuilder("a").insert(1, "\ud83d\ude00").toString().length());
        s("insert.length.after", new StringBuilder("abc").insert(3, '!').length());
        s("insert.grows", new StringBuilder("abc").insert(3, "defgh").toString());
    }

    static void deletes() {
        s("delete.first", new StringBuilder("abc").delete(0, 1).toString());
        s("delete.middle", new StringBuilder("abc").delete(1, 2).toString());
        s("delete.last", new StringBuilder("abc").delete(2, 3).toString());
        s("delete.none", new StringBuilder("abc").delete(1, 1).toString());
        s("delete.all", new StringBuilder("abc").delete(0, 3).length());
        s("delete.reversed", tryCatch(() -> new StringBuilder("abc").delete(2, 1)));
        s("delete.past", tryCatch(() -> new StringBuilder("abc").delete(1, 9)));
        s("delete.negative", tryCatch(() -> new StringBuilder("abc").delete(-1, 2)));
        s("deleteCharAt", new StringBuilder("abc").deleteCharAt(1).toString());
        s("deleteCharAt.last", new StringBuilder("abc").deleteCharAt(2).toString());
        s("deleteCharAt.past", tryCatch(() -> new StringBuilder("abc").deleteCharAt(3)));
        s("deleteCharAt.negative", tryCatch(() -> new StringBuilder("abc").deleteCharAt(-1)));
        s("delete.empty", tryCatch(() -> new StringBuilder().delete(0, 1)));
        s("delete.chain", new StringBuilder("abcdef").delete(0, 2).delete(2, 3).toString());
        s("delete.surrogates", units(
                new StringBuilder("a\ud83d\ude00b").delete(1, 2)));
        s("delete.surrogate.pair", units(
                new StringBuilder("a\ud83d\ude00b").delete(1, 3)));
        s("delete.nul", units(new StringBuilder("a\u0000b").delete(1, 2)));
    }

    static void reverses() {
        s("reverse.plain", new StringBuilder("abc").reverse().toString());
        s("reverse.empty", new StringBuilder().reverse().length());
        s("reverse.single", new StringBuilder("a").reverse().toString());
        s("reverse.palindrome", new StringBuilder("abba").reverse().toString());
        s("reverse.chars", units(new StringBuilder("ab").reverse()));
        s("reverse.nul", units(new StringBuilder("a\u0000").reverse()));
        s("reverse.surrogate", units(
                new StringBuilder("a\ud83d\ude00").reverse()));
        s("reverse.surrogate.length",
                new StringBuilder("a\ud83d\ude00").reverse().toString().length());
        s("reverse.pair", units(new StringBuilder("\ud83d\ude00a").reverse()));
        s("reverse.pair.codePoint", new StringBuilder("\ud83d\ude00a").reverse()
                .codePointCount(0, 3));
        s("reverse.lone.high", units(new StringBuilder("\ud800").reverse()));
        s("reverse.latin", new StringBuilder("caf\u00e9").reverse().toString());
        s("reverse.twice", new StringBuilder("abc").reverse().reverse().toString());
        s("reverse.returned", new StringBuilder("ab").reverse().length());
        s("reverse.after.append", new StringBuilder("ab").reverse().append("cd").toString());
        s("reverse.mixed", units(
                new StringBuilder("a\ud834\udd1eb").reverse()));
        s("reverse.codePoints", new StringBuilder("\ud834\udd1eb").reverse().chars().sum());
    }

    static void buffers() {
        StringBuffer sb = new StringBuffer();
        sb.append("ab");
        s("buffer.toString", sb.toString());
        s("buffer.length", sb.length());
        s("buffer.capacity", sb.capacity());
        sb.insert(2, 'c');
        s("buffer.insert", sb.toString());
        sb.deleteCharAt(0);
        s("buffer.delete", sb.toString());
        s("buffer.reverse", sb.reverse().toString());
        s("buffer.append.all", sb.append(1).append('x').append(true).append(2.5).toString());
        s("buffer.append.null", new StringBuffer().append((String) null).toString());
        StringBuffer shortened = new StringBuffer("abcd");
        shortened.setLength(2);
        s("buffer.setLength", shortened.toString());
        s("buffer.chars.range", new StringBuffer().append("abc", 1, 2).toString());
        s("buffer.substring", new StringBuffer("abcd").substring(1).toString());
        s("buffer.charAt", new StringBuffer("ab").charAt(1));
        s("buffer.indexOf", new StringBuffer("abc").indexOf("c"));
        s("buffer.capacity.text", new StringBuffer("ab").capacity());
        StringBuffer trim = new StringBuffer("hello");
        trim.trimToSize();
        s("buffer.trimToSize", trim.capacity());
        s("buffer.equals", new StringBuffer("ab").toString().equals(new StringBuilder("ab").toString()));
        s("buffer.append.builder", new StringBuffer().append(new StringBuilder("inner")).toString());
        s("buffer.synchronized.chars", units(new StringBuilder(new StringBuffer("ab").reverse())));
    }

    static void growth() {
        StringBuilder sb = new StringBuilder();
        s("growth.initial", sb.capacity());
        sb.append("0123456789abcdef");
        s("growth.exact", sb.length() + "/" + sb.capacity());
        sb.append('g');
        s("growth.after.over", sb.length() + "/" + sb.capacity());
        StringBuilder sized = new StringBuilder(10);
        s("growth.sized", sized.capacity());
        s("growth.negative.initial", tryCatch(() -> new StringBuilder(-1).capacity()));
        StringBuilder text = new StringBuilder("abc");
        s("growth.text.initial", text.capacity());
        text.ensureCapacity(100);
        s("growth.ensure", text.capacity());
        text.trimToSize();
        s("growth.trimmed", text.capacity());
        StringBuilder zero = new StringBuilder(0);
        s("growth.zero", zero.capacity());
        StringBuilder fromArray = new StringBuilder(new String("abc".toCharArray()));
        s("growth.array", fromArray.toString() + "/" + fromArray.capacity());
        StringBuilder many = new StringBuilder();
        for (int i = 0; i < 20; i++) {
            many.append(i);
        }
        s("growth.many.length", many.length());
        s("growth.many.capacity", many.capacity() >= many.length());
        s("growth.many.text", many.toString());
        StringBuilder reset = new StringBuilder("long text");
        reset.setLength(0);
        reset.append("fresh");
        s("growth.reset", reset.toString() + "/" + reset.length());
        StringBuilder reused = new StringBuilder("old");
        reused.setLength(0);
        s("growth.reused.length", reused.length());
        s("growth.reused.capacity", reused.capacity() >= 3);
    }

    static void concatenation() {
        String nullText = null;
        int number = 7;
        long wide = Long.MIN_VALUE;
        float half = 1.5f;
        double zero = -0.0d;
        double nan = Double.NaN;
        boolean flag = false;
        char letter = 'q';
        char[] letters = { 'a', 'b' };
        Object value = new BuildersValue();
        s("concat.plain", "x" + number);
        s("concat.left", number + "x");
        s("concat.empty", "" + number + 1);
        s("concat.sum.then", 1 + 2 + "");
        s("concat.then.sum", "" + 1 + 2);
        s("concat.null", "" + nullText);
        s("concat.null.string", "v=" + nullText);
        s("concat.null.object", "v=" + (Object) nullText);
        s("concat.value", "" + value);
        s("concat.chars", "" + letters);
        s("concat.chars.empty", "" + new char[0]);
        s("concat.wide", "" + wide);
        s("concat.half", "" + half);
        s("concat.zero", "" + zero);
        s("concat.nan", "" + nan);
        s("concat.flag", "" + flag);
        s("concat.char", "" + letter);
        s("concat.char.number", "" + ('a' + 1));
        s("concat.char.string", "a" + 'b');
        s("concat.builder", "" + new StringBuilder("built"));
        s("concat.builder.null", "" + (StringBuilder) null);
        s("concat.buffer", "" + new StringBuffer("buffered"));
        s("concat.charSequence", "" + (CharSequence) "seq");
        s("concat.int.object", "" + (Object) 5);
        s("concat.mixed", "a" + 1 + true + 'c' + nullText);
        s("concat.parenthesised", "a" + (1 + 2));
        s("concat.parenthesised.bool", "a" + (true && flag));
        s("concat.double.expression", "" + (0.1d + 0.2d));
        s("concat.float.expression", "" + (0.1f + 0.2f));
        s("concat.latin", "caf\u00e9" + "!");
        s("concat.surrogates", "\ud83d\ude00" + "x");
        s("concat.surrogates.length", ("\ud83d\ude00" + "x").length());
        s("concat.nul", ("a" + '\u0000' + "b").length());
        s("concat.equals", ("a" + 1).equals("a1"));
        s("concat.hashCode", ("ab").hashCode() == ("a" + "b").hashCode());
        StringBuilder loop = new StringBuilder();
        for (int i = 0; i < 5; i++) {
            loop = loop.append(i);
        }
        s("concat.loop", loop.toString());
        StringBuilder accumulate = new StringBuilder();
        for (int i = 0; i < 5; i++) {
            accumulate.append(i).append(',');
        }
        s("concat.accumulate", accumulate.toString());
        s("concat.appended", accumulate.append("end").toString());
        s("concat.truncated", accumulate.substring(0, 3));
        s("concat.concat", "a".concat("b").concat("c"));
        s("concat.concat.empty", "a".concat(""));
        s("concat.valueOf", String.valueOf("v" + 1));
        s("concat.formatted", String.format(Locale.ROOT, "%s%d", "v", 2));
    }

    static void evaluationOrder() {
        s("order.simple", "a" + sideEffect("left", 1) + "b");
        s("order.left", sideEffect("a", 1) + "b" + sideEffect("b", 2));
        s("order.mixed", 1 + sideEffect("mid", 2) + "");
        s("order.mixed.right", "" + 1 + sideEffect("mid2", 2));
        s("order.builder", new StringBuilder("x").append(sideEffect("append", 3)).toString());
        s("order.insert", new StringBuilder("yz").insert(1, sideEffect("insert", 4)).toString());
        s("order.concat", ("a".concat("b" + sideEffect("concat", 0)) + "c"));
        s("order.chain", sideEffect("first", 1) + sideEffect("second", 2));
        StringBuilder chain = new StringBuilder();
        chain.append(sideEffect("chainA", 1)).append(sideEffect("chainB", 2));
        s("order.chain.builder", chain.toString());
        s("order.ternary", "v" + (sideEffect("ternary", 5) > 0 ? "pos" : "neg"));
        s("order.ternary.reverse", (sideEffect("ternary2", -5) > 0 ? "pos" : "neg") + "v");
        s("order.string.valueOf", String.valueOf(sideEffect("valueOf", 6)));
        s("order.final", "done");
    }
}