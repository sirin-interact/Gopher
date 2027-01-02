// Call sites that see one implementation for thousands of calls and then more,
// so that the compiler has to move from a monomorphic to a polymorphic and
// finally to a megamorphic dispatch. The same happens for a method reference
// and for a lambda, and for equals, hashCode and compareTo seen through Object
// and Comparable.
import java.util.Locale;

public class JitPoly {
    static final int PHASE_CALLS = 3000;
    static final int KINDS = 9;

    interface Shape {
        long area(int k);
    }

    interface Op {
        long apply(int k);
    }

    abstract static class Base implements Shape, Comparable<Object> {
        final long key;
        final String name;

        Base(long key, String name) {
            this.key = key;
            this.name = name;
        }

        long extra(int k) {
            return key ^ (k * 0x9E3779B9L);
        }

        @Override
        public long area(int k) {
            return extra(k) * 31 + name.length();
        }

        @Override
        public boolean equals(Object o) {
            if (this == o) {
                return true;
            }
            if (!(o instanceof Base)) {
                return false;
            }
            Base other = (Base) o;
            return key == other.key && name.equals(other.name);
        }

        @Override
        public int hashCode() {
            return (int) (key ^ (key >>> 32)) * 31 + name.length();
        }

        @Override
        public int compareTo(Object o) {
            if (!(o instanceof Base)) {
                throw new ClassCastException("not a Base: " + o.getClass().getName());
            }
            Base other = (Base) o;
            int c = Long.compare(key, other.key);
            return c != 0 ? c : name.compareTo(other.name);
        }
    }

    static class PolyA extends Base {
        PolyA() {
            super(1L, "aaa");
        }
    }

    static class PolyB extends Base {
        PolyB() {
            super(2L, "bbb");
        }
    }

    static class PolyC extends Base {
        PolyC() {
            super(3L, "ccc");
        }
    }

    static class PolyD extends Base {
        PolyD() {
            super(4L, "ddd");
        }
    }

    static class PolyE extends Base {
        PolyE() {
            super(5L, "eee");
        }
    }

    static class PolyF extends Base {
        PolyF() {
            super(6L, "fff");
        }
    }

    static class PolyG extends Base {
        PolyG() {
            super(7L, "ggg");
        }
    }

    static class PolyH extends Base {
        PolyH() {
            super(8L, "hhh");
        }
    }

    static class PolyI extends Base {
        PolyI() {
            super(9L, "iii");
        }
    }

    // A class whose own subclass is only made in the second half of the run.
    static class PolyVeh {
        long drive(int k) {
            return k * 2 + 1;
        }
    }

    static class PolyCar extends PolyVeh {
        @Override
        long drive(int k) {
            return k * 3 + 2;
        }
    }

    static class PolyTruck extends PolyCar {
        @Override
        long drive(int k) {
            return k * 5 + 3;
        }
    }

    static class PolyOther {
        long compare(int k) {
            return k * 7;
        }
    }

    // Classes that are only touched for the first time in the second half.
    static class PolyLateA {
        long value(int k) {
            return k * 11 + 1;
        }
    }

    static class PolyLateB {
        long value(int k) {
            return k * 13 + 2;
        }
    }

    static void out(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void text(String label, String value) {
        System.out.println(label + ": " + value);
    }

    // Two call sites that only differ in the static type of the receiver.
    static long siteInterface(Shape s, int k) {
        return s.area(k);
    }

    static long siteBase(Base b, int k) {
        return b.area(k) + b.extra(k);
    }

    static long siteVeh(PolyVeh v, int k) {
        return v.drive(k);
    }

    static long siteOp(Op op, int k) {
        return op.apply(k);
    }

    static Shape[] shapes() {
        return new Shape[]{new PolyA(), new PolyB(), new PolyC(), new PolyD(), new PolyE(),
                new PolyF(), new PolyG(), new PolyH(), new PolyI()};
    }

    public static void main(String[] args) {
        driveInterface();
        driveBase();
        driveVeh();
        driveOps();
        identitySection();
        lateSection();
        spotChecks();
        System.out.println("jitpoly.done: 1");
    }

    // One call site that first sees one class, then a second one and then the
    // rest, and afterwards all of them at random.
    static void driveInterface() {
        Shape[] all = shapes();
        for (int phase = 0; phase < KINDS; phase++) {
            Shape s = all[phase];
            long sum = 0;
            for (int i = 0; i < PHASE_CALLS; i++) {
                sum = sum * 31 + siteInterface(s, i + phase);
            }
            out("poly.iface.phase" + phase, sum);
        }
        long mixed = 0;
        for (int i = 0; i < PHASE_CALLS; i++) {
            mixed = mixed * 31 + siteInterface(all[i % KINDS], i);
        }
        out("poly.iface.mixed", mixed);
    }

    static void driveBase() {
        Base[] all = new Base[KINDS];
        for (int i = 0; i < KINDS; i++) {
            all[i] = (Base) shapes()[i];
        }
        for (int phase = 0; phase < KINDS; phase++) {
            Base b = all[phase];
            long sum = 0;
            for (int i = 0; i < PHASE_CALLS; i++) {
                sum = sum * 31 + siteBase(b, i * 3 + phase);
            }
            out("poly.base.phase" + phase, sum);
        }
        long back = 0;
        for (int i = 0; i < PHASE_CALLS; i++) {
            back = back * 31 + siteBase(all[(KINDS - 1 - i % KINDS)], i);
        }
        out("poly.base.reverse", back);
    }

    // A call site on a class that first sees the base type, then a subclass and
    // only then the subclass of that subclass.
    static void driveVeh() {
        PolyVeh base = new PolyVeh();
        PolyCar car = new PolyCar();
        long sum = 0;
        for (int i = 0; i < PHASE_CALLS; i++) {
            sum = sum * 31 + siteVeh(base, i);
        }
        out("poly.veh.base", sum);
        sum = 0;
        for (int i = 0; i < PHASE_CALLS; i++) {
            sum = sum * 31 + siteVeh(car, i);
        }
        out("poly.veh.car", sum);
        PolyTruck truck = new PolyTruck();
        sum = 0;
        for (int i = 0; i < PHASE_CALLS; i++) {
            sum = sum * 31 + siteVeh(truck, i);
        }
        out("poly.veh.truck", sum);
        PolyVeh[] mixed = {base, car, truck, base, car};
        sum = 0;
        for (int i = 0; i < PHASE_CALLS; i++) {
            sum = sum * 31 + siteVeh(mixed[i % mixed.length], i);
        }
        out("poly.veh.mixed", sum);
        out("poly.veh.other", new PolyOther().compare(7));
    }

    // The same call site with lambdas, with method references and with the
    // lambdas of two other classes.
    static long opLambda(int k) {
        return k * 3 + 1;
    }

    static class PolyOps {
        long instance(int k) {
            return k * 5 + 2;
        }

        long pick(int k) {
            return (k & 1) == 0 ? k * 17 : k * 19;
        }
    }

    static void driveOps() {
        Op lambda = JitPoly::opLambda;
        Op ref = k -> k * 7 + 3;
        PolyOps ops = new PolyOps();
        Op instanceRef = ops::instance;
        Op pickRef = ops::pick;
        Op[] kinds = {lambda, ref, k -> -k, k -> k / (k == 0 ? 1 : k), instanceRef, pickRef,
                k -> k * k, k -> k ^ 0x5A5AL, k -> Long.numberOfLeadingZeros(k)};
        for (int phase = 0; phase < KINDS; phase++) {
            Op op = kinds[phase];
            long sum = 0;
            for (int i = 0; i < PHASE_CALLS; i++) {
                sum = sum * 31 + siteOp(op, i + phase);
            }
            out("poly.op.phase" + phase, sum);
        }
        long mixed = 0;
        for (int i = 0; i < PHASE_CALLS; i++) {
            mixed = mixed * 31 + siteOp(kinds[i % KINDS], i);
        }
        out("poly.op.mixed", mixed);
    }

    // equals, hashCode and compareTo reached through Object and Comparable,
    // where the argument is sometimes of another class.
    static void identitySection() {
        Shape[] all = shapes();
        PolyOther other = new PolyOther();
        for (int phase = 0; phase < KINDS; phase++) {
            Object left = all[phase];
            long sum = 0;
            for (int i = 0; i < 400; i++) {
                Object right = all[i % KINDS];
                sum = sum * 31 + (left.equals(right) ? 1 : 0);
                sum = sum * 31 + left.hashCode();
                sum = sum * 31 + right.hashCode();
                sum = sum * 31 + ((Comparable<Object>) left).compareTo(right);
            }
            sum = sum * 31 + (left.equals(other) ? 1 : 0);
            out("poly.identity.phase" + phase, sum);
        }
        long sorted = 0;
        Object[] bag = {all[4], all[0], all[8], all[3], all[1], all[7], all[2], all[5], all[6]};
        for (int i = 1; i < bag.length; i++) {
            Object key = bag[i];
            int j = i - 1;
            while (j >= 0 && ((Comparable<Object>) key).compareTo(bag[j]) < 0) {
                bag[j + 1] = bag[j];
                j--;
            }
            bag[j + 1] = key;
        }
        for (int i = 0; i < bag.length; i++) {
            sorted = sorted * 31 + bag[i].hashCode();
        }
        out("poly.identity.sorted", sorted);
        try {
            ((Comparable<Object>) all[0]).compareTo(other);
        } catch (Throwable t) {
            text("poly.identity.other", t.getClass().getName() + " " + t.getMessage());
        }
        text("poly.identity.selfEq", String.valueOf(all[2].equals(all[2])));
        text("poly.identity.nullEq", String.valueOf(all[2].equals(null)));
    }

    // Two classes that are only used from here on, so that they are loaded in
    // the middle of the run.
    static void lateSection() {
        PolyLateA a = new PolyLateA();
        PolyLateB b = new PolyLateB();
        long sumA = 0;
        long sumB = 0;
        for (int i = 0; i < PHASE_CALLS; i++) {
            sumA = sumA * 31 + a.value(i);
            sumB = sumB * 31 + b.value(i);
        }
        out("poly.late.a", sumA);
        out("poly.late.b", sumB);
        long mixed = 0;
        for (int i = 0; i < PHASE_CALLS; i++) {
            Shape s = (i & 1) == 0 ? new PolyLateA2() : new PolyLateB2();
            mixed = mixed * 31 + s.area(i);
        }
        out("poly.late.mixed", mixed);
    }

    static class PolyLateA2 extends PolyLateA implements Shape {
        @Override
        public long area(int k) {
            return value(k) * 31;
        }
    }

    static class PolyLateB2 extends PolyLateB implements Shape {
        @Override
        public long area(int k) {
            return value(k) * 31 + 1;
        }
    }

    // Single calls whose results are printed, so that a wrong value can be told
    // apart from a wrong checksum.
    static void spotChecks() {
        Shape[] all = shapes();
        for (int k = 0; k < KINDS; k++) {
            out("poly.spot.shape" + k, siteInterface(all[k], 5));
            out("poly.spot.base" + k, siteBase((Base) all[k], 5));
        }
        out("poly.spot.eq.self", all[3].equals(all[3]) ? 1 : 0);
        out("poly.spot.eq.other", all[3].equals(all[4]) ? 1 : 0);
        out("poly.spot.eq.strange", all[3].equals("aaa") ? 1 : 0);
        out("poly.spot.eq.null", all[3].equals(null) ? 1 : 0);
        out("poly.spot.hash", ((Base) all[3]).hashCode() - ((Base) all[4]).hashCode());
        out("poly.spot.cmp.self", ((Comparable<Object>) all[3]).compareTo(all[3]));
        out("poly.spot.cmp.lower", ((Comparable<Object>) all[3]).compareTo(all[4]));
        out("poly.spot.cmp.higher", ((Comparable<Object>) all[4]).compareTo(all[3]));
        PolyOps ops = new PolyOps();
        out("poly.spot.op.staticRef", siteOp(JitPoly::opLambda, 5));
        out("poly.spot.op.instanceRef", siteOp(ops::instance, 5));
        out("poly.spot.op.pickRef", siteOp(ops::pick, 5));
        out("poly.spot.op.lambda", siteOp(k -> k * 3 + 1, 5));
        out("poly.spot.veh.base", siteVeh(new PolyVeh(), 5));
        out("poly.spot.veh.car", siteVeh(new PolyCar(), 5));
        out("poly.spot.veh.truck", siteVeh(new PolyTruck(), 5));
        out("poly.spot.late.a", new PolyLateA().value(5));
        out("poly.spot.late.b", new PolyLateB().value(5));
        text("poly.spot.names", all[0].getClass().getName() + "/" + all[KINDS - 1].getClass().getName());
        text("poly.spot.format", String.format(Locale.ROOT, "%d/%d", PHASE_CALLS, KINDS));
    }
}