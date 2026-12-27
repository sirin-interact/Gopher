package gopher.link;

import java.util.Map;
import java.util.logging.Logger;

/** Prints what every thread is doing. */
final class ThreadDump {
    private static final Logger LOG = Logger.getLogger("Gopher");

    private ThreadDump() {}

    static void log() {
        StringBuilder text = new StringBuilder("Threads of the plugin host:");
        for (Map.Entry<Thread, StackTraceElement[]> entry : Thread.getAllStackTraces().entrySet()) {
            Thread thread = entry.getKey();
            text.append("\n\"").append(thread.getName()).append("\" ").append(thread.getState());
            for (StackTraceElement frame : entry.getValue()) {
                text.append("\n    at ").append(frame);
            }
        }
        LOG.warning(text.toString());
    }
}
