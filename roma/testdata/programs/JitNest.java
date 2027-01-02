// Loops inside of loops and the ways out of them. Every shape runs many
// thousands of times with a changing argument and its results go into one
// checksum, so a wrong exit shows up as a wrong number instead of a crash.

public class JitNest {
    // Non-final, so that javac cannot fold the bounds into constants.
    static int rounds = 20000;
    static int small = 2;

    interface Body {
        long run(int arg);
    }

    static void out(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void text(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    static void drive(String label, Body body) {
        long h = 0;
        for (int call = 0; call < rounds; call++) {
            h = h * 31 + body.run(call);
            if (call == 0) out(label + ".begin", h);
            if (call == rounds / 2) out(label + ".middle", h);
        }
        out(label + ".final", h);
        out(label + ".sample.begin", body.run(1));
        out(label + ".sample.middle", body.run(rounds / 2));
        out(label + ".sample.end", body.run(rounds - 1));
    }

    public static void main(String[] args) {
        drive("nest.two", JitNest::two);
        drive("nest.five", JitNest::five);
        drive("nest.exits", JitNest::exits);
        drive("nest.tryin", JitNest::tryIn);
        drive("nest.tryout", JitNest::tryAround);
        drive("nest.switch", JitNest::switchIn);
        drive("nest.while", JitNest::whileCalls);
        drive("nest.counters", JitNest::counters);
        drive("nest.down", JitNest::down);
        drive("nest.overflow", JitNest::overflow);
        drive("nest.mixed", JitNest::mixed);
        drive("nest.three", JitNest::three);
        drive("nest.four", JitNest::four);
        trySamples();
        System.out.println("jitnest.done: 1");
    }

    static int bound(int arg) {
        return 2 + ((arg + small) & 1);
    }

    // Two levels with a labelled break of the outer loop and a labelled
    // continue of the inner one.
    static long two(int arg) {
        int lim = bound(arg);
        long sum = 0;
        outer:
        for (int a = 0; a < lim; a++) {
            for (int b = 0; b < lim; b++) {
                if (b == a) {
                    continue;
                }
                if (a + b > 2 * lim) {
                    break outer;
                }
                sum = sum * 31 + (a * 10 + b);
            }
            sum += a;
        }
        return sum;
    }

    // Five levels, with a continue that goes to the outermost loop and a break
    // that leaves two levels at once.
    static long five(int arg) {
        int lim = bound(arg);
        long sum = 0;
        outer:
        for (int a = 0; a < lim; a++) {
            for (int b = 0; b < lim; b++) {
                for (int c = 0; c < lim; c++) {
                    for (int d = 0; d < lim; d++) {
                        for (int e = 0; e < lim; e++) {
                            int v = a + b + c + d + e;
                            if ((v & 3) == 0) {
                                sum = sum * 31 + v;
                            } else if ((v & 3) == 1) {
                                continue outer;
                            } else if ((v & 3) == 2) {
                                sum -= v;
                            } else {
                                d = lim - 1;
                            }
                            sum += e;
                        }
                    }
                    c += 1;
                }
                b += 1;
            }
        }
        return sum;
    }

    // One loop with several ways out: the condition, a break, a continue, a
    // return value and an exception that is caught inside the body.
    static long exits(int arg) {
        int lim = 3 + (arg % 5);
        long sum = 0;
        int seen = 0;
        int caught = 0;
        for (int i = 0; i < lim; i++) {
            seen++;
            if (i == 0) {
                continue;
            }
            try {
                if (i % 3 == 0) {
                    throw new IllegalStateException("loop " + i);
                }
                sum = sum * 31 + i;
            } catch (IllegalStateException e) {
                caught++;
                sum += e.getMessage().length();
            } finally {
                seen += 2;
            }
            if (i > lim) {
                break;
            }
        }
        return sum * 1000 + seen * 10 + caught;
    }

    // A try, a catch and a finally inside the loop body, with a continue from
    // the catch block.
    static long tryIn(int arg) {
        int lim = 3 + (arg % 5);
        long sum = 0;
        int handled = 0;
        for (int i = 0; i < lim; i++) {
            try {
                if (i == 1) {
                    throw new ArithmeticException("one");
                }
                if (i == 2) {
                    int[] hole = new int[2];
                    sum = sum * 31 + hole[i];
                } else {
                    sum = sum * 31 + i;
                }
            } catch (ArithmeticException e) {
                handled++;
                sum += 7;
                continue;
            } catch (ArrayIndexOutOfBoundsException e) {
                handled += 2;
                sum += 4;
            } finally {
                sum -= 1;
            }
        }
        return sum * 10 + handled;
    }

    // The loops are inside a try and a finally, and the finally runs after the
    // last loop exit.
    static long tryAround(int arg) {
        int lim = 3 + (arg % 5);
        long sum = 0;
        int steps = 0;
        try {
            for (int a = 0; a < lim; a++) {
                for (int b = 0; b < lim; b++) {
                    steps++;
                    if (a == 1 && b == 1) {
                        continue;
                    }
                    sum = sum * 31 + a * 10 + b;
                }
            }
            if (lim == 0) {
                throw new IllegalStateException("empty");
            }
        } catch (IllegalStateException e) {
            err("nest.tryaround.caught", e);
            sum = 0;
        } finally {
            steps += lim;
        }
        return sum * 100 + steps;
    }

    // A switch inside a loop body with fall through and a continue that is
    // labelled, so that the fall through and the jump are separate.
    static long switchIn(int arg) {
        int lim = 3 + (arg % 5);
        long sum = 0;
        outer:
        for (int i = 0; i < lim; i++) {
            switch (i % 4) {
                case 0:
                    sum += 1;
                case 1:
                    sum += 10;
                    break;
                case 2:
                    continue outer;
                case 3:
                    sum += 100;
                    break;
                default:
                    sum += 1000;
            }
            sum = sum * 31 + 7;
        }
        return sum;
    }

    static int pending;

    static boolean more(int step) {
        pending -= step;
        return pending > 0;
    }

    // A while loop whose condition has calls that change the state.
    static long whileCalls(int arg) {
        pending = 4 + (arg % 7);
        long sum = 0;
        int turns = 0;
        while (more(1)) {
            turns++;
            sum = sum * 31 + pending;
            if (turns > 20) {
                break;
            }
        }
        return sum * 10 + turns + pending;
    }

    // long and double counters, where the double loop ends on an exact
    // comparison and a long counter runs past Integer.MAX_VALUE.
    static long counters(int arg) {
        long total = 0;
        long steps = 0;
        for (long l = Long.MAX_VALUE - 3; l < Long.MAX_VALUE; l++) {
            total += l % 7;
            steps++;
        }
        double d = 0.5;
        double doubles = 0;
        while (d < 8.0) {
            doubles += d;
            d *= 2.0;
        }
        for (long l = (arg & 3); l >= 0; l--) {
            total = total * 31 + l;
        }
        return total + steps * 1000 + (long) (doubles * 100);
    }

    // Loops that count down and one whose counter overflows.
    static long down(int arg) {
        long sum = 0;
        for (int i = 3 + (arg % 5); i > 0; i--) {
            sum = sum * 31 + i;
        }
        int j = Integer.MIN_VALUE;
        int turns = 0;
        while (j < 0 && turns < 5) {
            sum -= j;
            j++;
            turns++;
        }
        for (int k = Integer.MAX_VALUE; k > Integer.MAX_VALUE - 4; k--) {
            sum = sum * 31 + k;
        }
        return sum;
    }

    static long overflow(int arg) {
        long sum = 0;
        // The counter passes Integer.MAX_VALUE and becomes negative again.
        for (int i = Integer.MAX_VALUE - 5; i != Integer.MIN_VALUE + 2; i++) {
            if ((i & 1) == 0) {
                sum = sum * 31 + i;
            }
        }
        // A step of two overflows without ever hitting the bound.
        for (int i = Integer.MAX_VALUE - 20; i != Integer.MIN_VALUE; i += 3) {
            sum += i;
            if (sum == 0) {
                break;
            }
        }
        return sum;
    }

    // Loops that call each other and loops that leave through a method.
    // Three levels where an inner label breaks out of one level and another
    // label continues a level further out.
    static long three(int arg) {
        int lim = bound(arg);
        long sum = 0;
        outer:
        for (int a = 0; a < lim; a++) {
            middle:
            for (int b = 0; b < lim; b++) {
                for (int c = 0; c < lim; c++) {
                    if (c == 0) {
                        continue middle;
                    }
                    if (a * 2 + b == lim) {
                        break;
                    }
                    sum = sum * 31 + (a * 100 + b * 10 + c);
                }
                continue outer;
            }
            sum += extra(a);
        }
        return sum;
    }

    static int extra(int a) {
        return a * 7;
    }

    // Four levels, where the innermost loop leaves through a method call and
    // the loop that contains it continues on a labelled statement.
    static long four(int arg) {
        int lim = bound(arg);
        long sum = 0;
        for (int a = 0; a < lim; a++) {
            for (int b = 0; b < lim; b++) {
                inner:
                for (int c = 0; c < lim; c++) {
                    for (int d = 0; d < lim; d++) {
                        if (leaves(a + b + c + d) == 1) {
                            continue inner;
                        }
                        sum = sum * 31 + d;
                        if (d == lim - 1) {
                            break inner;
                        }
                    }
                    b += 1;
                }
            }
        }
        return sum;
    }

    // The messages of the exceptions that the loops above throw, printed where
    // they are the subject.
    static void trySamples() {
        for (int i = 0; i < 3; i++) {
            try {
                throw new ArithmeticException("case " + i);
            } catch (ArithmeticException e) {
                text("nest.try.message." + i, e.getClass().getName() + " " + e.getMessage());
            }
        }
        try {
            int[] hole = new int[2];
            out("nest.try.bounds", hole[5]);
        } catch (IndexOutOfBoundsException e) {
            text("nest.try.bounds", e.getClass().getName() + " index=5 length=2");
        }
    }

    static int leaves(int v) {
        return v % 5 == 2 ? 1 : 0;
    }

    static long mixed(int arg) {
        int lim = 3 + (arg % 5);
        long sum = 0;
        for (int a = 0; a < lim; a++) {
            for (int b = 0; b < lim; b++) {
                if (leaves(a * 10 + b) == 1) {
                    sum += 5;
                    continue;
                }
                for (int c = 0; c < lim; c++) {
                    sum = sum * 31 + c;
                    if (c == 1) {
                        break;
                    }
                }
            }
        }
        return sum;
    }
}