// Lexer, parser, optimiser and evaluator for arithmetic expressions plus a
// stack machine that has to reach the same results.
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

public class AppExpr {

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    static String fmt(double v) {
        return Double.toString(v);
    }

    public static void main(String[] args) {
        lexing();
        parsing();
        evaluating();
        optimising();
        machine();
        errorCases();
    }

    static final class AppExprException extends Exception {
        AppExprException(String message) {
            super(message);
        }
    }

    // ------------------------------------------------------------------- lexer

    enum AppExprKind { NUMBER, IDENT, OP, LPAREN, RPAREN, COMMA, EOF }

    record AppExprTok(String text, AppExprKind kind, int line, int col) {
        String show() {
            return text + "/" + kind;
        }
    }

    static final class AppExprLexer {
        private final String src;
        private int pos;

        AppExprLexer(String src) {
            this.src = src;
        }

        List<AppExprTok> tokenize() throws AppExprException {
            List<AppExprTok> out = new ArrayList<>();
            while (true) {
                skipWs();
                if (pos >= src.length()) {
                    out.add(new AppExprTok("<eof>", AppExprKind.EOF, line(), col()));
                    return out;
                }
                char c = src.charAt(pos);
                if (isDigit(c) || (c == '.' && pos + 1 < src.length() && isDigit(src.charAt(pos + 1)))) {
                    number(out);
                } else if (isIdentStart(c)) {
                    int start = pos;
                    while (pos < src.length() && isIdentPart(src.charAt(pos))) {
                        pos++;
                    }
                    out.add(new AppExprTok(src.substring(start, pos), AppExprKind.IDENT, line(), col()));
                } else {
                    operator(out);
                }
            }
        }

        private void number(List<AppExprTok> out) throws AppExprException {
            int start = pos;
            while (pos < src.length() && isDigit(src.charAt(pos))) {
                pos++;
            }
            if (pos < src.length() && src.charAt(pos) == '.') {
                pos++;
                while (pos < src.length() && isDigit(src.charAt(pos))) {
                    pos++;
                }
            }
            String text = src.substring(start, pos);
            if (pos < src.length() && (isIdentPart(src.charAt(pos)) || src.charAt(pos) == '.')) {
                throw error(pos, "malformed number '" + text + src.charAt(pos) + "'");
            }
            out.add(new AppExprTok(text, AppExprKind.NUMBER, line(), col()));
        }

        private void operator(List<AppExprTok> out) throws AppExprException {
            char c = src.charAt(pos);
            int startLine = line();
            int startCol = col();
            AppExprKind kind;
            switch (c) {
                case '+': case '-': case '*': case '/': case '^':
                    kind = AppExprKind.OP;
                    break;
                case '(':
                    kind = AppExprKind.LPAREN;
                    break;
                case ')':
                    kind = AppExprKind.RPAREN;
                    break;
                case ',':
                    kind = AppExprKind.COMMA;
                    break;
                default:
                    throw error(pos, "unexpected character '" + c + "'");
            }
            pos++;
            out.add(new AppExprTok(String.valueOf(c), kind, startLine, startCol));
        }

        private void skipWs() {
            while (pos < src.length() && Character.isWhitespace(src.charAt(pos))) {
                pos++;
            }
        }

        private int line() {
            int n = 1;
            for (int i = 0; i < pos && i < src.length(); i++) {
                if (src.charAt(i) == '\n') {
                    n++;
                }
            }
            return n;
        }

        private int col() {
            int n = 1;
            for (int i = 0; i < pos && i < src.length(); i++) {
                if (src.charAt(i) == '\n') {
                    n = 1;
                } else {
                    n++;
                }
            }
            return n;
        }

        private AppExprException error(int at, String msg) {
            int save = pos;
            pos = at;
            AppExprException e = new AppExprException(
                    String.format(Locale.ROOT, "%s at line %d column %d", msg, line(), col()));
            pos = save;
            return e;
        }

        private static boolean isDigit(char c) {
            return c >= '0' && c <= '9';
        }

        private static boolean isIdentStart(char c) {
            return Character.isLetter(c) || c == '_';
        }

        private static boolean isIdentPart(char c) {
            return Character.isLetterOrDigit(c) || c == '_';
        }
    }

    static List<AppExprTok> lex(String src) throws AppExprException {
        return new AppExprLexer(src).tokenize();
    }

    static String showTokens(List<AppExprTok> toks) {
        List<String> parts = new ArrayList<>();
        for (AppExprTok t : toks) {
            parts.add(t.show());
        }
        return String.join(" ", parts);
    }

    // --------------------------------------------------------------------- AST

    sealed interface AppExprNode permits AppExprNum, AppExprVar, AppExprNeg,
            AppExprAdd, AppExprSub, AppExprMul, AppExprDiv, AppExprPow, AppExprCall {}

    record AppExprNum(double value) implements AppExprNode {}

    record AppExprVar(String name) implements AppExprNode {}

    record AppExprNeg(AppExprNode inner) implements AppExprNode {}

    record AppExprAdd(AppExprNode left, AppExprNode right) implements AppExprNode {}

    record AppExprSub(AppExprNode left, AppExprNode right) implements AppExprNode {}

    record AppExprMul(AppExprNode left, AppExprNode right) implements AppExprNode {}

    record AppExprDiv(AppExprNode left, AppExprNode right) implements AppExprNode {}

    record AppExprPow(AppExprNode base, AppExprNode exponent) implements AppExprNode {}

    record AppExprCall(String fn, List<AppExprNode> args) implements AppExprNode {}

    static AppExprNode call(String fn, AppExprNode... args) {
        return new AppExprCall(fn, new ArrayList<>(List.of(args)));
    }

    static String show(AppExprNode e) {
        return switch (e) {
            case AppExprNum n -> "Num(" + fmt(n.value()) + ")";
            case AppExprVar v -> "Var(" + v.name() + ")";
            case AppExprNeg n -> "Neg(" + show(n.inner()) + ")";
            case AppExprAdd a -> "Add(" + show(a.left()) + ", " + show(a.right()) + ")";
            case AppExprSub a -> "Sub(" + show(a.left()) + ", " + show(a.right()) + ")";
            case AppExprMul a -> "Mul(" + show(a.left()) + ", " + show(a.right()) + ")";
            case AppExprDiv a -> "Div(" + show(a.left()) + ", " + show(a.right()) + ")";
            case AppExprPow a -> "Pow(" + show(a.base()) + ", " + show(a.exponent()) + ")";
            case AppExprCall c -> {
                List<String> parts = new ArrayList<>();
                for (AppExprNode arg : c.args()) {
                    parts.add(show(arg));
                }
                yield c.fn() + "(" + String.join(", ", parts) + ")";
            }
        };
    }

    // ------------------------------------------------------------------ parser

    static final class AppExprParser {
        private final List<AppExprTok> toks;
        private int pos;

        AppExprParser(List<AppExprTok> toks) {
            this.toks = toks;
        }

        AppExprNode parse() throws AppExprException {
            AppExprNode e = expression();
            if (peek().kind() != AppExprKind.EOF) {
                throw error("unexpected token '" + peek().text() + "'");
            }
            return e;
        }

        private AppExprTok peek() {
            return toks.get(pos);
        }

        private AppExprException error(String msg) {
            AppExprTok t = peek();
            return new AppExprException(String.format(Locale.ROOT, "%s at line %d column %d",
                    msg, t.line(), t.col()));
        }

        private boolean eatKind(AppExprKind kind) {
            if (peek().kind() == kind) {
                pos++;
                return true;
            }
            return false;
        }

        private boolean eatOp(String text) {
            AppExprTok t = peek();
            if (t.kind() == AppExprKind.OP && t.text().equals(text)) {
                pos++;
                return true;
            }
            return false;
        }

        // expression := term (('+' | '-') term)*
        private AppExprNode expression() throws AppExprException {
            AppExprNode left = term();
            while (true) {
                if (eatOp("+")) {
                    left = new AppExprAdd(left, term());
                } else if (eatOp("-")) {
                    left = new AppExprSub(left, term());
                } else {
                    return left;
                }
            }
        }

        // term := unary (('*' | '/') unary)*
        private AppExprNode term() throws AppExprException {
            AppExprNode left = unary();
            while (true) {
                if (eatOp("*")) {
                    left = new AppExprMul(left, unary());
                } else if (eatOp("/")) {
                    left = new AppExprDiv(left, unary());
                } else {
                    return left;
                }
            }
        }

        // unary := '-' unary | power
        private AppExprNode unary() throws AppExprException {
            if (eatOp("-")) {
                return new AppExprNeg(unary());
            }
            return power();
        }

        // power := primary ('^' unary)?   (right associative, minus binds looser)
        private AppExprNode power() throws AppExprException {
            AppExprNode base = primary();
            if (eatOp("^")) {
                return new AppExprPow(base, unary());
            }
            return base;
        }

        private AppExprNode primary() throws AppExprException {
            AppExprTok t = peek();
            switch (t.kind()) {
                case NUMBER:
                    pos++;
                    return new AppExprNum(Double.parseDouble(t.text()));
                case IDENT: {
                    pos++;
                    if (!eatKind(AppExprKind.LPAREN)) {
                        return new AppExprVar(t.text());
                    }
                    List<AppExprNode> args = new ArrayList<>();
                    if (!eatKind(AppExprKind.RPAREN)) {
                        while (true) {
                            args.add(expression());
                            if (eatKind(AppExprKind.COMMA)) {
                                continue;
                            }
                            if (eatKind(AppExprKind.RPAREN)) {
                                break;
                            }
                            throw error("expected ',' or ')' in call");
                        }
                    }
                    return new AppExprCall(t.text(), args);
                }
                case LPAREN: {
                    pos++;
                    AppExprNode inner = expression();
                    if (!eatKind(AppExprKind.RPAREN)) {
                        throw error("expected ')'");
                    }
                    return inner;
                }
                default:
                    throw error("expected a number, name or '(' but found '" + t.text() + "'");
            }
        }
    }

    static AppExprNode parse(String src) throws AppExprException {
        return new AppExprParser(lex(src)).parse();
    }

    // -------------------------------------------------------------- evaluator

    // Fixed values, so every run and every machine sees the same numbers.
    static Map<String, Double> variables() {
        Map<String, Double> vars = new LinkedHashMap<>();
        vars.put("x", 2.5);
        vars.put("y", -4.0);
        vars.put("z", -0.0);
        vars.put("pi", Math.PI);
        vars.put("e", Math.E);
        return vars;
    }

    static final class AppExprCtx {
        final Map<String, Double> vars;
        final List<String> order;

        AppExprCtx(Map<String, Double> vars) {
            this(vars, null);
        }

        AppExprCtx(Map<String, Double> vars, List<String> order) {
            this.vars = vars;
            this.order = order;
        }
    }

    static double eval(AppExprNode e, AppExprCtx ctx) throws AppExprException {
        switch (e) {
            case AppExprNum n -> {
                return n.value();
            }
            case AppExprVar v -> {
                Double value = ctx.vars.get(v.name());
                if (value == null) {
                    throw new AppExprException("unknown variable '" + v.name() + "'");
                }
                if (ctx.order != null) {
                    ctx.order.add(v.name());
                }
                return value;
            }
            case AppExprNeg n -> {
                return -eval(n.inner(), ctx);
            }
            case AppExprAdd a -> {
                return eval(a.left(), ctx) + eval(a.right(), ctx);
            }
            case AppExprSub a -> {
                return eval(a.left(), ctx) - eval(a.right(), ctx);
            }
            case AppExprMul a -> {
                return eval(a.left(), ctx) * eval(a.right(), ctx);
            }
            case AppExprDiv a -> {
                return eval(a.left(), ctx) / eval(a.right(), ctx);
            }
            case AppExprPow a -> {
                return Math.pow(eval(a.base(), ctx), eval(a.exponent(), ctx));
            }
            case AppExprCall c -> {
                return evalCall(c, ctx);
            }
        }
    }

    static double evalCall(AppExprCall c, AppExprCtx ctx) throws AppExprException {
        double[] args = new double[c.args().size()];
        for (int i = 0; i < args.length; i++) {
            args[i] = eval(c.args().get(i), ctx);
        }
        return applyFn(c.fn(), args);
    }

    static double applyFn(String fn, double[] args) throws AppExprException {
        switch (fn) {
            case "sin":
                arity(fn, args, 1);
                return Math.sin(args[0]);
            case "cos":
                arity(fn, args, 1);
                return Math.cos(args[0]);
            case "sqrt":
                arity(fn, args, 1);
                return Math.sqrt(args[0]);
            case "abs":
                arity(fn, args, 1);
                return Math.abs(args[0]);
            case "floor":
                arity(fn, args, 1);
                return Math.floor(args[0]);
            case "log":
                arity(fn, args, 1);
                return Math.log(args[0]);
            case "exp":
                arity(fn, args, 1);
                return Math.exp(args[0]);
            case "min":
                arity(fn, args, 2);
                return Math.min(args[0], args[1]);
            case "max":
                arity(fn, args, 2);
                return Math.max(args[0], args[1]);
            default:
                throw new AppExprException("unknown function '" + fn + "'");
        }
    }

    static void arity(String fn, double[] args, int want) throws AppExprException {
        if (args.length != want) {
            throw new AppExprException("function '" + fn + "' takes " + want
                    + " argument(s) but got " + args.length);
        }
    }

    static double evalTree(String src) throws AppExprException {
        return eval(parse(src), new AppExprCtx(variables()));
    }

    // -------------------------------------------------------------- optimiser

    static AppExprNode num(double value) {
        return new AppExprNum(value);
    }

    static boolean isZero(AppExprNode e) {
        return e instanceof AppExprNum n && n.value() == 0.0;
    }

    static AppExprNode optimize(AppExprNode e) {
        switch (e) {
            case AppExprNum n -> {
                return n;
            }
            case AppExprVar v -> {
                return v;
            }
            case AppExprNeg n -> {
                AppExprNode inner = optimize(n.inner());
                if (inner instanceof AppExprNum folded) {
                    return num(-folded.value());
                }
                if (inner instanceof AppExprNeg doubleNegated) {
                    return doubleNegated.inner();
                }
                if (isZero(inner)) {
                    return inner;
                }
                return new AppExprNeg(inner);
            }
            case AppExprAdd a -> {
                AppExprNode left = optimize(a.left());
                AppExprNode right = optimize(a.right());
                if (left instanceof AppExprNum ln && right instanceof AppExprNum rn) {
                    return num(ln.value() + rn.value());
                }
                if (isZero(right)) {
                    return left;
                }
                if (isZero(left)) {
                    return right;
                }
                return new AppExprAdd(left, right);
            }
            case AppExprSub a -> {
                AppExprNode left = optimize(a.left());
                AppExprNode right = optimize(a.right());
                if (left instanceof AppExprNum ln && right instanceof AppExprNum rn) {
                    return num(ln.value() - rn.value());
                }
                if (isZero(right)) {
                    return left;
                }
                return new AppExprSub(left, right);
            }
            case AppExprMul a -> {
                AppExprNode left = optimize(a.left());
                AppExprNode right = optimize(a.right());
                if (left instanceof AppExprNum ln && right instanceof AppExprNum rn) {
                    return num(ln.value() * rn.value());
                }
                // A folded zero has to keep the IEEE sign, so the other side
                // must be a known number too.
                if (isZero(left) && right instanceof AppExprNum rn) {
                    return signedZero(left, rn.value());
                }
                if (isZero(right) && left instanceof AppExprNum ln) {
                    return signedZero(right, ln.value());
                }
                if (isOne(left)) {
                    return right;
                }
                if (isOne(right)) {
                    return left;
                }
                return new AppExprMul(left, right);
            }
            case AppExprDiv a -> {
                AppExprNode left = optimize(a.left());
                AppExprNode right = optimize(a.right());
                if (left instanceof AppExprNum ln && right instanceof AppExprNum rn) {
                    return num(ln.value() / rn.value());
                }
                if (isOne(right)) {
                    return left;
                }
                return new AppExprDiv(left, right);
            }
            case AppExprPow a -> {
                AppExprNode base = optimize(a.base());
                AppExprNode exp = optimize(a.exponent());
                if (base instanceof AppExprNum bn && exp instanceof AppExprNum en) {
                    return num(Math.pow(bn.value(), en.value()));
                }
                if (isZero(exp)) {
                    return num(1.0);
                }
                if (isOne(exp)) {
                    return base;
                }
                if (isOne(base)) {
                    return num(1.0);
                }
                return new AppExprPow(base, exp);
            }
            case AppExprCall c -> {
                List<AppExprNode> args = new ArrayList<>();
                boolean allConst = true;
                for (AppExprNode arg : c.args()) {
                    AppExprNode optimized = optimize(arg);
                    args.add(optimized);
                    allConst &= optimized instanceof AppExprNum;
                }
                if (allConst && c.args().size() > 0) {
                    try {
                        double[] values = new double[args.size()];
                        for (int i = 0; i < values.length; i++) {
                            values[i] = ((AppExprNum) args.get(i)).value();
                        }
                        return num(applyFn(c.fn(), values));
                    } catch (AppExprException ignored) {
                        // A constant that does not evaluate stays symbolic.
                    }
                }
                return new AppExprCall(c.fn(), args);
            }
        }
    }

    static boolean isOne(AppExprNode e) {
        return e instanceof AppExprNum n && n.value() == 1.0;
    }

    static AppExprNode signedZero(AppExprNode zero, double other) {
        boolean zeroNeg = Double.doubleToRawLongBits(((AppExprNum) zero).value()) < 0;
        boolean otherNeg = Double.doubleToRawLongBits(other) < 0;
        return num(zeroNeg == otherNeg ? 0.0 : -0.0);
    }

    // ---------------------------------------------------------- stack machine

    static final int OP_CONST = 0;
    static final int OP_LOAD = 1;
    static final int OP_ADD = 2;
    static final int OP_SUB = 3;
    static final int OP_MUL = 4;
    static final int OP_DIV = 5;
    static final int OP_NEG = 6;
    static final int OP_POW = 7;
    static final int OP_SIN = 8;
    static final int OP_COS = 9;
    static final int OP_SQRT = 10;
    static final int OP_ABS = 11;
    static final int OP_FLOOR = 12;
    static final int OP_LOG = 13;
    static final int OP_EXP = 14;
    static final int OP_MIN = 15;
    static final int OP_MAX = 16;
    static final int STACK_MAX = 100;

    static final class AppExprProgram {
        int[] code = new int[64];
        int[] operand = new int[64];
        int codeLen;
        double[] consts = new double[16];
        int constLen;
        String[] varNames = new String[16];
        int varLen;

        void emit(int op, int arg) {
            if (codeLen == code.length) {
                code = Arrays.copyOf(code, codeLen * 2);
                operand = Arrays.copyOf(operand, codeLen * 2);
            }
            code[codeLen] = op;
            operand[codeLen] = arg;
            codeLen++;
        }

        int addConst(double value) {
            if (constLen == consts.length) {
                consts = Arrays.copyOf(consts, constLen * 2);
            }
            consts[constLen] = value;
            return constLen++;
        }

        int addVar(String name) {
            for (int i = 0; i < varLen; i++) {
                if (varNames[i].equals(name)) {
                    return i;
                }
            }
            if (varLen == varNames.length) {
                varNames = Arrays.copyOf(varNames, varLen * 2);
            }
            varNames[varLen] = name;
            return varLen++;
        }
    }

    static int functionOp(String fn) throws AppExprException {
        switch (fn) {
            case "sin": return OP_SIN;
            case "cos": return OP_COS;
            case "sqrt": return OP_SQRT;
            case "abs": return OP_ABS;
            case "floor": return OP_FLOOR;
            case "log": return OP_LOG;
            case "exp": return OP_EXP;
            case "min": return OP_MIN;
            case "max": return OP_MAX;
            default: throw new AppExprException("unknown function '" + fn + "'");
        }
    }

    static void compile(AppExprNode e, AppExprProgram p) throws AppExprException {
        switch (e) {
            case AppExprNum n -> p.emit(OP_CONST, p.addConst(n.value()));
            case AppExprVar v -> p.emit(OP_LOAD, p.addVar(v.name()));
            case AppExprNeg n -> {
                compile(n.inner(), p);
                p.emit(OP_NEG, 0);
            }
            case AppExprAdd a -> {
                compile(a.left(), p);
                compile(a.right(), p);
                p.emit(OP_ADD, 0);
            }
            case AppExprSub a -> {
                compile(a.left(), p);
                compile(a.right(), p);
                p.emit(OP_SUB, 0);
            }
            case AppExprMul a -> {
                compile(a.left(), p);
                compile(a.right(), p);
                p.emit(OP_MUL, 0);
            }
            case AppExprDiv a -> {
                compile(a.left(), p);
                compile(a.right(), p);
                p.emit(OP_DIV, 0);
            }
            case AppExprPow a -> {
                compile(a.base(), p);
                compile(a.exponent(), p);
                p.emit(OP_POW, 0);
            }
            case AppExprCall c -> {
                int op = functionOp(c.fn());
                for (AppExprNode arg : c.args()) {
                    compile(arg, p);
                }
                if (op == OP_MIN || op == OP_MAX) {
                    arity(c.fn(), new double[c.args().size()], 2);
                } else {
                    arity(c.fn(), new double[c.args().size()], 1);
                }
                p.emit(op, 0);
            }
        }
    }

    static double run(AppExprProgram p, Map<String, Double> vars) throws AppExprException {
        double[] stack = new double[STACK_MAX];
        int sp = 0;
        for (int pc = 0; pc < p.codeLen; pc++) {
            int op = p.code[pc];
            int arg = p.operand[pc];
            switch (op) {
                case OP_CONST -> {
                    if (sp == stack.length) {
                        throw new AppExprException("stack machine overflow");
                    }
                    stack[sp++] = p.consts[arg];
                }
                case OP_LOAD -> {
                    Double v = vars.get(p.varNames[arg]);
                    if (v == null) {
                        throw new AppExprException("unknown variable '" + p.varNames[arg] + "'");
                    }
                    if (sp == stack.length) {
                        throw new AppExprException("stack machine overflow");
                    }
                    stack[sp++] = v;
                }
                case OP_ADD -> {
                    double b = pop(stack, sp);
                    sp--;
                    double a = pop(stack, sp);
                    sp--;
                    push(stack, sp++, a + b);
                }
                case OP_SUB -> {
                    double b = pop(stack, sp);
                    sp--;
                    double a = pop(stack, sp);
                    sp--;
                    push(stack, sp++, a - b);
                }
                case OP_MUL -> {
                    double b = pop(stack, sp);
                    sp--;
                    double a = pop(stack, sp);
                    sp--;
                    push(stack, sp++, a * b);
                }
                case OP_DIV -> {
                    double b = pop(stack, sp);
                    sp--;
                    double a = pop(stack, sp);
                    sp--;
                    push(stack, sp++, a / b);
                }
                case OP_NEG -> push(stack, sp++, -pop(stack, sp));
                case OP_POW -> {
                    double b = pop(stack, sp);
                    sp--;
                    double a = pop(stack, sp);
                    sp--;
                    push(stack, sp++, Math.pow(a, b));
                }
                case OP_SIN -> push(stack, sp++, Math.sin(pop(stack, sp)));
                case OP_COS -> push(stack, sp++, Math.cos(pop(stack, sp)));
                case OP_SQRT -> push(stack, sp++, Math.sqrt(pop(stack, sp)));
                case OP_ABS -> push(stack, sp++, Math.abs(pop(stack, sp)));
                case OP_FLOOR -> push(stack, sp++, Math.floor(pop(stack, sp)));
                case OP_LOG -> push(stack, sp++, Math.log(pop(stack, sp)));
                case OP_EXP -> push(stack, sp++, Math.exp(pop(stack, sp)));
                case OP_MIN -> {
                    double b = pop(stack, sp);
                    sp--;
                    double a = pop(stack, sp);
                    sp--;
                    push(stack, sp++, Math.min(a, b));
                }
                case OP_MAX -> {
                    double b = pop(stack, sp);
                    sp--;
                    double a = pop(stack, sp);
                    sp--;
                    push(stack, sp++, Math.max(a, b));
                }
                default -> throw new AppExprException("unknown opcode " + op);
            }
        }
        if (sp != 1) {
            throw new AppExprException("stack machine ended with " + sp + " values");
        }
        return stack[0];
    }

    // pop reads the top of the stack and returns the value, sp is adjusted by the caller.
    static double pop(double[] stack, int sp) throws AppExprException {
        if (sp < 1) {
            throw new AppExprException("stack machine underflow");
        }
        return stack[sp - 1];
    }

    static void push(double[] stack, int index, double value) throws AppExprException {
        if (index >= stack.length) {
            throw new AppExprException("stack machine overflow");
        }
        stack[index] = value;
    }

    static double machineEval(String src, Map<String, Double> vars) throws AppExprException {
        AppExprProgram p = new AppExprProgram();
        compile(parse(src), p);
        return run(p, vars);
    }

    // ------------------------------------------------------------------ tests

    static final String[] EVAL_SRCS = {
        "2 + 3 * 4", "(2 + 3) * 4", "-2 ^ 2", "2 ^ 3 ^ 2", "7 / 2", "1 / 0", "-1 / 0",
        "0 / 0", "sqrt(-1)", "log(0)", "sqrt(16)", "abs(-2.5)", "abs(z)", "min(-1, 3)",
        "max(-1, 3)", "floor(2.7)", "floor(-0.5)", "sin(0)", "cos(0)", "exp(0)", "x + y",
        "x * x + y * y", "pi", "e", "z * z", "-z", "2 ^ 10", "0.1 + 0.2", "1e308 * 10",
        "min(x, y)", "max(pi, e)", "sqrt(abs(y))", "-x ^ 2", "x ^ -2", "1e-3",
    };

    static void lexing() {
        String[] inputs = { "x + 1 * 2", "sin(pi / 2)", "-x ^ 2", "min(1, 2)", "12.5",
                "(1)", "_a1_b", "1 +\n2", "a ,b", "3.5e2" };
        for (int i = 0; i < inputs.length; i++) {
            try {
                s("lex[" + i + "]", showTokens(lex(inputs[i])));
            } catch (AppExprException e) {
                err("lex[" + i + "]", e);
            }
        }
    }

    static void parsing() {
        String[] srcs = { "1 + 2 * 3", "(1 + 2) * 3", "-2 ^ 2", "2 ^ 3 ^ 2", "x + y * y - z",
                "min(1, x)", "sqrt(4)", "--x", "1 - -2", "-(1 + 2)", "a ^ b * c", "f()",
                "1 + (2 * (3 - 4)) ^ 5" };
        for (int i = 0; i < srcs.length; i++) {
            try {
                s("parse[" + i + "]", show(parse(srcs[i])));
            } catch (AppExprException e) {
                err("parse[" + i + "]", e);
            }
        }
    }

    static void evaluating() {
        Map<String, Double> vars = variables();
        for (int i = 0; i < EVAL_SRCS.length; i++) {
            try {
                s("eval[" + i + "]", fmt(evalTree(EVAL_SRCS[i])));
            } catch (AppExprException e) {
                err("eval[" + i + "]", e);
            }
        }
        try {
            AppExprCtx ctx = new AppExprCtx(vars, new ArrayList<>());
            eval(parse("x + y * (x - y)"), ctx);
            s("eval.order", String.join(",", ctx.order));
            s("eval.orderFirstIsLeft", ctx.order.get(0).equals("x"));
        } catch (AppExprException e) {
            err("eval.order", e);
        }
        try {
            s("eval.varReuse", fmt(eval(parse("x / x + x * x"), new AppExprCtx(vars))));
            s("eval.zeroVar", fmt(evalTree("z / 1")));
        } catch (AppExprException e) {
            err("eval.vars", e);
        }
    }

    static void optimising() {
        String[] srcs = { "x + 0", "0 + y", "x * 1", "x * 0", "0 * (x + y)", "x - 0",
                "-(-x)", "--5", "2 + 3 * 4", "sqrt(16)", "abs(-2.5)", "sin(0)", "min(2, 1)",
                "x ^ 0", "x ^ 1", "1 ^ x", "x + (y + 0)", "5 - 2 - 1", "-0", "x / 1",
                "sqrt(y)", "max(x, y) * 0", "2 ^ 0.5 * 0" };
        for (int i = 0; i < srcs.length; i++) {
            try {
                s("opt[" + i + "]", show(optimize(parse(srcs[i]))));
            } catch (AppExprException e) {
                err("opt[" + i + "]", e);
            }
        }
        String[] agree = { "x + 0", "x * 1", "2 + 3 * 4", "sqrt(16)", "-(-x)", "x ^ 1",
                "-0", "1 / 0", "sqrt(-1)", "x + y", "0 * y", "5 - 2 - 1" };
        int mismatches = 0;
        for (String src : agree) {
            try {
                double before = evalTree(src);
                double after = eval(optimize(parse(src)), new AppExprCtx(variables()));
                if (!fmt(before).equals(fmt(after)) && !(Double.isNaN(before) && Double.isNaN(after))) {
                    mismatches++;
                    s("opt.diff[" + src + "]", fmt(before) + " vs " + fmt(after));
                }
            } catch (AppExprException e) {
                mismatches++;
                err("opt.err[" + src + "]", e);
            }
        }
        s("opt.mismatches", mismatches);
        try {
            s("opt.identityUnchanged", show(optimize(parse("x + y")))
                    .equals(show(parse("x + y"))));
        } catch (AppExprException e) {
            err("opt.identity", e);
        }
    }

    static void machine() {
        Map<String, Double> vars = variables();
        for (int i = 0; i < EVAL_SRCS.length; i++) {
            String src = EVAL_SRCS[i];
            try {
                double machineResult = machineEval(src, vars);
                String expected = fmt(evalTree(src));
                s("mach[" + i + "]", fmt(machineResult) + " same=" + fmt(machineResult).equals(expected));
            } catch (AppExprException e) {
                err("mach[" + i + "]", e);
            }
        }
        StringBuilder nested = new StringBuilder("1");
        for (int i = 0; i < 49; i++) {
            nested.insert(0, "(1 + ");
            nested.append(')');
        }
        try {
            String src = nested.toString();
            double tree = evalTree(src);
            double machineResult = machineEval(src, vars);
            s("mach.deepNesting", "tree=" + fmt(tree) + " machine=" + fmt(machineResult)
                    + " same=" + fmt(tree).equals(fmt(machineResult)));
        } catch (AppExprException e) {
            err("mach.deepNesting", e);
        }
        StringBuilder deep = new StringBuilder("0");
        for (int i = 0; i < 300; i++) {
            deep.insert(0, "(1 + ");
            deep.append(')');
        }
        try {
            s("mach.overflow", fmt(machineEval(deep.toString(), vars)));
        } catch (AppExprException e) {
            err("mach.overflow", e);
        }
        try {
            s("mach.unknownVar", fmt(machineEval("q + 1", vars)));
        } catch (AppExprException e) {
            err("mach.unknownVar", e);
        }
        try {
            AppExprProgram p = new AppExprProgram();
            compile(parse("x * x + y * y"), p);
            s("mach.codeLen", p.codeLen);
            s("mach.consts", p.constLen);
            s("mach.varTable", p.varNames[0] + "," + p.varNames[1]);
            s("mach.rerun", fmt(run(p, vars)) + " " + fmt(run(p, vars)));
        } catch (AppExprException e) {
            err("mach.code", e);
        }
    }

    static void errorCases() {
        String[] bad = { "1 $ 2", "1.2.3", "2 +", "(1+2", "2 3", "sin()", "1..2", "f(1,)",
                "*", "", "x ?", ")1(", "1 +", "min(1 2)", "1e5" };
        for (int i = 0; i < bad.length; i++) {
            try {
                s("bad[" + i + "]", show(parse(bad[i])));
            } catch (AppExprException e) {
                s("bad[" + i + "]", "error: " + e.getMessage());
            }
        }
        String[] evalBad = { "min(1)", "max(1, 2, 3)", "nope(1)", "q + 1", "sin(1, 2)", "sqrt()" };
        for (int i = 0; i < evalBad.length; i++) {
            try {
                s("evalbad[" + i + "]", fmt(evalTree(evalBad[i])));
            } catch (AppExprException e) {
                s("evalbad[" + i + "]", "error: " + e.getMessage());
            }
        }
    }
}