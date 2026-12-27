package gopher.boot;

import gopher.boot.log.Logging;

/** The ways in which this process ends. */
public final class Exit {
    public static final int FAILED_START = 1;
    public static final int CORE_LOST = 72;
    public static final int BROKEN_CHANNEL = 73;
    private static final long HOOK_TIME_MILLIS = 2000;

    private Exit() {}

    /** Ends the process at once. Used when core and host no longer agree on the state of the channel. */
    public static void now(int code, String reason, Throwable cause) {
        Logging.error(reason, cause);
        Runtime.getRuntime().halt(code);
    }

    /** Runs the shutdown hooks of plugins, but does not wait long for them. */
    public static void orderly(int code) {
        Thread limit = new Thread(() -> {
            try {
                Thread.sleep(HOOK_TIME_MILLIS);
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
            }
            Runtime.getRuntime().halt(code);
        }, "Exit limit");
        limit.setDaemon(true);
        limit.start();
        System.exit(code);
    }
}
