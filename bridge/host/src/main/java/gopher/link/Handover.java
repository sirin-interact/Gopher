package gopher.link;

/**
 * When the plugins run in the process of the server, the server thread is a coroutine of the goroutine that ticks: only one
 * of both runs at a time, and each gives the turn to the other without waking anybody.
 */
final class Handover {
    static final boolean USED = isUsed();

    private Handover() {}

    private static boolean isUsed() {
        try {
            return used();
        } catch (UnsatisfiedLinkError e) { // a process of its own, with any Java
            return false;
        }
    }

    private static native boolean used();

    /** Returns when it is our turn again. */
    static native void give();
}
