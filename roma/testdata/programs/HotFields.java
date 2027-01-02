// Fields of every type, static and in objects, that compiled methods keep
// touching while they run. The values go into a checksum so that a field that
// is read from the wrong place shows up as a wrong number.
import java.util.Locale;

public class HotFields {
    static int calls = 28000;
    static int late = 15000;

    static byte stByte = 12;
    static short stShort = -300;
    static int stInt = 7;
    static long stLong = 0x123456789ABL;
    static char stChar = 'x';
    static float stFloat = 1.5f;
    static double stDouble = -2.25;
    static boolean stFlag = true;
    static String stText = "static";
    static int[] stArray = {1, 2, 3};
    static volatile int stVolatile = 0;
    static volatile String stVolatileText = "volatile";
    static final int CONSTANT = 42; // folded into every use
    static final String CONSTANT_TEXT = "folded";
    static final long CONSTANT_LONG = Long.MIN_VALUE;
    static final char[] CONST_CHARS = {'a', 'b'};

    // A static initialiser that reads a field declared later sees the default
    // of that field, not its value.
    static int declaredLater = 5;
    static int readEarly = declaredLater + 1;
    static int declaredLate = readEarly * 10;

    static class HotFieldsBase {
        int inherited = 3;
        long inheritedLong = 9L;

        HotFieldsBase() {
            inherited = inherited + 1; // sees the field default before this line
        }
    }

    static class HotFieldsChild extends HotFieldsBase {
        int own = 5;
        int[] ownArray = new int[2];

        HotFieldsChild(int own) {
            super();
            this.own = own;
            ownArray[0] = own * 2;
            ownArray[1] = own * 3;
        }
    }

    static class HotFieldsBox {
        byte fByte;
        short fShort;
        int fInt;
        long fLong;
        char fChar;
        float fFloat;
        double fDouble;
        boolean fFlag;
        String fText;
        int[] fArray = {4, 5, 6};
        Object fObject;
        volatile long fVolatile;
        volatile String fVolatileRef;
        volatile Object fVolatileObject;
        final int fFinal = 11; // a constant variable, so it is folded too
        final String fFinalText;

        HotFieldsBox(String text) {
            fFinalText = text;
            fArray[0] = fArray[0] + fFinal; // field initialisers ran already
        }
    }

    record HotFieldsRecord(int x, long y, double z, String name) {
        HotFieldsRecord {
            y = y * 31 + x;
            name = name == null ? "none" : name; // the compact constructor runs
        }
    }

    // Loaded only from the late section, so that its initialisers run after
    // thousands of other calls.
    static class HotFieldsHolder {
        static int first = 6;
        static int second = first * 2;
        static final int both = first + second;
        final int mirror = both;

        HotFieldsHolder() {
        }
    }

    static class HotFieldsLazy {
        static final HotFieldsHolder INSTANCE = new HotFieldsHolder();
    }

    static final HotFieldsBox SHARED = new HotFieldsBox("shared");
    static final HotFieldsChild CHILD = new HotFieldsChild(1);
    static final HotFieldsChild OTHER = new HotFieldsChild(2);

    static void out(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void text(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    interface Accessor {
        long run(int arg);
    }

    // Drives one field method through the calls where a compiler rebuilds it and
    // prints the checksum in steps of 4000 calls.
    static void drive(String label, Accessor body) {
        long h = 0;
        for (int call = 0; call < calls; call++) {
            h = h * 31 + body.run(call);
            if (call % 4000 == 0) {
                out(label, h);
            }
        }
        out(label + ".final", h);
    }

    public static void main(String[] args) {
        drive("hotfields.types", HotFields::allTypes);
        drive("hotfields.statics", HotFields::staticFields);
        drive("hotfields.volatile", HotFields::volatileFields);
        drive("hotfields.inherited", HotFields::inheritedFields);
        drive("hotfields.compound", HotFields::compoundFields);
        drive("hotfields.records", HotFields::records);
        drive("hotfields.nullable", HotFields::nullable);
        snapshot();
        initialisers();
        latePaths();
        System.out.println("hotfields.done: 1");
    }

    // Touches every field type of one object, so that a compiled accessor keeps
    // working on the same layout.
    static long allTypes(int call) {
        HotFieldsBox b = SHARED;
        b.fByte = (byte) (call + 1);
        b.fShort = (short) (call + 2);
        b.fInt = call * 3;
        b.fLong = (long) call * 1000003L;
        b.fChar = (char) ('a' + (call % 26));
        b.fFloat = call * 0.25f;
        b.fDouble = -call * 0.5;
        b.fFlag = (call % 2) == 0;
        b.fText = "t" + (call % 7);
        b.fObject = call % 3 == 0 ? Integer.valueOf(call) : null;
        b.fArray[call % 3] += call;
        b.fVolatile = b.fVolatile + 1;
        b.fVolatileRef = b.fText;
        b.fVolatileObject = call % 2 == 0 ? Integer.valueOf(call) : null;
        long h = b.fByte + b.fShort + b.fInt + b.fLong + b.fChar;
        h = h * 31 + Float.floatToRawIntBits(b.fFloat);
        h = h * 31 + Double.doubleToRawLongBits(b.fDouble);
        h = h * 31 + (b.fFlag ? 1 : 0);
        h = h * 31 + (b.fObject == null ? 0 : 1) + (b.fVolatileObject == null ? 2 : 3);
        h = h * 31 + b.fFinal + b.fFinalText.length();
        h = h * 31 + b.fText.length() + b.fVolatileRef.length();
        return h;
    }

    static long staticFields(int call) {
        stByte = (byte) (call - 100); // runs into the negative range
        stShort = (short) (call * 5); // leaves the short range later on
        stInt = stInt + (call % 13);
        stLong += call;
        stChar = (char) (stChar + 1);
        stFloat = stFloat * 1.001f;
        stDouble = stDouble - 0.125;
        stFlag = !stFlag;
        stArray[call % 3] += call;
        stVolatile = stVolatile + 1;
        stVolatileText = stFlag ? "a" : "bb";
        long h = stByte + stShort + stInt + stLong + stChar;
        h = h * 31 + Float.floatToRawIntBits(stFloat);
        h = h * 31 + Double.doubleToRawLongBits(stDouble);
        h = h * 31 + (stFlag ? 2 : 3);
        h = h * 31 + stArray[0] + stArray[1] + stArray[2];
        h = h * 31 + stText.length() + stVolatileText.length();
        h = h * 31 + CONSTANT + CONSTANT_TEXT.length() + CONST_CHARS.length;
        return h;
    }

    static long volatileFields(int call) {
        stVolatile += 2;
        SHARED.fVolatile = SHARED.fVolatile + 3;
        stVolatileText = "v" + (call % 4);
        long h = stVolatile + SHARED.fVolatile;
        h = h * 31 + stVolatileText.length();
        h = h * 31 + SHARED.fFinal; // a final field cannot change here
        if (call >= late) {
            h = h * 31 + HotFieldsLazy.INSTANCE.mirror; // loads the holder late
        }
        return h;
    }

    // Assignment through a base reference and through a second object.
    static long inheritedFields(int call) {
        HotFieldsChild c = CHILD;
        c.inherited = c.inherited + (call % 5);
        c.own += call % 7;
        HotFieldsBase asBase = c;
        asBase.inheritedLong = asBase.inheritedLong * 3 + call;
        asBase.inherited = asBase.inherited + 1;
        long h = c.inherited + c.own + c.inheritedLong;
        h = h * 31 + c.ownArray[0] + c.ownArray[1];
        return h * 31 + swap(c, OTHER);
    }

    // Writes through one receiver into the fields of another one.
    static long swap(HotFieldsChild from, HotFieldsChild to) {
        int own = from.own;
        from.own = to.own;
        to.own = own;
        return from.own + to.own;
    }

    // Compound assignment narrows for byte and short fields, and the prefix and
    // postfix forms differ by one step.
    static long compoundFields(int call) {
        HotFieldsBox b = SHARED;
        byte by = 120;
        by += 20; // runs over the byte limit and starts again
        short sh = 32760;
        sh += 20; // runs over the short limit and starts again
        int i = call % 50;
        int before = ++i;
        int after = i++;
        long h = by + sh + before + after + i;
        i += 7;
        i ^= 0b1010;
        i <<= 2;
        i >>>= 3;
        i %= 11;
        b.fInt += i;
        b.fLong *= 2;
        b.fDouble += 0.125;
        b.fFloat += 0.5f;
        h = h * 31 + b.fInt;
        h = h * 31 + b.fLong;
        h = h * 31 + Double.doubleToRawLongBits(b.fDouble);
        h = h * 31 + Float.floatToRawIntBits(b.fFloat);
        return h;
    }

    // A record keeps the values that its compact constructor left behind.
    static long records(int call) {
        HotFieldsRecord r =
                new HotFieldsRecord(call % 10, call, -call * 0.5, call % 4 == 0 ? null : "n" + call);
        HotFieldsRecord copy = new HotFieldsRecord(r.x(), r.y(), r.z(), r.name());
        long h = r.x() + r.y();
        h = h * 31 + Double.doubleToRawLongBits(r.z());
        h = h * 31 + r.name().length();
        h = h * 31 + (r.equals(copy) ? 1 : 0);
        h = h * 31 + (r.hashCode() == copy.hashCode() ? 2 : 3);
        return h;
    }

    static long read(HotFieldsChild c) {
        return c.inherited + c.own;
    }

    // The receiver becomes null only after the method is warm, so a compiled
    // method that assumes a live one has to check again.
    static long nullable(int call) {
        try {
            if (call >= late) {
                return read(null);
            }
            return read(CHILD);
        } catch (NullPointerException e) {
            return 0;
        }
    }

    static void snapshot() {
        HotFieldsBox b = SHARED;
        out("hotfields.box.byte", b.fByte);
        out("hotfields.box.short", b.fShort);
        out("hotfields.box.int", b.fInt);
        out("hotfields.box.long", b.fLong);
        out("hotfields.box.char", b.fChar);
        out("hotfields.box.float", Float.floatToRawIntBits(b.fFloat));
        out("hotfields.box.double", Double.doubleToRawLongBits(b.fDouble));
        out("hotfields.box.flag", b.fFlag ? 1 : 0);
        out("hotfields.box.text", b.fText.length());
        out("hotfields.box.final", b.fFinal);
        text("hotfields.box.finalText", b.fFinalText);
        out("hotfields.box.array", b.fArray[0] + b.fArray[1] * 2 + b.fArray[2] * 3);
        out("hotfields.box.volatile", b.fVolatile);
        out("hotfields.statics.byte", stByte);
        out("hotfields.statics.short", stShort);
        out("hotfields.statics.int", stInt);
        out("hotfields.statics.long", stLong);
        out("hotfields.statics.char", stChar);
        out("hotfields.statics.float", Float.floatToRawIntBits(stFloat));
        out("hotfields.statics.double", Double.doubleToRawLongBits(stDouble));
        out("hotfields.statics.array", stArray[0] + stArray[1] * 2 + stArray[2] * 3);
        text("hotfields.statics.volatile", stVolatileText);
        HotFieldsRecord r = new HotFieldsRecord(3, 4L, 0.5, null);
        text("hotfields.record.name", r.name());
        out("hotfields.record.y", r.y());
        out("hotfields.record.z", Double.doubleToRawLongBits(r.z()));
        out("hotfields.record.hashCode", r.hashCode());
    }

    static void initialisers() {
        out("hotfields.init.readEarly", readEarly);
        out("hotfields.init.declaredLater", declaredLater);
        out("hotfields.init.declaredLate", declaredLate);
        out("hotfields.init.base", CHILD.inherited);
        out("hotfields.init.baseLong", CHILD.inheritedLong);
        text("hotfields.init.constant", CONSTANT_TEXT);
        out("hotfields.init.constantLong", CONSTANT_LONG);
        text("hotfields.init.constantFolded", String.valueOf(CONSTANT));
    }

    // The paths that only run once the counters are warm.
    static void latePaths() {
        text("hotfields.rare.read", String.valueOf(read(CHILD)));
        try {
            text("hotfields.rare.null", String.valueOf(read(null)));
        } catch (NullPointerException e) {
            err("hotfields.rare.null", e);
        }
        text("hotfields.rare.holder", String.valueOf(HotFieldsHolder.both));
        out("hotfields.rare.mirror", HotFieldsLazy.INSTANCE.mirror);
        text("hotfields.rare.other", String.valueOf(swap(CHILD, OTHER)));
        text("hotfields.rare.format", String.format(Locale.ROOT, "%d/%d", late, calls));
        out("hotfields.rare.nullable", nullable(late));
    }
}