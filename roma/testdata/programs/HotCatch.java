// Exceptions thrown inside small methods, caught by hot try, catch and finally blocks.
public class HotCatch {
    static final int CALLS = 20000;
    static final int STEP = 4000;
    static final int RARE = 15000;

    static Throwable saved; // the first exception, because later ones lose their stack trace
    static int savedMsgLen; // the first message length, because later messages can be null

    static void p(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void p(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static class HotCatchOwn extends Exception {
        HotCatchOwn(String m) {
            super(m);
        }
    }

    static int throwNpe(int n) {
        String s = null;
        return s.length() + n;
    }

    static int throwBounds(int n) {
        int[] a = new int[3];
        return a[(n & 7) + 3]; // always past the end
    }

    static int throwDiv(int d) {
        return 100 / d;
    }

    static int throwCast(int n) {
        Object o = "s" + n;
        return (Integer) o;
    }

    static int throwStore(int n) {
        Object[] a = new String[2];
        a[0] = Integer.valueOf(n);
        return a.length;
    }

    static int throwNegSize(int n) {
        int[] a = new int[(n & 3) - 5]; // always negative
        return a.length;
    }

    static int throwOwn(int n) throws HotCatchOwn {
        throw new HotCatchOwn("own " + (n & 15));
    }

    static void report(String label, Throwable t) {
        StackTraceElement[] st = t.getStackTrace();
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
        p(label + ".depth", st.length);
        p(label + ".frame0", st[0].getMethodName() + ":" + st[0].getLineNumber());
        p(label + ".frame1", st[1].getMethodName() + ":" + st[1].getLineNumber());
    }

    public static void main(String[] args) {
        p("catch.kinds", 9);
        p("catch.own.first", firstOwn());
        p("catch.bounds.first", firstBounds());
        hotNull();
        hotBounds();
        hotDiv();
        hotCast();
        hotStore();
        hotNegSize();
        hotOwn();
        hotLevels();
        hotNested();
    }

    static long firstOwn() {
        try {
            return throwOwn(4);
        } catch (HotCatchOwn e) {
            return e.getMessage().length();
        }
    }

    static long firstBounds() {
        try {
            return throwBounds(1);
        } catch (ArrayIndexOutOfBoundsException e) {
            return e.getMessage().length();
        }
    }

    static void hotNull() {
        long h = 61L;
        for (int n = 0; n < CALLS; n++) {
            int acc = n & 7; // locals of the handler feed the checksum
            try {
                acc += throwNpe(n);
            } catch (NullPointerException e) {
                if (n == 0) {
                    saved = e;
                }
                if (n == RARE) {
                    report("catch.null", saved);
                }
                acc = acc * 31 + 1;
            } finally {
                acc += 3;
            }
            h = h * 31 + acc;
            if ((n + 1) % STEP == 0) {
                p("catch.null.c" + ((n + 1) / STEP), h);
            }
        }
        p("catch.null.f", h);
    }

    static void hotBounds() {
        long h = 67L;
        for (int n = 0; n < CALLS; n++) {
            int acc = n & 7;
            try {
                acc += throwBounds(n);
            } catch (ArrayIndexOutOfBoundsException e) {
                if (n == 0) {
                    saved = e;
                    savedMsgLen = e.getMessage().length();
                }
                if (n == RARE) {
                    report("catch.bounds", saved);
                }
                acc = acc * 31 + savedMsgLen;
            } finally {
                acc += 3;
            }
            h = h * 31 + acc;
            if ((n + 1) % STEP == 0) {
                p("catch.bounds.c" + ((n + 1) / STEP), h);
            }
        }
        p("catch.bounds.f", h);
    }

    static void hotDiv() {
        long h = 71L;
        for (int n = 0; n < CALLS; n++) {
            int acc = n & 7;
            try {
                acc += throwDiv((n & 3) - 3); // the divisor variable becomes 0
            } catch (ArithmeticException e) {
                if (n == 0) {
                    saved = e;
                }
                if (n == RARE) {
                    report("catch.div", saved);
                }
                acc = acc * 31 + 2;
            } finally {
                acc += 3;
            }
            h = h * 31 + acc;
            if ((n + 1) % STEP == 0) {
                p("catch.div.c" + ((n + 1) / STEP), h);
            }
        }
        p("catch.div.f", h);
    }

    static void hotCast() {
        long h = 73L;
        for (int n = 0; n < CALLS; n++) {
            int acc = n & 7;
            try {
                acc += throwCast(n);
            } catch (ClassCastException e) {
                if (n == 0) {
                    saved = e;
                }
                if (n == RARE) {
                    report("catch.cast", saved);
                }
                acc = acc * 31 + 4;
            } finally {
                acc += 3;
            }
            h = h * 31 + acc;
            if ((n + 1) % STEP == 0) {
                p("catch.cast.c" + ((n + 1) / STEP), h);
            }
        }
        p("catch.cast.f", h);
    }

    static void hotStore() {
        long h = 79L;
        for (int n = 0; n < CALLS; n++) {
            int acc = n & 7;
            try {
                acc += throwStore(n);
            } catch (ArrayStoreException e) {
                if (n == 0) {
                    saved = e;
                }
                if (n == RARE) {
                    report("catch.store", saved);
                }
                acc = acc * 31 + 5;
            } finally {
                acc += 3;
            }
            h = h * 31 + acc;
            if ((n + 1) % STEP == 0) {
                p("catch.store.c" + ((n + 1) / STEP), h);
            }
        }
        p("catch.store.f", h);
    }

    static void hotNegSize() {
        long h = 83L;
        for (int n = 0; n < CALLS; n++) {
            int acc = n & 7;
            try {
                acc += throwNegSize(n);
            } catch (NegativeArraySizeException e) {
                if (n == 0) {
                    saved = e;
                }
                if (n == RARE) {
                    report("catch.negsize", saved);
                }
                acc = acc * 31 + 6;
            } finally {
                acc += 3;
            }
            h = h * 31 + acc;
            if ((n + 1) % STEP == 0) {
                p("catch.negsize.c" + ((n + 1) / STEP), h);
            }
        }
        p("catch.negsize.f", h);
    }

    static void hotOwn() {
        long h = 89L;
        for (int n = 0; n < CALLS; n++) {
            int acc = n & 7;
            try {
                acc += throwOwn(n);
            } catch (HotCatchOwn e) {
                if (n == 0) {
                    saved = e;
                }
                if (n == RARE) {
                    report("catch.own", saved);
                }
                acc = acc * 31 + e.getMessage().length();
            } finally {
                acc += 3;
            }
            h = h * 31 + acc;
            if ((n + 1) % STEP == 0) {
                p("catch.own.c" + ((n + 1) / STEP), h);
            }
        }
        p("catch.own.f", h);
    }

    static int level1(int n) {
        return level2(n);
    }

    static int level2(int n) {
        return level3(n) + 1;
    }

    static int level3(int n) {
        return level4(n) + 2;
    }

    static int level4(int n) {
        return level5(n) + 3;
    }

    static int level5(int n) {
        int[] a = new int[3];
        // The throw happens here, at its own site: the shared site in throwBounds
        // is already in fast-throw mode by now and would have no stack trace.
        return a[(n & 7) + 3] + 4;
    }

    static void hotLevels() {
        long h = 97L;
        for (int n = 0; n < CALLS; n++) {
            int acc = n & 7;
            try {
                acc += level1(n);
            } catch (ArrayIndexOutOfBoundsException e) {
                if (n == 0) {
                    saved = e;
                }
                if (n == RARE) {
                    report("catch.levels", saved);
                }
                acc = acc * 31 + 7;
            } finally {
                acc += 3;
            }
            h = h * 31 + acc;
            if ((n + 1) % STEP == 0) {
                p("catch.levels.c" + ((n + 1) / STEP), h);
            }
        }
        p("catch.levels.f", h);
    }

    static void hotNested() {
        long h = 101L;
        for (int n = 0; n < CALLS; n++) {
            int acc = n & 7;
            try {
                try {
                    int[] a = new int[5]; // a throw site of its own, see level5
                    acc += a[(n & 7) + 5];
                } catch (ArrayIndexOutOfBoundsException e) {
                    if (n == 0) {
                        saved = e;
                        savedMsgLen = e.getMessage().length();
                    }
                    acc = acc * 31 + savedMsgLen;
                    throw new HotCatchOwn("nested " + acc); // the inner handler throws on
                }
            } catch (HotCatchOwn e) {
                if (n == 0) {
                    saved = e;
                }
                if (n == RARE) {
                    report("catch.nested", saved);
                }
                acc = acc * 31 + 8;
            } finally {
                acc += 5;
            }
            h = h * 31 + acc;
            if ((n + 1) % STEP == 0) {
                p("catch.nested.c" + ((n + 1) / STEP), h);
            }
        }
        p("catch.nested.f", h);
    }
}