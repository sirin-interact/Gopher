// A tokenizer, a small expression language with an AST and an interpreter
// with closures, run over a few thousand generated programs whose result is
// known from the generator, plus string building, splitting, interning and
// regular expressions. Errors in the middle of a program are part of the
// output instead of stopping the run.
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

public class LongText {
    // xorshift64 star with a fixed seed, so every run and machine agrees.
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

    static String f(String fmt, Object... args) {
        return String.format(Locale.ROOT, fmt, args);
    }

    static class LongTextError extends RuntimeException {
        LongTextError(String message) {
            super(message);
        }
    }

    // Token types of the expression language.
    static final int T_EOF = 0;
    static final int T_IDENT = 1;
    static final int T_NUM = 2;
    static final int T_OP = 3;
    static final int T_LPAREN = 4;
    static final int T_RPAREN = 5;
    static final int T_ARROW = 6;
    static final int T_QMARK = 7;
    static final int T_COLON = 8;
    static final int T_KW = 9;

    static class LongTextTok {
        int type;
        String text;
        long num;
    }

    static LongTextTok[] tokenize(String src) {
        List<LongTextTok> out = new ArrayList<>();
        int i = 0;
        while (i < src.length()) {
            char c = src.charAt(i);
            if (c == ' ' || c == '\n' || c == '\t') {
                i++;
            } else if (c == '#') {
                while (i < src.length() && src.charAt(i) != '\n') {
                    i++;
                }
            } else if (Character.isLetter(c) || c == '_') {
                int start = i;
                while (i < src.length()
                        && (Character.isLetterOrDigit(src.charAt(i)) || src.charAt(i) == '_')) {
                    i++;
                }
                String word = src.substring(start, i);
                LongTextTok t = new LongTextTok();
                if (word.equals("let") || word.equals("in") || word.equals("fn")
                        || word.equals("if")) {
                    t.type = T_KW;
                } else {
                    t.type = T_IDENT;
                }
                t.text = word;
                out.add(t);
            } else if (c >= '0' && c <= '9') {
                long value = 0;
                while (i < src.length() && Character.isDigit(src.charAt(i))) {
                    value = value * 10 + (src.charAt(i) - '0');
                    i++;
                }
                LongTextTok t = new LongTextTok();
                t.type = T_NUM;
                t.num = value;
                t.text = Long.toString(value);
                out.add(t);
            } else if (c == '-' && i + 1 < src.length() && src.charAt(i + 1) == '>') {
                LongTextTok t = new LongTextTok();
                t.type = T_ARROW;
                t.text = "->";
                i += 2;
                out.add(t);
            } else if (c == '(' || c == ')' || c == '?' || c == ':' || c == ','
                    || c == '+' || c == '-' || c == '*' || c == '/' || c == '%'
                    || c == '>' || c == '<' || c == '=') {
                LongTextTok t = new LongTextTok();
                if (c == '(') {
                    t.type = T_LPAREN;
                } else if (c == ')') {
                    t.type = T_RPAREN;
                } else if (c == '?') {
                    t.type = T_QMARK;
                } else if (c == ':') {
                    t.type = T_COLON;
                } else {
                    t.type = T_OP;
                }
                t.text = String.valueOf(c);
                i++;
                out.add(t);
            } else {
                LongTextTok t = new LongTextTok();
                t.type = -1;
                t.text = String.valueOf(c);
                i++;
                out.add(t);
            }
        }
        LongTextTok end = new LongTextTok();
        end.type = T_EOF;
        end.text = "";
        out.add(end);
        return out.toArray(new LongTextTok[0]);
    }

    // AST kinds. LET carries the value in kids[0], the body in kids[1].
    static final int K_NUM = 1;
    static final int K_VAR = 2;
    static final int K_BIN = 10;
    static final int K_NEG = 11;
    static final int K_LET = 12;
    static final int K_LAM = 13;
    static final int K_CALL = 14;
    static final int K_IF = 15;
    // Operator codes for K_BIN.
    static final int O_ADD = 0;
    static final int O_SUB = 1;
    static final int O_MUL = 2;
    static final int O_DIV = 3;
    static final int O_MOD = 4;
    static final int O_GT = 5;
    static final int O_LT = 6;

    static class LongTextAst {
        int kind;
        int op;
        long num;
        String name;
        LongTextAst[] kids;
    }

    static final class LongTextParser {
        final LongTextTok[] toks;
        int pos;
        long tokensSeen;
        long tokenHash;

        LongTextParser(LongTextTok[] toks) {
            this.toks = toks;
        }

        LongTextTok peek() {
            return toks[pos];
        }

        LongTextTok take() {
            LongTextTok t = toks[pos];
            tokensSeen++;
            tokenHash = tokenHash * 31 + mix(t.type * 131L + t.text.hashCode() * 7L + t.num);
            pos++;
            return t;
        }

        LongTextAst num(long value) {
            LongTextAst a = new LongTextAst();
            a.kind = K_NUM;
            a.num = value;
            return a;
        }

        LongTextAst error(String message) {
            throw new LongTextError(message);
        }

        LongTextAst parseExpr() {
            return parseComparison();
        }

        LongTextAst parseComparison() {
            LongTextAst left = parseAdditive();
            while (peek().type == T_OP && (peek().text.equals(">") || peek().text.equals("<"))) {
                LongTextTok opTok = take();
                LongTextAst right = parseAdditive();
                LongTextAst a = new LongTextAst();
                a.kind = K_BIN;
                a.op = opTok.text.equals(">") ? O_GT : O_LT;
                a.kids = new LongTextAst[] {left, right};
                left = a;
            }
            return left;
        }

        LongTextAst parseAdditive() {
            LongTextAst left = parseMultiplicative();
            while (peek().type == T_OP && (peek().text.equals("+") || peek().text.equals("-"))) {
                LongTextTok opTok = take();
                LongTextAst right = parseMultiplicative();
                LongTextAst a = new LongTextAst();
                a.kind = K_BIN;
                a.op = opTok.text.equals("+") ? O_ADD : O_SUB;
                a.kids = new LongTextAst[] {left, right};
                left = a;
            }
            return left;
        }

        LongTextAst parseMultiplicative() {
            LongTextAst left = parseUnary();
            while (peek().type == T_OP
                    && (peek().text.equals("*") || peek().text.equals("/")
                        || peek().text.equals("%"))) {
                LongTextTok opTok = take();
                LongTextAst right = parseUnary();
                LongTextAst a = new LongTextAst();
                a.kind = K_BIN;
                a.op = opTok.text.equals("*") ? O_MUL
                        : opTok.text.equals("/") ? O_DIV : O_MOD;
                a.kids = new LongTextAst[] {left, right};
                left = a;
            }
            return left;
        }

        LongTextAst parseUnary() {
            if (peek().type == T_OP && peek().text.equals("-")) {
                take();
                LongTextAst a = new LongTextAst();
                a.kind = K_NEG;
                a.kids = new LongTextAst[] {parseUnary()};
                return a;
            }
            return parseCall();
        }

        LongTextAst parseCall() {
            LongTextAst head = parsePrimary();
            while (peek().type == T_LPAREN) {
                take();
                LongTextAst arg = parseExpr();
                if (peek().type != T_RPAREN) {
                    error("missing closing paren in call");
                }
                take();
                LongTextAst a = new LongTextAst();
                a.kind = K_CALL;
                a.kids = new LongTextAst[] {head, arg};
                head = a;
            }
            return head;
        }

        LongTextAst parsePrimary() {
            LongTextTok t = take();
            switch (t.type) {
                case T_NUM:
                    return num(t.num);
                case T_IDENT: {
                    LongTextAst a = new LongTextAst();
                    a.kind = K_VAR;
                    a.name = t.text;
                    return a;
                }
                case T_LPAREN: {
                    LongTextAst inner = parseExpr();
                    if (peek().type != T_RPAREN) {
                        error("missing closing paren");
                    }
                    take();
                    return inner;
                }
                case T_KW:
                    if (t.text.equals("let")) {
                        LongTextTok name = take();
                        if (name.type != T_IDENT) {
                            error("let without a name");
                        }
                        if (peek().type != T_OP || !peek().text.equals("=")) {
                            error("let without equals");
                        }
                        take();
                        LongTextAst value = parseExpr();
                        if (peek().type != T_KW || !peek().text.equals("in")) {
                            error("let without in");
                        }
                        take();
                        LongTextAst body = parseExpr();
                        LongTextAst a = new LongTextAst();
                        a.kind = K_LET;
                        a.name = name.text;
                        a.kids = new LongTextAst[] {value, body};
                        return a;
                    }
                    if (t.text.equals("fn")) {
                        LongTextTok name = take();
                        if (name.type != T_IDENT) {
                            error("fn without a parameter");
                        }
                        if (peek().type != T_ARROW) {
                            error("fn without arrow");
                        }
                        take();
                        LongTextAst body = parseExpr();
                        LongTextAst a = new LongTextAst();
                        a.kind = K_LAM;
                        a.name = name.text;
                        a.kids = new LongTextAst[] {body};
                        return a;
                    }
                    if (t.text.equals("if")) {
                        LongTextAst cond = parseExpr();
                        if (peek().type != T_QMARK) {
                            error("if without question mark");
                        }
                        take();
                        LongTextAst then = parseExpr();
                        if (peek().type != T_COLON) {
                            error("if without colon");
                        }
                        take();
                        LongTextAst otherwise = parseExpr();
                        LongTextAst a = new LongTextAst();
                        a.kind = K_IF;
                        a.kids = new LongTextAst[] {cond, then, otherwise};
                        return a;
                    }
                    error("unknown keyword " + t.text);
                default:
                    error("unexpected token " + t.text);
                    return null;
            }
        }
    }

    // A variable binding with a link to the enclosing environment, which is
    // what makes the closures capture their definition environment.
    static class LongTextEnv {
        final LongTextEnv parent;
        final String name;
        final long value;

        LongTextEnv(LongTextEnv parent, String name, long value) {
            this.parent = parent;
            this.name = name;
            this.value = value;
        }

        long lookup(String key) {
            LongTextEnv e = this;
            while (e != null) {
                if (e.name.equals(key)) {
                    return e.value;
                }
                e = e.parent;
            }
            throw new LongTextError("undefined variable " + key);
        }

        LongTextEnv bind(String name, long value) {
            return new LongTextEnv(this, name, value);
        }
    }

    static class LongTextFun {
        final LongTextAst body;
        final LongTextEnv env;
        final String param;

        LongTextFun(LongTextAst body, LongTextEnv env, String param) {
            this.body = body;
            this.env = env;
            this.param = param;
        }
    }

    static long evalSteps;
    static long evalHash;

    // A value is either a Long or a LongTextFun, which is what a closure is.
    static Object eval(LongTextAst a, LongTextEnv env) {
        evalSteps++;
        evalHash = mix(evalHash + a.kind * 1000003L);
        switch (a.kind) {
            case K_NUM:
                return Long.valueOf(a.num);
            case K_VAR:
                return Long.valueOf(env.lookup(a.name));
            case K_NEG:
                return Long.valueOf(-((Long) eval(a.kids[0], env)).longValue());
            case K_BIN: {
                // Both sides run left to right, so a wrong evaluation order
                // shows up in the evaluation hash.
                long left = ((Long) eval(a.kids[0], env)).longValue();
                long right = ((Long) eval(a.kids[1], env)).longValue();
                switch (a.op) {
                    case O_ADD:
                        return Long.valueOf(left + right);
                    case O_SUB:
                        return Long.valueOf(left - right);
                    case O_MUL:
                        return Long.valueOf(left * right);
                    case O_DIV:
                        if (right == 0) {
                            throw new ArithmeticException("/ by zero");
                        }
                        return Long.valueOf(left / right);
                    case O_MOD:
                        if (right == 0) {
                            throw new ArithmeticException("/ by zero");
                        }
                        return Long.valueOf(left % right);
                    case O_GT:
                        return Long.valueOf(left > right ? 1 : 0);
                    default:
                        return Long.valueOf(left < right ? 1 : 0);
                }
            }
            case K_LET: {
                long value = ((Long) eval(a.kids[0], env)).longValue();
                return eval(a.kids[1], env.bind(a.name, value));
            }
            case K_LAM:
                return new LongTextFun(a.kids[0], env, a.name);
            case K_CALL: {
                Object fun = eval(a.kids[0], env);
                long arg = ((Long) eval(a.kids[1], env)).longValue();
                if (!(fun instanceof LongTextFun)) {
                    throw new LongTextError("not a function");
                }
                LongTextFun f = (LongTextFun) fun;
                return eval(f.body, f.env.bind(f.param, arg));
            }
            default: {
                long cond = ((Long) eval(a.kids[0], env)).longValue();
                return cond != 0 ? eval(a.kids[1], env) : eval(a.kids[2], env);
            }
        }
    }

    static long run(LongTextTok[] toks) {
        LongTextParser parser = new LongTextParser(toks);
        LongTextAst ast = parser.parseExpr();
        if (parser.peek().type != T_EOF) {
            throw new LongTextError("trailing tokens after the expression");
        }
        evalSteps = 0;
        evalHash = 7;
        Object result = eval(ast, new LongTextEnv(null, "", 0));
        if (result instanceof LongTextFun) {
            throw new LongTextError("result is a closure");
        }
        return (Long) result;
    }

    // A generated program with the value it must produce, computed by the
    // generator itself so the interpreter is checked against the same
    // arithmetic and not against itself.
    static class LongTextGen {
        String source;
        long expected;
        boolean expectOk;
    }

    static LongTextGen generate() {
        LongTextGen g = new LongTextGen();
        g.expectOk = true;
        long c0 = 1 + randInt(997);
        long c1 = 1 + randInt(997);
        long c2 = 1 + randInt(997);
        int variant = randInt(7);
        StringBuilder sb = new StringBuilder();
        switch (variant) {
            case 0: {
                long v1 = c0 + c1;
                long v2 = v1 * c2;
                long f = v2 * c1 + c2;
                sb.append("let v0 = ").append(c0).append(" in let v1 = v0 + ")
                        .append(c1).append(" in let v2 = v1 * ").append(c2)
                        .append(" in let f = fn x -> x * ").append(c1).append(" + ")
                        .append(c2).append(" in f(v2) + v0");
                g.expected = f + c0;
                break;
            }
            case 1: {
                sb.append("let mk = fn k -> fn x -> x + k in let g = mk(")
                        .append(c1).append(") in g(").append(c2).append(") * 2 - ")
                        .append(c0);
                g.expected = (c2 + c1) * 2 - c0;
                break;
            }
            case 2: {
                sb.append("let v = ").append(c0).append(" in let v = v * ").append(c1)
                        .append(" in let v = v - ").append(c2).append(" in v");
                g.expected = c0 * c1 - c2;
                break;
            }
            case 3: {
                long v = c0 * c1;
                long r = v > c2 ? v - c2 : c2 - v;
                sb.append("let v = ").append(c0).append(" * ").append(c1)
                        .append(" in if v > ").append(c2).append(" ? v - ").append(c2)
                        .append(" : ").append(c2).append(" - v");
                g.expected = r;
                break;
            }
            case 4: {
                sb.append("let f = fn a -> fn b -> a * 1000 + b in f(").append(c0)
                        .append(")(").append(c1).append(") + f(").append(c1)
                        .append(")(").append(c0).append(")");
                g.expected = (c0 * 1000 + c1) + (c1 * 1000 + c0);
                break;
            }
            case 5: {
                long v = c0 * c1;
                sb.append("let v = ").append(c0).append(" * ").append(c1)
                        .append(" in v / ").append(c2).append(" + v % ").append(c2);
                g.expected = v / c2 + v % c2;
                break;
            }
            default: {
                sb.append("let v = ").append(c0).append(" in -v + -(- ").append(c1)
                        .append(") * 2");
                g.expected = -c0 + 2 * c1;
                break;
            }
        }
        g.source = sb.toString();
        return g;
    }

    static long textHash(String s) {
        long h = 0xCBF29CE484222325L;
        for (int i = 0; i < s.length(); i++) {
            h = (h ^ s.charAt(i)) * 0x100000001B3L;
        }
        return mix(h);
    }

    static void fixtures() {
        String[][] cases = {
            {"1 + 2 * 3", "7"},
            {"(1 + 2) * 3", "9"},
            {"let a = 5 in let b = a * a in b + a", "30"},
            {"let f = fn x -> x + 1 in f(f(1))", "3"},
            {"let mk = fn k -> fn x -> x * k in let g = mk(7) in g(6)", "42"},
            {"10 / 3", "3"},
            {"10 % 3", "1"},
            {"-7 + 3", "-4"},
            {"2 * -3", "-6"},
            {"if 3 > 2 ? 5 : 6", "5"},
            {"if 0 > 1 ? 5 : 6", "6"},
            {"let f = fn x -> fn y -> x - y in f(10)(2)", "8"},
            {"let x = 2 in let x = x * 5 in x", "10"},
            {"5 > 3 > 1 > 0", "0"},
            {"1 / 0", "error"},
            {"let v = missing in v", "error"},
            {"fn x -> x", "error"},
            {"1 + )", "error"},
            {"", "error"},
        };
        for (int i = 0; i < cases.length; i++) {
            String src = cases[i][0];
            try {
                long value = run(tokenize(src));
                fixOk += Long.toString(value).equals(cases[i][1]) ? 1 : 0;
                str("fix" + i, Long.toString(value) + " expected " + cases[i][1]);
            } catch (RuntimeException t) {
                fixErr += "error".equals(cases[i][1]) ? 1 : 0;
                str("fix" + i, t.getClass().getName() + " " + t.getMessage());
            }
        }
        ii("fix.valuesMatched", fixOk);
        ii("fix.errorsMatched", fixErr);
    }

    static long fixOk;
    static long fixErr;

    static void tokenizeSample() {
        String src = "let speed = 3 * (base + 7) fn double -> speed % 100 > 2 # a comment\n"
                + "let x = -12 + (speed) in double(x) + base < 4 = 5";
        LongTextTok[] toks = tokenize(src);
        long ids = 0;
        long nums = 0;
        long ops = 0;
        long kws = 0;
        long others = 0;
        long h = 5;
        for (LongTextTok t : toks) {
            h = h * 31 + mix(t.type * 131L + t.text.hashCode() * 7L + t.num);
            switch (t.type) {
                case T_IDENT:
                    ids++;
                    break;
                case T_NUM:
                    nums++;
                    break;
                case T_OP:
                case T_LPAREN:
                case T_RPAREN:
                case T_ARROW:
                case T_QMARK:
                case T_COLON:
                    ops++;
                    break;
                case T_KW:
                    kws++;
                    break;
                default:
                    others++;
                    break;
            }
        }
        str("token.sample", src.toUpperCase(Locale.ROOT));
        ii("token.count", toks.length);
        ii("token.identifiers", ids);
        ii("token.numbers", nums);
        ii("token.operators", ops);
        ii("token.keywords", kws);
        ii("token.other", others);
        ii("token.hash", h);
    }

    static void regexSection() {
        Matcher digits = Pattern.compile("\\d+").matcher("ab12c345d");
        long count = 0;
        long sum = 0;
        while (digits.find()) {
            count++;
            sum += Long.parseLong(digits.group());
        }
        ii("regex.digitMatches", count);
        ii("regex.digitSum", sum);
        Matcher swap = Pattern.compile("(\\w)@(\\w+)").matcher("a@bc,d@efg");
        StringBuilder out = new StringBuilder();
        while (swap.find()) {
            out.append(swap.group(2)).append(swap.group(1)).append(';');
        }
        str("regex.swapped", out.toString());
        Matcher ci = Pattern.compile("\\w+ing", Pattern.CASE_INSENSITIVE).matcher("Running walk SING ring");
        long ciCount = 0;
        while (ci.find()) {
            ciCount++;
        }
        ii("regex.insensitive", ciCount);
        String[] parts = Pattern.compile("\\s*,\\s*").split("a , b,c ,, d");
        ii("regex.splitParts", parts.length);
        ii("regex.splitHash", textHash(String.join("|", parts)));
        String vowelFree = Pattern.compile("[aeiou]").matcher("the quick").replaceAll("u");
        ii("regex.replaceAllLen", vowelFree.length());
        str("regex.vowels", vowelFree);
        Matcher quote = Pattern.compile(Pattern.quote("a+b")).matcher("a+b");
        ii("regex.quoted", quote.matches() ? 1 : 0);
        ii("regex.unquoted", Pattern.compile("a+b").matcher("a+b").matches() ? 1 : 0);
        ii("regex.emptySplit", "".split(",", -1).length);
        ii("regex.matchesAll", Pattern.compile("[a-z]+").matcher("abc").matches() ? 1 : 0);
    }

    static void internSection() {
        HashSet<String> seen = new HashSet<>();
        long lenSum = 0;
        long h = 3;
        long sameRef = 0;
        for (int i = 0; i < 2000; i++) {
            String s = ("var" + (i % 53)).intern();
            String t = new StringBuilder("var").append(i % 53).toString().intern();
            sameRef += s == t ? 1 : 0;
            seen.add(s);
            lenSum += s.length();
            h = mix(h + textHash(s));
        }
        ii("intern.rounds", 2000);
        ii("intern.unique", seen.size());
        ii("intern.lenSum", lenSum);
        ii("intern.hash", h);
        ii("intern.sameRef", sameRef);
    }

    static void splitSection() {
        String s = "alpha,beta,,gamma,";
        String[] trimmed = s.split(",");
        String[] kept = s.split(",", -1);
        ii("split.parts", trimmed.length);
        ii("split.partsKeep", kept.length);
        String joined = String.join("-", kept);
        ii("split.joinHash", textHash(joined));
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < 300; i++) {
            sb.append(i % 7).append(';');
        }
        ii("split.buildLength", sb.length());
        ii("split.buildHash", textHash(sb.toString()));
        String reversed = sb.reverse().toString();
        ii("split.reverseHash", textHash(reversed));
        str("split.upperFirst", f("%s/%s", trimmed[0].toUpperCase(Locale.ROOT), trimmed[3]));
        String[] digits = "3x1x4x1x5".split("x");
        long dsum = 0;
        for (String d : digits) {
            dsum += Long.parseLong(d);
        }
        ii("split.digitSum", dsum);
        ii("split.emptyParts", "".split(",", -1).length);
        ii("split.noSep", "abc".split(",").length);
    }

    static void batches() {
        rnd = 0x9E3779B97F4A7C15L ^ 0x2545F4914F6CDD1DL;
        int batch = 250;
        for (int from = 0; from < 3000; from += batch) {
            long srcHash = 0;
            long tokHash = 0;
            long resSum = 0;
            long ok = 0;
            long err = 0;
            long mism = 0;
            long evalSum = 0;
            long evalH = 0;
            long identC = 0;
            long numC = 0;
            long opC = 0;
            for (int id = from; id < from + batch; id++) {
                LongTextGen g;
                if (id % 50 == 47) {
                    g = new LongTextGen();
                    g.source = "1 + )";
                    g.expectOk = false;
                } else if (id % 97 == 11) {
                    g = new LongTextGen();
                    g.source = "let v = 5 in v / 0 + 1";
                    g.expectOk = false;
                } else {
                    g = generate();
                }
                srcHash = mix(srcHash + textHash(g.source));
                LongTextTok[] toks = tokenize(g.source);
                for (LongTextTok t : toks) {
                    tokHash = tokHash * 31 + mix(t.type * 131L + t.text.hashCode() * 7L + t.num);
                    if (t.type == T_IDENT) {
                        identC++;
                    } else if (t.type == T_NUM) {
                        numC++;
                    } else {
                        opC++;
                    }
                }
                try {
                    long v = run(toks);
                    ok++;
                    resSum += v;
                    evalSum += evalSteps;
                    evalH = mix(evalH + evalHash);
                    if (g.expectOk && v != g.expected) {
                        mism++;
                    }
                } catch (RuntimeException t) {
                    err++;
                    if (firstError == null) {
                        firstError = t.getClass().getName() + " " + t.getMessage();
                    }
                    if (g.expectOk) {
                        mism++;
                    }
                }
            }
            ii("batch.progs", from / batch + 1);
            ii("batch.srcHash", srcHash);
            ii("batch.tokHash", tokHash);
            ii("batch.identifiers", identC);
            ii("batch.numbers", numC);
            ii("batch.operators", opC);
            ii("batch.evaluated", ok);
            ii("batch.failed", err);
            ii("batch.mismatches", mism);
            ii("batch.evalSteps", evalSum);
            ii("batch.evalHash", evalH);
        }
    }

    static String firstError;

    public static void main(String[] args) {
        fixtures();
        tokenizeSample();
        regexSection();
        internSection();
        splitSection();
        batches();
        if (firstError == null) {
            ii("error.firstSeen", 0);
        } else {
            ii("error.firstSeen", 1);
            str("error.first", firstError);
        }
    }
}