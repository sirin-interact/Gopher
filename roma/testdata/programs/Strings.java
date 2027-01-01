// Strings: most of java.lang.String over Latin-1 and other text, surrogates,
// ordering, splitting, joining, repeating, stripping, lines and format.
import java.io.UnsupportedEncodingException;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Locale;

public class Strings {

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

    static String quoted(String text) {
        return "[" + text + "]";
    }

    public static void main(String[] args) {
        basics();
        latinText();
        surrogates();
        ordering();
        searching();
        splitting();
        joining();
        repeating();
        whitespace();
        lineStreams();
        formatting();
        failurePaths();
    }

    static void basics() {
        String empty = "";
        String plain = "abc";
        s("empty.length", empty.length());
        s("empty.isEmpty", empty.isEmpty());
        s("empty.isBlank", empty.isBlank());
        s("plain.length", plain.length());
        s("plain.isEmpty", plain.isEmpty());
        s("plain.isBlank", plain.isBlank());
        s("plain.charAt0", plain.charAt(0));
        s("plain.charAt2", plain.charAt(2));
        s("plain.concat", plain.concat("de"));
        s("concat.expression", "a" + "b" + plain);
        s("concat.null", "" + (String) null);
        s("valueOf.null", String.valueOf((Object) null));
        s("valueOf.chars", String.valueOf("xy".toCharArray()));
        s("valueOf.bool", String.valueOf(true));
        s("valueOf.int", String.valueOf(42));
        s("valueOf.long", String.valueOf(Long.MIN_VALUE));
        s("valueOf.float", String.valueOf(Float.NaN));
        s("valueOf.negative.zero", String.valueOf(-0.0f));
        s("valueOf.double", String.valueOf(-0.0d));
        s("valueOf.char", String.valueOf('z'));
        s("copyValueOf.chars", String.copyValueOf("cd".toCharArray()));
        s("hashCode.empty", "".hashCode());
        s("hashCode.plain", plain.hashCode());
        s("hashCode.abc", "abc".hashCode());
        s("hashCode.equal", "abc".hashCode() == ("a" + "bc").hashCode());
        s("intern.equals", "abc".intern().equals(plain));
        s("equals.copy", plain.equals(new String(plain.toCharArray())));
        s("equals.case", plain.equals("ABC"));
        s("equalsIgnoreCase", plain.equalsIgnoreCase("ABC"));
        s("contentEquals", plain.contentEquals(new StringBuilder("abc")));
        s("contentEquals.diff", plain.contentEquals(new StringBuilder("abd")));
        s("toCharArray.length", "caf\u00e9".toCharArray().length);
        s("transform.result", plain.transform(t -> t + t));
        s("transform.empty", "".transform(String::length));
        s("chars.sum", plain.chars().sum());
        s("chars.empty", "".chars().count());
        s("indent.result", quoted("  x\n  y\n".indent(2)));
        s("indent.negative", quoted("  x\n  y\n".indent(-4)));
    }

    static void latinText() {
        String latin = "caf\u00e9\u00f1\u00fc";
        s("latin.length", latin.length());
        s("latin.codePoints", Arrays.toString(latin.codePoints().toArray()));
        s("latin.upper", latin.toUpperCase(Locale.ROOT));
        s("latin.lower", latin.toLowerCase(Locale.ROOT));
        s("latin.upper.root", "stra\u00dfe".toUpperCase(Locale.ROOT));
        s("latin.dotless", "\u0131".toUpperCase(Locale.ROOT));
        s("latin.dotted", "I".toLowerCase(Locale.ROOT));
        s("latin.greek", "\u0391\u0392".toLowerCase(Locale.ROOT));
        s("latin.greek.lower", "\u03b1\u03b2\u03bc".toUpperCase(Locale.ROOT));
        s("latin.cjk", "\u4e2d\u6587".length());
        s("latin.hebrew", "\u05d0\u05d1".length());
        s("latin.lower.equals", "CAF\u00c9".toLowerCase(Locale.ROOT).equals("caf\u00e9"));
        s("latin.equals", "caf\u00e9".equals("café"));
        s("latin.compareTo", "caf\u00e9".compareTo("cafe"));
        s("latin.contains", latin.contains("\u00e9"));
        s("latin.substring", latin.substring(3));
        s("latin.substring.range", latin.substring(1, 3));
        s("latin.substring.full", latin.substring(0, latin.length()));
        s("latin.replace", latin.replace('e', 'a'));
        s("latin.replace.none", latin.replace('z', 'a'));
        s("latin.matches", latin.matches("caf\\p{L}+"));
        s("latin.matches.digits", "12345".matches("\\d+"));
        try {
            s("latin.utf8.bytes", Integer.toString(latin.getBytes("UTF-8").length));
            s("latin.latin1.bytes", Integer.toString(latin.getBytes("ISO-8859-1").length));
            s("latin.cjk.utf8", Integer.toString("\u4e2d".getBytes("UTF-8").length));
            s("latin.nul.utf8", Integer.toString("a\u0000b".getBytes("UTF-8").length));
        } catch (UnsupportedEncodingException e) {
            err("latin.bytes", e);
        }
        s("latin.nul.length", "a\u0000b".length());
    }

    static void surrogates() {
        String emoji = "\ud83d\ude00";
        String clef = "\ud834\udd1e";
        String mixed = "a" + emoji + clef + "b";
        s("emoji.length", emoji.length());
        s("emoji.count", emoji.codePointCount(0, emoji.length()));
        s("emoji.char0", Integer.toString(emoji.charAt(0)));
        s("emoji.char1", Integer.toString(emoji.charAt(1)));
        s("emoji.codePoint", Integer.toHexString(emoji.codePointAt(0)));
        s("emoji.chars", Arrays.toString(emoji.chars().toArray()));
        s("emoji.codePoints", Arrays.toString(emoji.codePoints().toArray()));
        s("mixed.length", mixed.length());
        s("mixed.codePointCount", mixed.codePointCount(0, mixed.length()));
        s("mixed.offset", Integer.toString(mixed.offsetByCodePoints(0, 3)));
        s("mixed.codePointAt2", Integer.toHexString(mixed.codePointAt(2)));
        s("mixed.codePointBefore", Integer.toHexString(mixed.codePointBefore(3)));
        s("mixed.substring", Integer.toString(mixed.substring(1, 3).length()));
        s("mixed.substring.chars", Integer.toString(mixed.substring(1, 3).chars().sum()));
        s("lone.high.isSurrogate", Character.isSurrogate('\ud800'));
        s("lone.low.isSurrogate", Character.isSurrogate('\udc00'));
        s("ascii.isSurrogate", Character.isSurrogate('a'));
        s("lone.high.charCount", Character.charCount('\ud800'));
        s("lone.high.concat", ("x" + "\ud800" + "y").length());
        s("lone.high.codePointCount", "\ud800".codePointCount(0, 1));
        s("lone.high.codePoint", Integer.toHexString("\ud800".codePointAt(0)));
        s("lone.low.compareTo", ("\ud800").compareTo("\udc00"));
        s("clef.codePoint", Integer.toHexString(clef.codePointAt(0)));
        tryIt("offset.beyond", () -> mixed.offsetByCodePoints(0, 20));
        tryIt("offset.exact", () -> mixed.offsetByCodePoints(1, 3));
        s("supplementary.compareTo", ("\ud83d\ude00").compareTo("\ud834\udd1e"));
        s("emoji.replace", mixed.replace(emoji, ":)"));
        s("emoji.hashCode", emoji.hashCode() == "\ud83d\ude00".hashCode());
    }

    static void ordering() {
        s("compare.empty.empty", "".compareTo(""));
        s("compare.empty.a", "".compareTo("a"));
        s("compare.a.empty", "a".compareTo(""));
        s("compare.prefix", "ab".compareTo("abc"));
        s("compare.suffix", "abc".compareTo("ab"));
        s("compare.case", "a".compareTo("B"));
        s("compare.case.reverse", "B".compareTo("a"));
        s("compare.latin", "caf\u00e9".compareTo("cafe"));
        s("compare.latin.lower", "caf\u00e9".compareTo("cafeb"));
        s("compare.surrogates", "\ud800".compareTo("\udbff"));
        s("compare.nul", "a\u0000b".compareTo("aa"));
        s("compare.nul.end", "ab".compareTo("ab\u0000"));
        s("compareIgnoreCase", "AbC".compareToIgnoreCase("aBc"));
        s("compareIgnoreCase.diff", "abd".compareToIgnoreCase("abc"));
        s("order.comparator", String.CASE_INSENSITIVE_ORDER.compare("ABC", "abd"));
        s("order.comparator.equal", String.CASE_INSENSITIVE_ORDER.compare("a", "A"));
        String[] sorted = { "pear", "apple", "Banana", "", "banana", "a" };
        Arrays.sort(sorted);
        s("sort.result", Arrays.toString(sorted));
        List<String> list = new ArrayList<>(List.of("b", "a", "c"));
        list.sort(null);
        s("list.sort", list.toString());
        s("compare.digits", "10".compareTo("9"));
    }

    static void searching() {
        String text = "abcabcabc";
        s("indexOf.plain", text.indexOf('a'));
        s("indexOf.abc", text.indexOf("abc"));
        s("indexOf.last", text.lastIndexOf("abc"));
        s("indexOf.from", text.indexOf("a", 4));
        s("indexOf.negative.from", text.indexOf("a", -3));
        s("indexOf.past.end", text.indexOf("a", text.length() + 5));
        s("indexOf.missing", text.indexOf('z'));
        s("indexOf.partial", text.indexOf("cab"));
        s("lastIndexOf.negative", text.lastIndexOf('a', 0));
        s("indexOf.empty", text.indexOf(""));
        s("indexOf.nul", "a\u0000b".indexOf('\u0000'));
        s("contains.abc", text.contains("abc"));
        s("startsWith", text.startsWith("abc"));
        s("startsWith.from", text.startsWith("bc", 1));
        s("endsWith", text.endsWith("abc"));
        s("endsWith.from", text.regionMatches(6, "abc", 0, 3));
        s("regionMatches", text.regionMatches(0, "abc", 0, 3));
        s("regionMatches.ignoreCase", text.regionMatches(true, 1, "ABC", 1, 3));
        s("regionMatches.diff", text.regionMatches(1, "abc", 0, 3));
        s("regionMatches.past", text.regionMatches(6, "abc", 0, 3));
        s("regionMatches.partial", text.regionMatches(1, "cab", 2, 2));
        s("matches.full", text.matches("a(bca){2}bc"));
        s("matches.empty", "".matches(""));
        s("replace.first", "aaa".replaceFirst("a", "b"));
        s("replaceAll", "a1b2".replaceAll("\\d", "#"));
        s("replaceAll.class", "a1b2".replaceAll("[a-c]", "-"));
        s("replaceAll.empty", "abc".replaceAll("b", ""));
        s("replace.chars", "abcabc".replace('a', 'z'));
        s("replace.sequence", "abcabc".replace("bc", "X"));
        s("replace.multi", "aaa".replace("aa", "b"));
        s("replace.none", "aaa".replace("z", "b"));
        s("replace.surrogates", "a\ud83d\ude00b".replace("\ud83d\ude00", "x"));
        s("substring.slices", "abcdef".substring(2) + "/" + "abcdef".substring(2, 4));
        s("substring.equal", "abc".substring(1, 1));
        s("substring.full", "abc".substring(0));
        s("equals.region", "abcd".subSequence(1, 3).equals("bc"));
    }

    static void splitting() {
        s("split.simple", Arrays.toString("a,b,c".split(",")));
        s("split.trailing", Arrays.toString("a,b,,".split(",")));
        s("split.trailing.limit", Arrays.toString("a,b,,".split(",", -1)));
        s("split.leading", Arrays.toString(",a,b".split(",")));
        s("split.leading.limit", Arrays.toString(",a,b".split(",", -1)));
        s("split.only", Arrays.toString("a".split(",")));
        s("split.only.limit", Arrays.toString("a".split(",", -1)));
        s("split.all", Arrays.toString(",,,".split(",")));
        s("split.all.limit", Arrays.toString(",,,".split(",", -1)));
        s("split.empty.text", Arrays.toString("".split(",")));
        s("split.limit.one", Arrays.toString("a,b,c".split(",", 1)));
        s("split.limit.two", Arrays.toString("a,b,c".split(",", 2)));
        s("split.limit.zero", Arrays.toString("a,b,c".split(",", 0)));
        s("split.regex", Arrays.toString("a1b22c333".split("\\d")));
        s("split.dot", Arrays.toString("a.b.c".split(".")));
        s("split.dot.quoted", Arrays.toString("a.b.c".split("\\.")));
        s("split.multichar", Arrays.toString("axbx".split("x")));
        s("split.trailing.regex", Arrays.toString("a,b  ".split(",\\s*")));
        s("split.tab", Arrays.toString("a\tb".split("\t")));
        s("split.empty.pattern", Arrays.toString("ab".split("")));
        s("split.join.round", String.join(",", "a,b,c".split(",")));
        s("split.keepAll", Arrays.stream("a,,b".split(",", -1)).count());
    }

    static void joining() {
        s("join.empty", String.join(",", new String[0]));
        s("join.one", String.join(",", new String[] { "a" }));
        s("join.two", String.join("-", "a", "b", "c"));
        tryIt("join.null.delimiter", () -> String.join((CharSequence) null, "a", "b"));
        s("join.null.element", String.join(",", "a", null, "b"));
        s("join.empty.element", String.join(",", "a", "", "b"));
        s("join.nulls", String.join(",", (String) null, (String) null));
        s("join.chars", String.join(":", "1", "2", "3"));
        s("join.mixed", String.join("|", "a", String.valueOf(1)));
        s("join.nested", String.join(",", String.join("-", "a", "b"), "c"));
        s("join.empty.delimiter", String.join("", "a", "b"));
        s("join.iterable.empty", String.join(",", List.of()));
        s("join.with.surrogates", String.join("", "\ud83d\ude00", "x"));
        tryIt("join.delimiter.null.empty", () -> String.join((CharSequence) null));
        s("join.list.of.strings", String.join("/", List.of("x", "y")));
        s("join.of.iterables", String.join(";", List.of("1", "2")));
        s("join.surrounding", String.join(",", "", "", ""));
    }

    static void repeating() {
        s("repeat.three", "ab".repeat(3));
        s("repeat.zero", quoted("ab".repeat(0)));
        s("repeat.zero.length", "ab".repeat(0).length());
        s("repeat.empty", quoted("".repeat(100)));
        s("repeat.empty.count", "x".repeat(10).length());
        s("repeat.large.length", "a".repeat(1000).length());
        s("repeat.latin", "caf\u00e9".repeat(2));
        s("repeat.surrogate", "\ud83d\ude00".repeat(2).length());
        s("repeat.surrogate.codePoints",
                "\ud83d\ude00".repeat(2).codePointCount(0, "\ud83d\ude00".repeat(2).length()));
        s("repeat.nul", "a\u0000".repeat(2).length());
        tryIt("repeat.negative", () -> "a".repeat(-1));
        tryIt("repeat.huge", () -> "a".repeat(Integer.MAX_VALUE).length());
        s("repeat.equals", "ab".repeat(2).equals("abab"));
    }

    static void whitespace() {
        String padded = "  abc  ";
        s("trim", quoted(padded.trim()));
        s("strip", quoted(padded.strip()));
        s("stripLeading", quoted(padded.stripLeading()));
        s("stripTrailing", quoted(padded.stripTrailing()));
        s("strip.tab", quoted("\t\nabc\r\f".strip()));
        s("strip.nbsp", quoted("\u00a0abc\u00a0".strip()));
        s("strip.nbsp.trim", quoted("\u00a0abc\u00a0".trim()));
        s("strip.ideographic", quoted("\u3000abc\u3000".strip()));
        s("strip.figure", quoted("\u2007abc\u2007".strip()));
        s("strip.all", quoted(" \t\n\u000b\f\r\u001c\u001d\u001e\u001f\u2028\u2029".strip()));
        s("isWhitespace.nbsp", Character.isWhitespace('\u00a0'));
        s("isWhitespace.ideographic", Character.isWhitespace('\u3000'));
        s("strip.only", quoted("   ".strip()));
        s("strip.empty", quoted("".strip()));
        s("strip.inner", quoted(" a b ".strip()));
        s("isBlank.blank", " \t\n".isBlank());
        s("isBlank.empty", "".isBlank());
        s("isBlank.text", " a ".isBlank());
        s("strip.latin", quoted(" caf\u00e9 ".strip()));
        s("strip.surrogate", quoted(" \ud83d\ude00 ".strip()));
        s("trim.length", padded.trim().length());
        s("strip.length", padded.strip().length());
    }

    static void lineStreams() {
        s("lines.plain", List.of("a\nb".lines().toArray(String[]::new)));
        s("lines.trailing", List.of("a\nb\n".lines().toArray(String[]::new)));
        s("lines.leading", List.of("\na\n".lines().toArray(String[]::new)));
        s("lines.crlf", List.of("a\r\nb".lines().toArray(String[]::new)));
        s("lines.cr", List.of("a\rb".lines().toArray(String[]::new)));
        s("lines.empty", List.of("".lines().toArray(String[]::new)));
        s("lines.only", List.of("\n".lines().toArray(String[]::new)));
        s("lines.count", "a\nb\nc".lines().count());
        s("lines.mixed", List.of("a\r\nb\nc\r".lines().toArray(String[]::new)));
        s("lines.latin", List.of("caf\u00e9\nth\u00e9".lines().toArray(String[]::new)));
        s("lines.surrogates", List.of("\ud83d\ude00\nx".lines().toArray(String[]::new)));
        s("lines.map", "a\nb".lines().mapToInt(String::length).sum());
        s("lines.filter", "a\nbb\nccc".lines().filter(l -> l.length() > 1).count());
        s("lines.join", String.join("|", List.of("a\nb".lines().toArray(String[]::new))));
    }

    static void formatting() {
        s("format.plain", String.format(Locale.ROOT, "%s and %s", "a", 1));
        s("format.indexed", String.format(Locale.ROOT, "%2$s %1$s", "a", "b"));
        s("format.dec", String.format(Locale.ROOT, "%d|%5d|%-5d|%05d", 42, 42, 42, 42));
        s("format.hex", String.format(Locale.ROOT, "%x|%04x|%X", 255, 255, 255));
        s("format.oct", String.format(Locale.ROOT, "%o|%,d", 8, 1234567));
        s("format.bool", String.format(Locale.ROOT, "%b|%b", true, null));
        s("format.char", String.format(Locale.ROOT, "%c|%3c|%-3c|", 'x', 'x', 'x'));
        s("format.float", String.format(Locale.ROOT, "%f|%10.3f|%-10.3f|%.0f", 1.5, 1.5, 1.5, 1.5));
        s("format.negzero", String.format(Locale.ROOT, "%.1f", -0.0d));
        s("format.nan", String.format(Locale.ROOT, "%f|%s", Double.NaN, Double.NaN));
        s("format.inf", String.format(Locale.ROOT, "%f", Double.POSITIVE_INFINITY));
        s("format.sci", String.format(Locale.ROOT, "%e|%12.4e|%g|%.3g", 1234.5, 1234.5, 1234.5, 1234.5));
        s("format.flags", String.format(Locale.ROOT, "% (5d|%(5d|%+d|%+05d", 5, -5, 5, 5));
        s("format.hash", String.format(Locale.ROOT, "%#x|%#o|%#o", 255, 8, 8));
        s("format.null.s", String.format(Locale.ROOT, "[%s]", (Object) null));
        s("format.percent", String.format(Locale.ROOT, "100%%"));
        s("format.latin", String.format(Locale.ROOT, "%s%n", "caf\u00e9").length());
        s("format.width", String.format(Locale.ROOT, "[%6s]", "ab"));
        s("format.precision", String.format(Locale.ROOT, "[%.1s]", "abcdef"));
        s("format.char.array", String.format(Locale.ROOT, "%s", new char[] { 'a', 'b' }));
        s("format.list", String.format(Locale.ROOT, "%s", List.of(1, 2)));
        s("formatted", "x=%d".formatted(3));
        s("format.float.precision", String.format(Locale.ROOT, "%.17g", 0.1d));
        s("format.long", String.format(Locale.ROOT, "%d", Long.MIN_VALUE));
        s("format.double.exp", String.format(Locale.ROOT, "%.2e", 1.0d / 3.0d));
    }

    static void failurePaths() {
        tryIt("substring.negative", () -> "abc".substring(-1));
        tryIt("substring.past", () -> "abc".substring(5));
        tryIt("substring.swapped", () -> "abc".substring(2, 1));
        tryIt("charAt.past", () -> "abc".charAt(3));
        tryIt("charAt.negative", () -> "abc".charAt(-1));
        tryIt("codePointAt.past", () -> "abc".codePointAt(3));
        tryIt("offset.beyond.end", () -> "abc".offsetByCodePoints(2, 5));
        tryIt("offset.negative", () -> "abc".offsetByCodePoints(-1, 1));
        tryIt("repeat.huge2", () -> "abcdef".repeat(100000).length());
        tryIt("format.missing", () -> String.format(Locale.ROOT, "%d %d", 1));
        tryIt("format.conversion", () -> String.format(Locale.ROOT, "%q", 1));
        tryIt("format.type", () -> String.format(Locale.ROOT, "%s", 1, 2, 3));
        tryIt("format.width.arg", () -> String.format(Locale.ROOT, "%$d", 1));
        tryIt("split.bad.regex", () -> Arrays.toString("a,b".split("(")));
        tryIt("regionMatches.null", () -> "abc".regionMatches(0, null, 0, 0));
        tryIt("indexOf.null", () -> "abc".indexOf((String) null));
        tryIt("endsWith.null", () -> "abc".endsWith(null));
        tryIt("compareTo.null", () -> "abc".compareTo(null));
        s("equals.null", "abc".equals(null));
        s("equals.empty", "abc".equals(""));
        s("quoted", quoted(""));
        s("nullString", String.valueOf(null == null));
    }
}