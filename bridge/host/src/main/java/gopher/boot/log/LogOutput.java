package gopher.boot.log;

import java.io.FileDescriptor;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.OutputStream;
import java.io.PrintWriter;
import java.io.StringWriter;
import java.nio.charset.StandardCharsets;
import java.time.LocalTime;
import java.time.format.DateTimeFormatter;
import java.util.regex.Pattern;

/**
 * Writes log records to the real standard output. Framed records are for the core, which owns console and log file:
 * STX, level, thread, tag and message separated by US, then ETX and a line feed.
 */
public final class LogOutput {
    /** Severity of a record. The first letter is what a frame carries. */
    public enum Level { DEBUG, INFO, WARN, ERROR }

    private static final char START = 0x02;
    private static final char END = 0x03;
    private static final char SEPARATOR = 0x1F;
    private static final Pattern CONTROL = Pattern.compile("[\\x02\\x03\\x1F]");
    private static final Pattern COLOR = Pattern.compile("\u00a7[0-9a-fk-orxA-FK-ORX]");
    private static final DateTimeFormatter TIME = DateTimeFormatter.ofPattern("HH:mm:ss");

    private final OutputStream out;
    private final boolean framed;

    public LogOutput(boolean framed) {
        this(new FileOutputStream(FileDescriptor.out), framed);
    }

    LogOutput(OutputStream out, boolean framed) {
        this.out = out;
        this.framed = framed;
    }

    /** The tag names the plugin or logger and is empty for messages of the server itself. */
    public void write(Level level, String tag, String message, Throwable failure) {
        StringBuilder text = new StringBuilder(message == null ? "null" : message);
        if (failure != null) {
            text.append('\n').append(trace(failure));
        }
        byte[] record = (framed ? frame(level, tag, text) : line(level, tag, text)).getBytes(StandardCharsets.UTF_8);
        synchronized (out) {
            try {
                out.write(record);
                out.flush();
            } catch (IOException coreIsGone) {
                return;
            }
        }
    }

    /** Exceptions of plugins may throw another one while they are printed. */
    private static String trace(Throwable failure) {
        StringWriter trace = new StringWriter();
        try {
            failure.printStackTrace(new PrintWriter(trace, true));
        } catch (RuntimeException e) {
            return failure.getClass().getName() + " (cannot be printed)";
        }
        return trace.toString().stripTrailing().replace(System.lineSeparator(), "\n");
    }

    private static String frame(Level level, String tag, CharSequence text) {
        return START + level.name().substring(0, 1) + SEPARATOR + clean(Thread.currentThread().getName()) + SEPARATOR
                + clean(tag) + SEPARATOR + clean(text) + END + '\n';
    }

    private static String clean(CharSequence text) {
        return CONTROL.matcher(text).replaceAll("?");
    }

    private static String line(Level level, String tag, CharSequence text) {
        String prefix = tag.isEmpty() ? "" : "[" + tag + "] ";
        return "[" + TIME.format(LocalTime.now()) + " " + level + "]: " + prefix + COLOR.matcher(text).replaceAll("") + "\n";
    }
}
