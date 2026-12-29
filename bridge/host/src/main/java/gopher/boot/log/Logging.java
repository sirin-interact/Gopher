package gopher.boot.log;

import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.io.PrintStream;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.Set;
import java.util.logging.Handler;
import java.util.logging.LogRecord;
import java.util.logging.Logger;
import java.util.logging.SimpleFormatter;

/** Sends java.util.logging, log4j, slf4j and the standard streams to one output. */
public final class Logging {
    private static final Set<String> SERVER_LOGGERS = Set.of("", "Minecraft", "Gopher");
    private static volatile LogOutput output = new LogOutput(false);
    /** Until a plugin uses log4j, none of its classes is loaded. */
    static volatile boolean log4j;
    private static volatile boolean watched;

    private Logging() {}

    static LogOutput output() {
        return output;
    }

    /** Plugins must not read the input of this process: its end tells us that the core is gone. */
    public static void install(LogOutput target) {
        output = target;
        Logger root = Logger.getLogger("");
        for (Handler handler : root.getHandlers()) {
            root.removeHandler(handler);
        }
        root.addHandler(new JulHandler());
        System.setProperty("log4j2.configurationFactory", Log4jFactory.class.getName());
        System.setProperty("log4j2.shutdownHookEnabled", "false");
        System.setProperty("log4j2.disableJmx", "true");
        System.setOut(new PrintStream(new LineStream(LogOutput.Level.INFO), true, StandardCharsets.UTF_8));
        System.setErr(new PrintStream(new LineStream(LogOutput.Level.ERROR), true, StandardCharsets.UTF_8));
        System.setIn(InputStream.nullInputStream());
    }

    /** Looks whether plugins have added filters or appenders to log4j. They then hear of everything that is logged. */
    public static void look() {
        if (log4j && Log4jFactory.watched() != watched) {
            turn();
        }
    }

    private static synchronized void turn() {
        boolean now = Log4jFactory.watched();
        if (now != watched) {
            watched = now;
            output.order('L', now ? 1 : 0);
        }
    }

    private static void write(LogOutput.Level level, String logger, String message, Throwable failure) {
        try {
            look();
            if (watched && Log4jFactory.log(logger, level, message, failure)) {
                return;
            }
        } catch (RuntimeException | Error e) {
            output.write(LogOutput.Level.ERROR, "", "A plugin failed to look at a line of the log", e);
        }
        output.write(level, tag(logger), message, failure);
    }

    /** Reports something that must be seen even while the process is about to end. */
    public static void error(String message, Throwable cause) {
        output.write(LogOutput.Level.ERROR, "", message, cause);
    }

    static String tag(String loggerName) {
        return loggerName == null || SERVER_LOGGERS.contains(loggerName) ? "" : loggerName;
    }

    private static final class JulHandler extends Handler {
        private static final SimpleFormatter MESSAGES = new SimpleFormatter();

        @Override
        public void publish(LogRecord record) {
            if (isLoggable(record)) {
                write(level(record.getLevel().intValue()), record.getLoggerName(),
                        MESSAGES.formatMessage(record), record.getThrown());
            }
        }

        private static LogOutput.Level level(int value) {
            if (value >= java.util.logging.Level.SEVERE.intValue()) {
                return LogOutput.Level.ERROR;
            }
            if (value >= java.util.logging.Level.WARNING.intValue()) {
                return LogOutput.Level.WARN;
            }
            return value >= java.util.logging.Level.CONFIG.intValue() ? LogOutput.Level.INFO : LogOutput.Level.DEBUG;
        }

        @Override
        public void flush() {}

        @Override
        public void close() {}
    }

    /** Turns what is printed into one record per line. */
    private static final class LineStream extends OutputStream {
        private static final int LONGEST = 1 << 16;

        private final LogOutput.Level level;
        private byte[] line = new byte[256];
        private int length;

        LineStream(LogOutput.Level level) {
            this.level = level;
        }

        @Override
        public synchronized void write(int value) {
            if (value == '\n' || length == LONGEST) {
                Logging.write(level, "", new String(line, 0, length, StandardCharsets.UTF_8).stripTrailing(), null);
                length = 0;
            }
            if (value != '\n') {
                if (length == line.length) {
                    line = Arrays.copyOf(line, 2 * length);
                }
                line[length++] = (byte) value;
            }
        }

        @Override
        public synchronized void write(byte[] bytes, int offset, int count) throws IOException {
            for (int i = offset; i < offset + count; i++) {
                write(bytes[i]);
            }
        }
    }
}
