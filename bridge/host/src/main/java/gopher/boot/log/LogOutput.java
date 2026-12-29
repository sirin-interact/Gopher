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
import java.util.List;
import java.util.function.Supplier;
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

    private static final int MOST_CAUSES = 20;

    private final OutputStream out;
    private final boolean framed;

    public LogOutput(boolean framed) {
        this(new FileOutputStream(FileDescriptor.out), framed);
    }

    LogOutput(OutputStream out, boolean framed) {
        this.out = out;
        this.framed = framed;
    }

    /** Tells the core something about the log: L and whether plugins want to see its lines, K and N whether it may write one. */
    void order(char letter, long number) {
        if (framed) {
            send(("" + START + letter + SEPARATOR + number + END + '\n').getBytes(StandardCharsets.UTF_8));
        }
    }

    /** The tag names the plugin or logger and is empty for messages of the server itself. */
    public void write(Level level, String tag, String message, Throwable failure) {
        StringBuilder text = new StringBuilder(message == null ? "null" : message);
        if (failure != null) {
            text.append('\n').append(trace(failure));
        }
        send((framed ? frame(level, tag, text) : line(level, tag, text)).getBytes(StandardCharsets.UTF_8));
    }

    private void send(byte[] record) {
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
        } catch (Throwable e) {
            return plainTrace(failure);
        }
        return trace.toString().stripTrailing().replace(System.lineSeparator(), "\n");
    }

    /** The same by hand, without the words that cannot be had. */
    private static String plainTrace(Throwable failure) {
        StringBuilder trace = new StringBuilder();
        List<StackTraceElement> known = List.of();
        Throwable cause = failure;
        for (int depth = 0; cause != null && depth < MOST_CAUSES; depth++) {
            Throwable present = cause;
            trace.append(depth == 0 ? "" : "\nCaused by: ").append(attempt(present::toString,
                    present.getClass().getName() + " (cannot be printed)"));
            List<StackTraceElement> frames = List.of(attempt(present::getStackTrace, new StackTraceElement[0]));
            int common = 0;
            while (common < Math.min(frames.size(), known.size())
                    && frames.get(frames.size() - 1 - common).equals(known.get(known.size() - 1 - common))) {
                common++;
            }
            frames.subList(0, frames.size() - common).forEach(frame -> trace.append("\n\tat ").append(frame));
            trace.append(common == 0 ? "" : "\n\t... " + common + " more");
            known = frames;
            cause = attempt(present::getCause, null);
        }
        return trace.toString();
    }

    private static <T> T attempt(Supplier<T> question, T otherwise) {
        try {
            return question.get();
        } catch (Throwable e) {
            return otherwise;
        }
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
