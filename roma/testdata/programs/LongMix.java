// Eight threads, one kind of work each: sorting, JSON writing and parsing,
// matrix multiplication, a sieve, hash map operations, string building, big
// integers and bit sets. Every task returns its own lines and main prints
// them in task order, so the output never depends on the schedule.
import java.math.BigInteger;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.BitSet;
import java.util.Collections;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.TreeMap;
import java.util.concurrent.Callable;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;

public class LongMix {
    static final int THREADS = 8;

    static long next(long s) {
        s ^= s << 13;
        s ^= s >>> 7;
        s ^= s << 17;
        return s;
    }

    // Collects the "label: value" lines of one task.
    static class LongMixLines {
        final List<String> lines = new ArrayList<>();

        void ii(String label, long value) {
            lines.add(label + ": " + value);
        }

        void ss(String label, String value) {
            lines.add(label + ": " + value);
        }

        void bl(String label, boolean value) {
            lines.add(label + ": " + value);
        }

        String[] result() {
            return lines.toArray(new String[0]);
        }
    }

    static long intHash(int[] a) {
        long h = 0xCBF29CE484222325L;
        for (int v : a) h = h * 31 + v;
        return h;
    }

    static long longHash(long[] a) {
        long h = 0xCBF29CE484222325L;
        for (long v : a) h = h * 31 + v;
        return h;
    }

    static String[] sortTask() {
        LongMixLines out = new LongMixLines();
        long s = 0x5DEECE66DL;
        int[] a = new int[20000];
        for (int i = 0; i < a.length; i++) {
            s = next(s);
            a[i] = (int) (s % 1001) - 500;
        }
        int[] copy = a.clone();
        Arrays.sort(a);
        Arrays.sort(copy);
        out.ii("mix.sort.size", a.length);
        out.ii("mix.sort.hash", intHash(a));
        boolean ordered = true;
        for (int i = 1; i < a.length; i++) {
            if (a[i - 1] > a[i]) ordered = false;
        }
        out.bl("mix.sort.ordered", ordered);
        out.bl("mix.sort.matchesClone", Arrays.equals(a, copy));
        int[] known = {5, -3, 0, 5, 2, -100, 7};
        int[] expect = {-100, -3, 0, 2, 5, 5, 7};
        Arrays.sort(known);
        out.bl("mix.sort.smallEquals", Arrays.equals(known, expect));
        int[] empty = new int[0];
        Arrays.sort(empty);
        out.ii("mix.sort.emptyHash", intHash(empty));
        long[] b = new long[5000];
        long t = 0x9E3779B97F4A7C15L;
        for (int i = 0; i < b.length; i++) {
            t = next(t);
            b[i] = t % 1000003 - 500000;
        }
        Arrays.sort(b);
        out.ii("mix.sort.longHash", longHash(b));
        Integer[] boxed = new Integer[2000];
        long u = 0xD6E8FEB86659FD93L;
        for (int i = 0; i < boxed.length; i++) {
            u = next(u);
            boxed[i] = (int) (u % 4001) - 2000;
        }
        Arrays.sort(boxed, Collections.reverseOrder());
        long bh = 0;
        for (int v : boxed) bh = bh * 31 + v;
        out.ii("mix.sort.boxedReversedHash", bh);
        return out.result();
    }

    // A tiny JSON writer over a fixed model, then a parser that reads it
    // back; the two hashes must agree after the round trip.
    static String jw(Object v) {
        StringBuilder sb = new StringBuilder();
        jwrite(v, sb);
        return sb.toString();
    }

    static void jwrite(Object v, StringBuilder sb) {
        if (v == null) {
            sb.append("null");
        } else if (v instanceof Boolean) {
            sb.append(v.toString());
        } else if (v instanceof Long) {
            sb.append(((Long) v).longValue());
        } else if (v instanceof Double) {
            sb.append(((Double) v).doubleValue());
        } else if (v instanceof String) {
            sb.append('"');
            String str = (String) v;
            for (int i = 0; i < str.length(); i++) {
                char c = str.charAt(i);
                switch (c) {
                    case '"': sb.append("\\\""); break;
                    case '\\': sb.append("\\\\"); break;
                    case '\n': sb.append("\\n"); break;
                    case '\t': sb.append("\\t"); break;
                    case '\r': sb.append("\\r"); break;
                    default:
                        if (c < 0x20) sb.append(String.format(Locale.ROOT, "\\u%04x", (int) c));
                        else sb.append(c);
                }
            }
            sb.append('"');
        } else if (v instanceof Map) {
            Map<?, ?> m = (Map<?, ?>) v;
            List<String> keys = new ArrayList<>();
            for (Object k : m.keySet()) keys.add((String) k);
            Collections.sort(keys);
            sb.append('{');
            for (int i = 0; i < keys.size(); i++) {
                if (i > 0) sb.append(',');
                jwrite(keys.get(i), sb);
                sb.append(':');
                jwrite(m.get(keys.get(i)), sb);
            }
            sb.append('}');
        } else if (v instanceof List) {
            List<?> l = (List<?>) v;
            sb.append('[');
            for (int i = 0; i < l.size(); i++) {
                if (i > 0) sb.append(',');
                jwrite(l.get(i), sb);
            }
            sb.append(']');
        } else {
            throw new IllegalArgumentException("unsupported value");
        }
    }

    static long jhash(Object v) {
        return jhashInto(0xCBF29CE484222325L, v);
    }

    static long jhashInto(long h, Object v) {
        if (v == null) return h * 31;
        if (v instanceof Boolean) return h * 31 + (((Boolean) v) ? 7 : 3);
        if (v instanceof Long) return (h * 31 + 11) * 131 + ((Long) v).longValue();
        if (v instanceof Double) return (h * 31 + 13) * 131 + Double.doubleToRawLongBits((Double) v);
        if (v instanceof String) {
            String str = (String) v;
            h = h * 31 + 17;
            for (int i = 0; i < str.length(); i++) h = h * 31 + str.charAt(i);
            return h;
        }
        if (v instanceof Map) {
            Map<?, ?> m = (Map<?, ?>) v;
            List<String> keys = new ArrayList<>();
            for (Object k : m.keySet()) keys.add((String) k);
            Collections.sort(keys);
            h = h * 31 + 19;
            for (String k : keys) {
                h = jhashInto(h, k);
                h = jhashInto(h, m.get(k));
            }
            return h;
        }
        if (v instanceof List) {
            h = h * 31 + 23;
            for (Object e : (List<?>) v) h = jhashInto(h, e);
            return h;
        }
        throw new IllegalArgumentException("unsupported value");
    }

    static String jpText;
    static int jpPos;

    static Object jpParse(String text) {
        jpText = text;
        jpPos = 0;
        Object v = jpValue();
        jpSkipWs();
        if (jpPos != jpText.length()) throw new IllegalStateException("trailing input");
        return v;
    }

    static void jpSkipWs() {
        while (jpPos < jpText.length()) {
            char c = jpText.charAt(jpPos);
            if (c != ' ' && c != '\t' && c != '\n' && c != '\r') break;
            jpPos++;
        }
    }

    static char jpChar() {
        if (jpPos >= jpText.length()) throw new IllegalStateException("unexpected end");
        return jpText.charAt(jpPos);
    }

    static Object jpValue() {
        jpSkipWs();
        char c = jpChar();
        switch (c) {
            case '{': return jpObject();
            case '[': return jpArray();
            case '"': return jpString();
            case 't': jpExpect("true"); return Boolean.TRUE;
            case 'f': jpExpect("false"); return Boolean.FALSE;
            case 'n': jpExpect("null"); return null;
            default: return jpNumber();
        }
    }

    static void jpExpect(String word) {
        if (!jpText.startsWith(word, jpPos)) throw new IllegalStateException("bad literal");
        jpPos += word.length();
    }

    static Map<String, Object> jpObject() {
        jpPos++;
        Map<String, Object> m = new LinkedHashMap<>();
        jpSkipWs();
        if (jpChar() == '}') {
            jpPos++;
            return m;
        }
        while (true) {
            jpSkipWs();
            String key = jpString();
            jpSkipWs();
            if (jpChar() != ':') throw new IllegalStateException("expected colon");
            jpPos++;
            m.put(key, jpValue());
            jpSkipWs();
            char c = jpChar();
            jpPos++;
            if (c == '}') return m;
            if (c != ',') throw new IllegalStateException("expected comma");
        }
    }

    static List<Object> jpArray() {
        jpPos++;
        List<Object> l = new ArrayList<>();
        jpSkipWs();
        if (jpChar() == ']') {
            jpPos++;
            return l;
        }
        while (true) {
            l.add(jpValue());
            jpSkipWs();
            char c = jpChar();
            jpPos++;
            if (c == ']') return l;
            if (c != ',') throw new IllegalStateException("expected comma");
        }
    }

    static String jpString() {
        if (jpChar() != '"') throw new IllegalStateException("expected string");
        jpPos++;
        StringBuilder sb = new StringBuilder();
        while (true) {
            char c = jpChar();
            jpPos++;
            if (c == '"') return sb.toString();
            if (c == '\\') {
                char e = jpChar();
                jpPos++;
                switch (e) {
                    case '"': sb.append('"'); break;
                    case '\\': sb.append('\\'); break;
                    case '/': sb.append('/'); break;
                    case 'n': sb.append('\n'); break;
                    case 't': sb.append('\t'); break;
                    case 'r': sb.append('\r'); break;
                    case 'b': sb.append('\b'); break;
                    case 'f': sb.append('\f'); break;
                    case 'u':
                        sb.append((char) Integer.parseInt(jpText.substring(jpPos, jpPos + 4), 16));
                        jpPos += 4;
                        break;
                    default: throw new IllegalStateException("bad escape");
                }
            } else {
                sb.append(c);
            }
        }
    }

    static Object jpNumber() {
        int start = jpPos;
        if (jpChar() == '-') jpPos++;
        while (jpPos < jpText.length()) {
            char c = jpText.charAt(jpPos);
            if ((c >= '0' && c <= '9') || c == '.' || c == 'e' || c == 'E' || c == '+' || c == '-') jpPos++;
            else break;
        }
        String tok = jpText.substring(start, jpPos);
        if (tok.isEmpty()) throw new IllegalStateException("empty number");
        try {
            return Long.valueOf(Long.parseLong(tok));
        } catch (NumberFormatException e) {
            return Double.valueOf(Double.parseDouble(tok));
        }
    }

    static Object jsonModel() {
        Map<String, Object> root = new LinkedHashMap<>();
        root.put("name", "quote\" backslash\\ tab\t newline\n ctrl\u0001");
        root.put("ints", Arrays.asList(-1L, 0L, 1L, Long.MIN_VALUE, Long.MAX_VALUE));
        root.put("doubles", Arrays.asList(0.0, -0.0, 1.5, 1e300, -2.25));
        root.put("flags", Arrays.asList(true, false));
        root.put("nothing", null);
        Map<String, Object> nested = new LinkedHashMap<>();
        nested.put("empty", new LinkedHashMap<String, Object>());
        nested.put("emptyList", new ArrayList<Long>());
        nested.put("inner", Arrays.asList(1L, "two", 3.5));
        root.put("nested", nested);
        return root;
    }

    static String[] jsonTask() {
        LongMixLines out = new LongMixLines();
        Object model = jsonModel();
        String text = jw(model);
        long modelHash = jhash(model);
        Object parsed = jpParse(text);
        long parsedHash = jhash(parsed);
        out.ii("mix.json.length", text.length());
        out.ii("mix.json.textHash", textHash(text));
        out.ii("mix.json.modelHash", modelHash);
        out.ii("mix.json.parsedHash", parsedHash);
        out.bl("mix.json.roundTrip", modelHash == parsedHash);
        Object back = jpParse(jw(Arrays.asList(1L, "a\"b", null, true)));
        out.bl("mix.json.smallRoundTrip", jhash(back) == jhash(Arrays.asList(1L, "a\"b", null, true)));
        StringBuilder deepText = new StringBuilder();
        List<Object> deep = new ArrayList<>();
        List<Object> inner = deep;
        for (int i = 0; i < 100; i++) {
            List<Object> next = new ArrayList<>();
            inner.add(next);
            inner = next;
        }
        inner.add(42L);
        String deepJson = jw(deep);
        out.bl("mix.json.deepRoundTrip", jhash(jpParse(deepJson)) == jhash(deep));
        out.ii("mix.json.deepLength", deepJson.length());
        try {
            jpParse("{");
            out.ii("mix.json.truncated", -1);
        } catch (RuntimeException e) {
            out.ss("mix.json.truncated", e.getClass().getSimpleName() + " " + e.getMessage());
        }
        try {
            jpParse("[1,]");
            out.ii("mix.json.trailingComma", -1);
        } catch (RuntimeException e) {
            out.ss("mix.json.trailingComma", e.getClass().getSimpleName() + " " + e.getMessage());
        }
        try {
            jpParse("tru e");
            out.ii("mix.json.badLiteral", -1);
        } catch (RuntimeException e) {
            out.ss("mix.json.badLiteral", e.getClass().getSimpleName() + " " + e.getMessage());
        }
        Object bigTok = jpParse("123456789012345678901234567890");
        out.bl("mix.json.bigNumberIsDouble", bigTok instanceof Double);
        Object negTok = jpParse("-0.0");
        out.bl("mix.json.negativeZeroKept", negTok instanceof Double
                && Double.doubleToRawLongBits((Double) negTok) == Double.doubleToRawLongBits(-0.0));
        return out.result();
    }

    static long textHash(String s) {
        long h = 0xCBF29CE484222325L;
        for (int i = 0; i < s.length(); i++) h = h * 31 + s.charAt(i);
        return h;
    }

    static String[] matrixTask() {
        LongMixLines out = new LongMixLines();
        int n = 40;
        double[][] x = new double[n][n];
        for (int i = 0; i < n; i++) {
            for (int j = 0; j < n; j++) x[i][j] = ((i * 37 + j * 17) % 1001 - 500) / 8.0;
        }
        double[][] z = multiply(x, x);
        out.ii("mix.matrix.hash", doubleHash(z));
        double[][] eye = new double[n][n];
        for (int i = 0; i < n; i++) eye[i][i] = 1.0;
        double[][] xi = multiply(x, eye);
        out.bl("mix.matrix.identityExact", Arrays.deepEquals(x, xi));
        double[][] ix = multiply(eye, x);
        out.bl("mix.matrix.leftIdentityExact", Arrays.deepEquals(x, ix));
        double[][] zero = multiply(x, multiply(eye, zeros(n)));
        out.ii("mix.matrix.zeroHash", doubleHash(zero));
        double[][] scaled = new double[n][n];
        for (int i = 0; i < n; i++) {
            for (int j = 0; j < n; j++) scaled[i][j] = x[i][j] * 3.0;
        }
        double[][] direct = multiply(scaled, eye);
        out.bl("mix.matrix.scalarExact", Arrays.deepEquals(scaled, direct));
        double[][] self = multiply(x, x);
        out.bl("mix.matrix.repeatable", doubleHash(self) == doubleHash(z));
        return out.result();
    }

    static double[][] zeros(int n) {
        return new double[n][n];
    }

    static double[][] multiply(double[][] a, double[][] b) {
        int n = a.length;
        double[][] c = new double[n][n];
        for (int i = 0; i < n; i++) {
            for (int k = 0; k < n; k++) {
                double aik = a[i][k];
                for (int j = 0; j < n; j++) c[i][j] += aik * b[k][j];
            }
        }
        return c;
    }

    static long doubleHash(double[][] m) {
        long h = 0xCBF29CE484222325L;
        for (double[] row : m) {
            for (double v : row) h = h * 31 + Double.doubleToRawLongBits(v);
        }
        return h;
    }

    static String[] sieveTask() {
        LongMixLines out = new LongMixLines();
        int limit = 100000;
        boolean[] composite = new boolean[limit + 1];
        for (int p = 2; (long) p * p <= limit; p++) {
            if (!composite[p]) {
                for (int q = p * p; q <= limit; q += p) composite[q] = true;
            }
        }
        long count = 0;
        long sum = 0;
        int last = 0;
        int first = 0;
        long twins = 0;
        for (int i = 2; i <= limit; i++) {
            if (!composite[i]) {
                if (count == 0) first = i;
                count++;
                sum += i;
                last = i;
                if (i + 2 <= limit && !composite[i + 2]) twins++;
            }
        }
        out.ii("mix.sieve.limit", limit);
        out.ii("mix.sieve.first", first);
        out.ii("mix.sieve.count", count);
        out.ii("mix.sieve.sum", sum);
        out.ii("mix.sieve.last", last);
        out.ii("mix.sieve.twins", twins);
        long below1000 = 0;
        for (int i = 2; i < 1000; i++) if (!composite[i]) below1000++;
        out.ii("mix.sieve.below1000", below1000);
        out.ii("mix.sieve.sevenTenth", (composite[7] ? 0 : 1) * 10 + (composite[8] ? 0 : 2) + (composite[9] ? 0 : 3) + (composite[10] ? 0 : 4));
        return out.result();
    }

    static String[] hashTask() {
        LongMixLines out = new LongMixLines();
        HashMap<Long, String> map = new HashMap<>();
        for (int i = 0; i < 5000; i++) {
            map.put(Long.valueOf(i * 31L + 7), "v" + (i % 97));
            if (i % 3 == 0) map.remove(Long.valueOf((i - 1) * 31L + 7));
        }
        out.ii("mix.map.size", map.size());
        long getSum = 0;
        for (int i = 0; i < 5000; i += 7) {
            String v = map.get(Long.valueOf(i * 31L + 7));
            if (v != null) getSum += textHash(v);
        }
        out.ii("mix.map.getSum", getSum);
        TreeMap<Long, String> sorted = new TreeMap<>();
        for (Map.Entry<Long, String> e : map.entrySet()) sorted.put(e.getKey(), e.getValue());
        long sortedHash = 0;
        for (Map.Entry<Long, String> e : sorted.entrySet()) {
            sortedHash = sortedHash * 31 + e.getKey() + textHash(e.getValue());
        }
        out.ii("mix.map.sortedHash", sortedHash);
        map.put(null, "nullValue");
        out.bl("mix.map.nullKeyHeld", map.containsKey(null) && "nullValue".equals(map.get(null)));
        map.remove(null);
        out.bl("mix.map.nullKeyRemoved", !map.containsKey(null));
        Long k = Long.valueOf(99L * 31 + 7);
        map.put(k, "first");
        boolean replaced = map.replace(k, "missing", "second");
        out.bl("mix.map.replaceOldValue", !replaced && "first".equals(map.get(k)));
        map.replace(k, "first", "second");
        out.bl("mix.map.replaceWorks", "second".equals(map.get(k)));
        LinkedHashMap<Long, Integer> ordered = new LinkedHashMap<>();
        for (int i = 0; i < 500; i++) ordered.put(Long.valueOf((i * 131) % 500), i);
        long insertHash = 0;
        for (Map.Entry<Long, Integer> e : ordered.entrySet()) insertHash = insertHash * 31 + e.getKey() * 31 + e.getValue();
        out.ii("mix.map.insertionOrderHash", insertHash);
        out.ii("mix.map.insertionOrderSize", ordered.size());
        return out.result();
    }

    static String[] stringTask() {
        LongMixLines out = new LongMixLines();
        StringBuilder sb = new StringBuilder();
        long s = 0x1234ABCDFF1EL;
        for (int i = 0; i < 20000; i++) {
            s = next(s);
            switch ((int) (s % 5)) {
                case 0: sb.append((int) (s >>> 20)); break;
                case 1: sb.append((char) ('a' + (int) ((s >>> 20) % 26))); break;
                case 2: sb.append("mid-"); break;
                case 3: sb.append((long) (s >>> 11)); break;
                default: sb.append((double) ((s >>> 24) % 1000) / 4.0); break;
            }
        }
        String built = sb.toString();
        out.ii("mix.string.length", built.length());
        out.ii("mix.string.hash", textHash(built));
        StringBuilder big = new StringBuilder();
        for (int i = 0; i < 40; i++) big.append(built, i * 100, i * 100 + 90);
        out.ii("mix.string.bigLength", big.length());
        out.ii("mix.string.bigHash", textHash(big.toString()));
        out.ss("mix.string.format", String.format(Locale.ROOT, "%8.3f|%d|%s|%5.2e", -0.0625, 42, "x", 1234567.891));
        out.ss("mix.string.upper", "straße mixed CASE".toUpperCase(Locale.ROOT));
        out.ss("mix.string.lower", "MIXED CASE".toLowerCase(Locale.ROOT));
        String a = new StringBuilder("ab").append('c').toString();
        String b = "a" + "bc";
        out.bl("mix.string.concatEqual", a.equals(b) && a.hashCode() == b.hashCode());
        out.ii("mix.string.compareTo", ("abc".compareTo("abd") + "abc".compareTo("abc")) * 1000);
        out.ii("mix.string.subHash", textHash(built.substring(1000, 2000)));
        out.ss("mix.string.join", String.join(",", "one", "two", "three"));
        out.ii("mix.string.trimHash", textHash("  pad \t".trim()));
        return out.result();
    }

    static String[] bigintTask() {
        LongMixLines out = new LongMixLines();
        BigInteger two = BigInteger.valueOf(2);
        BigInteger pow = two.pow(500);
        out.ii("mix.big.powDigits", pow.toString().length());
        out.ii("mix.big.powHash", pow.hashCode());
        out.ii("mix.big.modPow", BigInteger.valueOf(3).modPow(BigInteger.valueOf(400), BigInteger.valueOf(1000000007L)).longValue());
        BigInteger fact = BigInteger.ONE;
        for (int i = 2; i <= 200; i++) fact = fact.multiply(BigInteger.valueOf(i));
        out.ii("mix.big.factorialDigits", fact.toString().length());
        out.ii("mix.big.factorialHash", fact.hashCode());
        BigInteger g = BigInteger.valueOf(462).gcd(BigInteger.valueOf(1071));
        out.ii("mix.big.gcd", g.longValue());
        out.ii("mix.big.lcm", BigInteger.valueOf(462).multiply(BigInteger.valueOf(1071)).divide(g).longValue());
        BigInteger[] dr = BigInteger.valueOf(-17).divideAndRemainder(BigInteger.valueOf(5));
        out.ii("mix.big.negativeQuotient", dr[0].longValue());
        out.ii("mix.big.negativeRemainder", dr[1].longValue());
        BigInteger sqrt = BigInteger.valueOf(10).pow(50).sqrt();
        out.ii("mix.big.sqrtHash", sqrt.hashCode());
        out.bl("mix.big.squareBack", sqrt.multiply(sqrt).equals(BigInteger.TEN.pow(100)));
        out.bl("mix.big.valueEqual", BigInteger.valueOf(7).multiply(BigInteger.TEN.pow(30)).add(BigInteger.ONE).hashCode()
                == new BigInteger("700000000000000000000000000001").hashCode());
        return out.result();
    }

    static String[] bitsetTask() {
        LongMixLines out = new LongMixLines();
        BitSet a = new BitSet();
        BitSet b = new BitSet();
        long s = 0xF1E2D3C4B5A69877L;
        for (int i = 0; i < 5000; i++) {
            s = next(s);
            if ((s & 1) != 0) a.set(i);
            if ((s & 4) != 0) b.set((i * 7) % 6000);
        }
        out.ii("mix.bits.countA", a.cardinality());
        out.ii("mix.bits.countB", b.cardinality());
        BitSet inter = (BitSet) a.clone();
        inter.and(b);
        out.ii("mix.bits.interCount", inter.cardinality());
        BitSet u = (BitSet) a.clone();
        u.or(b);
        out.ii("mix.bits.unionCount", u.cardinality());
        BitSet d = (BitSet) a.clone();
        d.andNot(b);
        out.ii("mix.bits.differenceCount", d.cardinality());
        BitSet unionAgain = (BitSet) a.clone();
        unionAgain.or(b);
        out.bl("mix.bits.unionStable", unionAgain.equals(u));
        u.flip(0, 6000);
        out.bl("mix.bits.flipChanges", !u.equals(unionAgain));
        BitSet copy = (BitSet) a.clone();
        out.bl("mix.bits.cloneEqual", copy.equals(a) && copy != a);
        long walk = 0;
        int idx = a.nextSetBit(0);
        while (idx >= 0) {
            walk = walk * 31 + idx;
            idx = a.nextSetBit(idx + 1);
        }
        out.ii("mix.bits.walkHash", walk);
        out.ii("mix.bits.longWords", a.toLongArray().length * 31 + (a.get(3) ? 1 : 0));
        out.bl("mix.bits.getBeyondEnd", !a.get(1 << 20) && !a.get(a.length() + 5));
        BitSet far = new BitSet();
        far.set(1 << 20);
        out.ii("mix.bits.farCardinality", far.cardinality());
        out.ii("mix.bits.farLength", far.length());
        BitSet empty = new BitSet();
        out.bl("mix.bits.empty", empty.isEmpty() && empty.cardinality() == 0 && !empty.get(0));
        try {
            empty.set(-1);
            out.ii("mix.bits.negativeSet", -1);
        } catch (RuntimeException e) {
            out.ss("mix.bits.negativeSet", e.getClass().getSimpleName() + " " + e.getMessage());
        }
        return out.result();
    }

    public static void main(String[] args) throws Exception {
        ExecutorService pool = Executors.newFixedThreadPool(THREADS);
        try {
            List<Callable<String[]>> jobs = new ArrayList<>();
            jobs.add(LongMix::sortTask);
            jobs.add(LongMix::jsonTask);
            jobs.add(LongMix::matrixTask);
            jobs.add(LongMix::sieveTask);
            jobs.add(LongMix::hashTask);
            jobs.add(LongMix::stringTask);
            jobs.add(LongMix::bigintTask);
            jobs.add(LongMix::bitsetTask);
            List<Future<String[]>> futures = pool.invokeAll(jobs);
            for (Future<String[]> f : futures) {
                for (String line : f.get()) System.out.println(line);
            }
        } finally {
            pool.shutdown();
        }
    }
}