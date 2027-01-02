import java.io.PrintWriter;
import java.io.StringWriter;
import java.util.ArrayList;
import java.util.List;
import java.util.logging.Formatter;
import java.util.logging.Filter;
import java.util.logging.Handler;
import java.util.logging.Level;
import java.util.logging.LogRecord;
import java.util.logging.Logger;
import java.util.logging.MemoryHandler;
import java.util.logging.StreamHandler;

/** java.util.logging with own handlers, formatters, levels, filters and System.Logger. */
public class LibLogging {
    public static void main(String[] args) throws Exception {
        setup();
        levels();
        records();
        filtering();
        children();
        memory();
        systemLogger();
    }

    static final List<LogRecord> seen = new ArrayList<>();

    static void line(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void setup() {
        Logger root = Logger.getLogger("app");
        root.setLevel(Level.ALL);
        root.setUseParentHandlers(false);
        root.setFilter(new LibLoggingAll());
        LibLoggingCollect collect = new LibLoggingCollect();
        collect.setLevel(Level.ALL);
        collect.setFormatter(new LibLoggingFormat());
        root.addHandler(collect);
        line("setup.name", root.getName());
        line("setup.level", root.getLevel() + " " + root.getLevel().getName());
        line("setup.useParentHandlers", root.getUseParentHandlers());
        line("setup.parent", root.getParent() == null ? "none" : root.getParent().getName());
        line("setup.handlers", root.getHandlers().length);
        line("setup.resources", root.getResourceBundle());
        line("setup.filterCount", root.getFilter().getClass().getSimpleName());
        line("setup.manager", java.util.logging.LogManager.getLogManager() != null);
        line("setup.global", Logger.GLOBAL_LOGGER_NAME);
    }

    static void levels() {
        Logger log = Logger.getLogger("app");
        for (Level level : new Level[] {Level.OFF, Level.SEVERE, Level.WARNING, Level.INFO, Level.CONFIG,
                Level.FINE, Level.FINER, Level.FINEST, Level.ALL}) {
            line("level." + level.getName(), log.isLoggable(level) + " " + level.intValue());
        }
        log.setLevel(Level.INFO);
        for (Level level : new Level[] {Level.WARNING, Level.INFO, Level.CONFIG, Level.FINE}) {
            line("level.at." + level.getName(), log.isLoggable(level));
        }
        line("level.parent", log.getLevel() + " " + Logger.getLogger("app").getLevel());
        log.setLevel(Level.OFF);
        line("level.off", log.isLoggable(Level.SEVERE) + " " + log.getLevel().getName());
        log.setLevel(Level.ALL);
    }

    static void records() {
        Logger log = Logger.getLogger("app");
        seen.clear();
        log.log(Level.INFO, "plain message");
        log.log(Level.INFO, "with {0} and {1}", new Object[] {"a", 2});
        log.log(Level.INFO, "with {0}", "single");
        log.log(Level.FINE, "hidden at INFO");
        log.log(Level.SEVERE, "failing", new IllegalStateException("inner cause"));
        log.info("short cut");
        log.warning("another");
        log.finer("below FINE");
        log.log(Level.INFO, (String) null);
        log.log(Level.INFO, "with {0,number,integer} money", new Object[] {Long.valueOf(1234)});
        line("records.count", seen.size());
        for (int i = 0; i < seen.size(); i++) {
            LogRecord r = seen.get(i);
            line("record." + i, r.getLevel().getName() + " " + r.getLoggerName() + " " + r.getMessage()
                    + " " + (r.getParameters() == null ? -1 : r.getParameters().length) + " " + (r.getThrown() == null ? "-" : r.getThrown().getClass().getSimpleName()));
        }
        LogRecord last = seen.get(seen.size() - 1);
        line("record.last.source", last.getSourceClassName() + " " + last.getSourceMethodName());
        line("record.sequence", last.getSequenceNumber() >= 0);
        line("record.thread", last.getThreadID() >= 0 || last.getThreadID() == 0);
        line("record.millis", last.getMillis() >= 0);
        Throwable thrown = seen.get(4).getThrown();
        line("record.thrown", thrown.getMessage() + " " + thrown.getCause());
        StringWriter trace = new StringWriter();
        thrown.printStackTrace(new PrintWriter(trace));
        line("record.stack", trace.toString().startsWith("java.lang.IllegalStateException"));
        line("record.stackDepth", thrown.getStackTrace().length > 0);
    }

    static void filtering() {
        Logger log = Logger.getLogger("app");
        LibLoggingCollect collect = (LibLoggingCollect) log.getHandlers()[0];
        collect.clear();
        seen.clear();
        log.setFilter(new LibLoggingOnly(Level.WARNING));
        log.log(Level.WARNING, "kept");
        log.log(Level.INFO, "dropped");
        log.log(Level.SEVERE, "also kept");
        line("filter.records", seen.size());
        for (int i = 0; i < seen.size(); i++) line("filter." + i, seen.get(i).getLevel().getName());
        log.setFilter(new LibLoggingAll());
        Handler inner = new LibLoggingCollect();
        inner.setFilter(new LibLoggingOnly(Level.FINE));
        log.addHandler(inner);
        inner.setLevel(Level.ALL);
        log.log(Level.FINE, "to the inner handler");
        log.log(Level.INFO, "past the inner filter");
        line("filter.inner", ((LibLoggingCollect) inner).messages.size());
        log.setFilter(null);
        log.log(Level.INFO, "no filter again");
        line("filter.after-null", seen.size());
        log.getHandlers()[0].setLevel(Level.SEVERE);
        log.info("below the handler level");
        line("filter.handler-level", seen.size());
        log.getHandlers()[0].setLevel(Level.ALL);
        log.removeHandler(inner);
        line("filter.handlers", log.getHandlers().length);
        for (int i = 0; i < log.getHandlers().length; i++) {
            line("filter.handler." + i, log.getHandlers()[i].getLevel().getName()
                    + " " + log.getHandlers()[i].getFormatter().getClass().getSimpleName());
        }
        line("filter.collect", collect.messages.size());
    }

    static void children() {
        Logger app = Logger.getLogger("app");
        Logger db = Logger.getLogger("app.db");
        line("child.name", db.getName());
        line("child.parent", db.getParent().getName());
        line("child.useParentHandlers", db.getUseParentHandlers());
        line("child.handlers", db.getHandlers().length);
        line("child.level", db.getLevel());
        db.setLevel(Level.FINE);
        line("child.effective", db.getLevel().getName());
        seen.clear();
        db.info("from the child");
        line("child.records", seen.size());
        db.setUseParentHandlers(false);
        seen.clear();
        db.info("detached");
        line("child.detached", seen.size());
        db.setUseParentHandlers(true);
        seen.clear();
        db.info("attached again");
        line("child.attached", seen.size());
        line("child.orphan", Logger.getLogger("app.db.y").getParent().getName());
        line("child.root", Logger.getLogger("app.db.x").getParent().getName());
        Logger deep = Logger.getLogger("app.db.x.y.z");
        int depth = 0;
        for (Logger at = deep; at != null; at = at.getParent()) {
            line("child.ancestor." + depth, at.getName());
            depth++;
        }
        line("child.depth", depth);
    }

    static void memory() {
        LibLoggingCollect target = new LibLoggingCollect();
        target.setFormatter(new LibLoggingFormat());
        MemoryHandler buffer = new MemoryHandler(target, 3, Level.WARNING);
        buffer.setLevel(Level.ALL);
        Logger log = Logger.getLogger("app.mem");
        log.setUseParentHandlers(false);
        log.addHandler(buffer);
        log.info("one");
        log.info("two");
        log.info("three");
        line("memory.level", buffer.getLevel().getName() + " " + buffer.getEncoding());
        line("memory.before", target.messages.size());
        buffer.push();
        line("memory.after-push", target.messages.size());
        for (String m : target.messages) line("memory.line", m);
        target.messages.clear();
        log.warning("urgent");
        line("memory.urgent", target.messages.size());
        for (String m : target.messages) line("memory.urgent.line", m);
        target.messages.clear();
        buffer.flush();
        line("memory.flush", target.messages.size());
        log.setLevel(Level.OFF);
        log.info("muted");
        line("memory.muted", target.messages.size());
        log.removeHandler(buffer);
        buffer.close();
        line("memory.closed", log.getHandlers().length);
    }

    static void systemLogger() {
        Logger root = Logger.getLogger("");
        root.setLevel(Level.ALL);
        root.setUseParentHandlers(false);
        LibLoggingCollect collect = new LibLoggingCollect();
        collect.setFormatter(new LibLoggingFormat());
        root.addHandler(collect);
        System.Logger system = System.getLogger("sys");
        line("system.level", system.isLoggable(System.Logger.Level.TRACE) + " "
                + system.isLoggable(System.Logger.Level.OFF.name() == null ? System.Logger.Level.INFO : System.Logger.Level.OFF));
        for (System.Logger.Level level : System.Logger.Level.values()) {
            line("system." + level, system.isLoggable(level));
        }
        system.log(System.Logger.Level.INFO, "message {0}", "value");
        system.log(System.Logger.Level.WARNING, "warn {0} {1}", 1, true);
        system.log(System.Logger.Level.ERROR, "error", new IllegalStateException("boom"));
        system.log(System.Logger.Level.DEBUG, "hidden");
        line("system.records", collect.messages.size());
        for (String m : collect.messages) line("system.line", m);
        line("system.levels", System.Logger.Level.values().length);
        root.removeHandler(collect);
    }

    static final class LibLoggingCollect extends StreamHandler {
        final List<String> messages = new ArrayList<>();

        LibLoggingCollect() {
            setOutputStream(new java.io.OutputStream() {
                public void write(int b) {
                    messages.add(String.valueOf((char) b));
                }

                public void write(byte[] b, int off, int len) {
                    messages.add(new String(b, off, len));
                }
            });
        }

        void clear() {
            messages.clear();
        }

        public void publish(LogRecord record) {
            seen.add(record);
            super.publish(record);
        }
    }

    static final class LibLoggingFormat extends Formatter {
        public String format(LogRecord record) {
            String message = formatMessage(record);
            StringBuilder b = new StringBuilder();
            b.append(record.getLevel().getName()).append(' ').append(message);
            if (record.getThrown() != null) b.append(' ').append(record.getThrown().getClass().getSimpleName());
            return b.toString();
        }
    }

    static final class LibLoggingAll implements Filter {
        public boolean isLoggable(LogRecord record) {
            return true;
        }
    }

    static final class LibLoggingOnly implements Filter {
        private final Level level;

        LibLoggingOnly(Level level) {
            this.level = level;
        }

        public boolean isLoggable(LogRecord record) {
            return record.getLevel().intValue() >= level.intValue();
        }
    }
}