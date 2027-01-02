/** What a method does not read any more must not stay in memory, whether the method is interpreted or has gone over into compiled code. */
public class DeadLocals {
    static long sum;

    static byte[][] make(int seed) {
        byte[][] a = new byte[120][];
        for (int i = 0; i < a.length; i++) {
            a[i] = new byte[1_000_000];
            a[i][seed] = (byte) i;
        }
        return a;
    }

    static int count(byte[][] a, int seed) {
        int n = 0;
        for (byte[] b : a) n += b[seed];
        return n;
    }

    static void loopBetween() {
        byte[][] first = make(1);
        System.out.println("first: " + count(first, 1));
        for (int i = 0; i < 300_000; i++) sum += i ^ (sum >> 3); // goes over into compiled code here
        byte[][] second = make(2);
        System.out.println("second: " + count(second, 2));
    }

    static void handler() {
        byte[][] kept = make(3);
        byte[][] lost = null;
        try {
            lost = make(-1);
        } catch (ArrayIndexOutOfBoundsException e) {
            System.out.println("caught: " + e.getMessage() + " " + (lost == null) + " " + count(kept, 3)); // the handler reads it
        }
        byte[][] next = make(4);
        System.out.println("next: " + count(next, 4));
    }

    public static void main(String[] args) {
        byte[][] a = make(5);
        System.out.println("a: " + count(a, 5));
        byte[][] b = make(6);
        System.out.println("b: " + count(b, 6));
        b = null;
        loopBetween();
        handler();
        a = make(7);
        System.out.println("a again: " + count(a, 7));
    }
}
