// Pattern and Matcher: groups, look-around, possessive quantifiers, split and replacement.
import java.util.regex.Pattern;

public class Regex {
    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void b(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    // Some replacement forms are illegal; the message is part of the program output.
    static void repl(String label, String regex, String input, String replacement) {
        try {
            s(label, Pattern.compile(regex).matcher(input).replaceAll(replacement));
        } catch (Throwable t) {
            err(label, t);
        }
    }

    public static void main(String[] args) {
        matching();
        groups();
        lookAround();
        possessive();
        flags();
        splitting();
        replacing();
        unicode();
        matcherState();
    }

    static void matching() {
        s("m.matches", Pattern.compile("a+b").matcher("aaab").matches());
        s("m.matches.whole", Pattern.compile("a+b").matcher("xaaab").matches());
        s("m.lookingAt", Pattern.compile("a+b").matcher("aaabx").lookingAt());
        s("m.lookingAt.prefix", Pattern.compile("a+b").matcher("xaaab").lookingAt());
        s("m.quote", Pattern.quote("a.b"));
        s("m.quotePattern", Pattern.compile("a.b").matcher("axb").matches());
        s("m.dollarEnd", Pattern.compile("b$").matcher("ab\n").matches());
        s("m.anchoredEnd", Pattern.compile("b\\z").matcher("ab\n").matches());
        s("m.matchesEmpty", Pattern.compile("").matcher("ab").matches());
        s("m.lookingAtEmpty", Pattern.compile("").matcher("ab").lookingAt());
    }

    static void groups() {
        var m = Pattern.compile("(a)(b)?(c)").matcher("ac");
        s("g.matches", m.matches());
        s("g.count", m.groupCount());
        s("g.1", m.group(1));
        s("g.2.unmatched", m.group(2));
        s("g.3", m.group(3));
        s("g.0", m.group(0));
        s("g.start1", m.start(1));
        s("g.end3", m.end(3));
        s("g.start2.unmatched", m.start(2));
        var f = Pattern.compile("(\\w+)\\s+(\\w+)").matcher("john smith");
        s("g.find", f.find());
        repl("g.replaceRef", "(\\w+) (\\w+)", "john smith", "$2 $1");
        s("g.backref", Pattern.compile("(\\w+) \\1").matcher("oha ohb").matches());
        s("g.backrefNo", Pattern.compile("(\\w+) \\1").matcher("oha ohb").groupCount());
        var n = Pattern.compile("(?<word>\\w+)=(?<val>\\d+)").matcher("key=42");
        b("n.find", n.find());
        s("n.named", n.group("val"));
        s("n.byIndex", n.group(2));
        repl("n.replaceNamed", "(?<w>\\w+)=(?<v>\\d+)", "key=42", "$<v>$<w>");
        repl("n.replaceDollar0", "(a)(b)", "ab", "$0$1");
        repl("n.replaceBraces", "(a)(b)", "ab", "${2}${1}");
        repl("n.replaceNamedBraces", "(?<w>\\w+)=(?<v>\\d+)", "key=42", "${v}${w}");
        repl("n.replacePlainName", "(?<w>\\w+)=(?<v>\\d+)", "key=42", "$w");
        repl("n.replaceIndexBraces", "(a)(b)", "ab", "${1}${2}");
        s("n.hits", Pattern.compile("\\d+").matcher("a1b22c333").results().count());
        var q = Pattern.compile("\\d+").matcher("a1b22c333");
        int count = 0;
        while (q.find()) {
            count++;
        }
        s("n.findLoop", count);
    }

    static void lookAround() {
        s("la.positive", Pattern.compile("q(?=u)").matcher("qu").find());
        s("la.posGroup", Pattern.compile("q(?=u)(u)").matcher("qu").replaceAll("$1!"));
        s("la.negative", Pattern.compile("q(?!u)x").matcher("qax").find());
        s("la.negativeFail", Pattern.compile("q(?!u)x").matcher("qux").find());
        s("la.lookbehind", Pattern.compile("(?<=a)b").matcher("ab").find());
        s("la.lookbehindVar", Pattern.compile("(?<=a+)b").matcher("ab").find());
        s("la.negativeBehind", Pattern.compile("(?<!a)b").matcher("ab").find());
        var nested = Pattern.compile("(?=(a)(?=(b)))").matcher("ab");
        b("la.nested", nested.find());
        s("la.nestedGroup", nested.group(2));
        s("la.zeroWidth", Pattern.compile("(?=b)ab").matcher("ab").find());
    }

    static void possessive() {
        s("p.greedy", Pattern.compile("a+b").matcher("aabb").replaceAll("!"));
        var g = Pattern.compile("(a+)(b+)").matcher("aab");
        b("p.greedyMatch", g.matches());
        s("p.greedyGroup", g.groupCount() == 2 ? g.group(1) : "?");
        var p = Pattern.compile("(a++)(b+)").matcher("aab");
        b("p.possMatch", p.matches());
        s("p.possGroup", p.group(1));
        s("p.atomic", Pattern.compile("(?>a|ab)c").matcher("abc").find());
        s("p.atomicFail", Pattern.compile("(?>a|ab)c").matcher("abc").lookingAt());
        s("p.recover", Pattern.compile("a?ab").matcher("aab").find());
        s("p.possRecover", Pattern.compile("a++ab").matcher("aab").find());
    }

    static void flags() {
        b("f.icase", Pattern.compile("AB", Pattern.CASE_INSENSITIVE).matcher("ab").matches());
        b("f.icaseInline", Pattern.compile("(?i)AB").matcher("ab").matches());
        b("f.icaseOff", Pattern.compile("(?i)AB").matcher("AB").matches());
        b("f.dotall", Pattern.compile("a.b", Pattern.DOTALL).matcher("a\nb").matches());
        b("f.dotallNo", Pattern.compile("a.b").matcher("a\nb").matches());
        b("f.dotallOff", Pattern.compile("(?s)a.b").matcher("a\nb").matches());
        b("f.multiline", Pattern.compile("^b", Pattern.MULTILINE).matcher("a\nb").find());
        b("f.multilineNo", Pattern.compile("^b").matcher("a\nb").find());
        b("f.literal", Pattern.compile("a.b", Pattern.LITERAL).matcher("a.b").matches());
        b("f.literalOff", Pattern.compile("a.b", Pattern.LITERAL).matcher("axb").matches());
        b("f.comment", Pattern.compile("(?x) a # space\n  b").matcher("ab").matches());
        b("f.unixLines", Pattern.compile("a.b", Pattern.UNIX_LINES).matcher("a\rb").matches());
        b("f.unixLinesNo", Pattern.compile("(?d)a.b", Pattern.UNIX_LINES).matcher("a\r.b").matches());
        b("f.canonEq", Pattern.compile("s\u0307", Pattern.CANON_EQ).matcher("ṡ").matches());
        s("f.flagsInt", Pattern.compile("(?i)a").flags() & Pattern.CASE_INSENSITIVE);
        b("f.quoted", Pattern.compile("\\Qa.b\\E").matcher("a.b").matches());
        b("f.quotedFail", Pattern.compile("\\Qa.b\\E").matcher("axb").matches());
    }

    static void splitting() {
        String[] parts = "a,,b,".split(",");
        s("sp.len", parts.length);
        s("sp.1", parts[1]);
        String[] keep = "a,,b,".split(",", -1);
        s("sp.keepLen", keep.length);
        s("sp.keepLast", keep[keep.length - 1]);
        String[] lim = "a:b:c".split(":", 2);
        s("sp.limLen", lim.length);
        s("sp.lim1", lim[1]);
        String[] lead = ",a,".split(",");
        s("sp.leadLen", lead.length);
        String[] nonWord = "a1-2__3".split("\\W+");
        s("sp.nonWordLen", nonWord.length);
        s("sp.nonWord1", nonWord[1]);
        String[] all = "ab".split("");
        s("sp.emptySplit", all.length);
        String[] space = " a b ".split(" ");
        s("sp.spaceLen", space.length);
        String[] lim1 = "a:b".split(":", 1);
        s("sp.lim1Len", lim1.length);
        s("sp.lim1val", lim1[0]);
        String[] noSplit = "abc".split("z");
        s("sp.noSplit", noSplit.length);
        s("sp.noSplit0", noSplit[0]);
    }

    static void replacing() {
        s("r.replaceAll", Pattern.compile("a").matcher("banana").replaceAll("x"));
        s("r.replaceFirst", Pattern.compile("a").matcher("banana").replaceFirst("x"));
        repl("r.emptyRepl", "a*", "baa", "-");
        repl("r.backslash", "b", "ab", "\\\\x");
        repl("r.dollarLiteral", "b", "ab", "$");
        repl("r.dollarNine", "(a)(b)", "ab", "$9");
        var m = Pattern.compile("(\\w)(\\w)").matcher("abcd");
        StringBuilder sb = new StringBuilder();
        while (m.find()) {
            m.appendReplacement(sb, "$2$1");
        }
        m.appendTail(sb);
        s("r.appendResult", sb.toString());
        s("r.results", Pattern.compile("\\d").matcher("a1b2").results().count());
        s("r.replaceRange", Pattern.compile("\\d").matcher("a1b2c")
                .replaceAll(mr -> "<" + mr.group() + ">"));
    }

    static void unicode() {
        b("u.greek", Pattern.compile("\\p{IsGreek}").matcher("α").matches());
        b("u.greekNo", Pattern.compile("\\p{IsGreek}").matcher("a").matches());
        b("u.scriptAlias", Pattern.compile("\\p{sc=Latin}").matcher("q").matches());
        b("u.class", Pattern.compile("\\P{L}").matcher("#").matches());
        b("u.unicodeChar", Pattern.compile("\\w+", Pattern.UNICODE_CHARACTER_CLASS)
                .matcher("ä").matches());
        b("u.unicodeInline", Pattern.compile("(U)\\w+").matcher("ä").matches());
        b("u.wordBoundary", Pattern.compile("\\bcat\\b").matcher("the cat.").find());
        b("u.wordNo", Pattern.compile("\\bcat\\b").matcher("category").find());
        b("u.nonBoundary", Pattern.compile("ca\\Bt").matcher("cat").find());
        b("u.unicodeCase", Pattern.compile("ß", Pattern.CASE_INSENSITIVE | Pattern.UNICODE_CASE)
                .matcher("ẞ").matches());
        b("u.unicodeCaseNo", Pattern.compile("ß", Pattern.CASE_INSENSITIVE).matcher("ẞ").matches());
    }

    static void matcherState() {
        var m = Pattern.compile("(a)(b)").matcher("ab");
        s("st.matches", m.matches());
        s("st.findAfter", m.find());
        m.reset();
        b("st.reset", m.find());
        m.reset("cab");
        b("st.resetInput", m.find());
        s("st.resetInputGroup", m.group(0));
        var u = Pattern.compile("(x)?y").matcher("y");
        s("st.unmatchedGroup", u.find());
        s("st.unmatchedValue", String.valueOf(u.group(1)));
        try {
            m.group(9);
        } catch (Throwable t) {
            err("sterr.groupHigh", t);
        }
        try {
            var bad = Pattern.compile("(?<n>a)(?<n>b)");
            s("st.dupName", bad.pattern());
        } catch (Throwable t) {
            err("sterr.dupName", t);
        }
        try {
            Pattern.compile("[");
        } catch (Throwable t) {
            err("sterr.openClass", t);
        }
        try {
            Pattern.compile("a{2,1}");
        } catch (Throwable t) {
            err("sterr.badRange", t);
        }
        try {
            Pattern.compile("(?P<n>a)").matcher("a").start(5);
        } catch (Throwable t) {
            err("sterr.startHigh", t);
        }
        var rm = Pattern.compile("(\\d)").matcher("7");
        var region = rm.region(0, 1);
        b("r.regionFind", region.find());
        s("r.resultGroup", region.toMatchResult().group(1));
        s("r.patternQuote", Pattern.compile("(a)b").matcher("a\\b").find());
    }
}