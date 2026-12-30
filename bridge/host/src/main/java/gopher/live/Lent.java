package gopher.live;

/**
 * Things of the core that plugins have got in the form of the official server. They change them there without telling anybody.
 * Server thread only.
 */
public final class Lent {
    /** Whoever lends something. */
    public interface Lender {
        /** Brings to the core what has changed lately. This runs before every op, so it has to be quick when there is nothing. */
        void hurry();

        /** Brings everything to the core. After the last call the core goes on by itself. */
        void collect(boolean isLast);

        /** Something else has changed what is lent. */
        void changed();
    }

    private static volatile Lender lender;
    private static int depth;

    private Lent() {}

    public static void lender(Lender lender) {
        Lent.lender = lender;
    }

    public static void hurry() {
        Lender now = lender;
        if (now != null) {
            now.hurry();
        }
    }

    /** The core calls, perhaps in the middle of an op. */
    public static void enter() {
        depth++;
    }

    /** The end of a call. */
    public static void leave() {
        depth--;
        Lender now = lender;
        if (now != null) {
            now.collect(depth == 0);
        }
    }

    /** What comes next needs all of it. */
    public static void collect() {
        Lender now = lender;
        if (now != null && Live.onServerThread()) {
            now.collect(false);
        }
    }

    public static void changed() {
        Lender now = lender;
        if (now != null && Live.onServerThread()) {
            now.changed();
        }
    }
}
