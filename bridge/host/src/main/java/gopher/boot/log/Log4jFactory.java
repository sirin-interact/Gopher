package gopher.boot.log;

import java.net.URI;
import java.util.Collection;
import org.apache.logging.log4j.Level;
import org.apache.logging.log4j.core.Filter;
import org.apache.logging.log4j.core.LogEvent;
import org.apache.logging.log4j.core.Logger;
import org.apache.logging.log4j.core.LoggerContext;
import org.apache.logging.log4j.core.appender.AbstractAppender;
import org.apache.logging.log4j.core.config.AbstractConfiguration;
import org.apache.logging.log4j.core.config.Configuration;
import org.apache.logging.log4j.core.config.ConfigurationFactory;
import org.apache.logging.log4j.core.config.ConfigurationSource;
import org.apache.logging.log4j.core.config.LoggerConfig;
import org.apache.logging.log4j.core.config.Property;
import org.apache.logging.log4j.core.impl.Log4jLogEvent;
import org.apache.logging.log4j.message.SimpleMessage;

/** Configures log4j without a file. Created by log4j itself when the first plugin asks for a logger. */
public final class Log4jFactory extends ConfigurationFactory {
    private static volatile LoggerContext context;
    private static final ThreadLocal<Passage> PASSAGE = new ThreadLocal<>();

    /** An event on its way through what plugins have added. */
    private static final class Passage {
        private LogEvent event;
        private boolean arrived;
    }

    @Override
    protected String[] getSupportedTypes() {
        return new String[] {"*"};
    }

    @Override
    public Configuration getConfiguration(LoggerContext context, ConfigurationSource source) {
        return new HostConfiguration(context);
    }

    @Override
    public Configuration getConfiguration(LoggerContext context, String name, URI location) {
        return new HostConfiguration(context);
    }

    /** Whether plugins have added something that wants to see or stop messages. */
    static boolean watched() {
        LoggerContext context = Log4jFactory.context;
        if (context == null || !(context.getConfiguration() instanceof HostConfiguration configuration)) {
            return false;
        }
        return configuration.getFilter() != null || changed(configuration.getRootLogger())
                || changed(configuration.getLoggers().values());
    }

    private static boolean changed(Collection<LoggerConfig> loggers) {
        for (LoggerConfig logger : loggers) {
            if (changed(logger)) {
                return true;
            }
        }
        return false;
    }

    private static boolean changed(LoggerConfig logger) {
        return logger.getFilter() != null || logger.getLevel().isMoreSpecificThan(Level.WARN)
                || logger.getAppenders().values().stream().anyMatch(appender -> !(appender instanceof HostAppender));
    }

    /** Leads a message past all filters and appenders. Reports whether it got through to the log of the server. */
    static boolean show(String logger, LogOutput.Level level, String thread, String text) {
        return pass(event(logger, level, text, null).setThreadName(thread).build(), false);
    }

    /** Logs a message that did not come from log4j. Reports false when it has to be written in another way. */
    static boolean log(String logger, LogOutput.Level level, String text, Throwable failure) {
        if (PASSAGE.get() != null) {
            return false;
        }
        pass(event(logger, level, text, failure).build(), true);
        return true;
    }

    private static Log4jLogEvent.Builder event(String logger, LogOutput.Level level, String text, Throwable failure) {
        return Log4jLogEvent.newBuilder().setLoggerName(logger == null ? "" : logger).setLevel(Level.valueOf(level.name()))
                .setMessage(new SimpleMessage(text)).setThrown(failure);
    }

    private static boolean pass(LogEvent event, boolean write) {
        LoggerContext context = Log4jFactory.context;
        if (context == null) {
            return true;
        }
        Passage passage = new Passage();
        passage.event = write ? null : event;
        PASSAGE.set(passage);
        try {
            Logger logger = context.getLogger(event.getLoggerName());
            Filter filter = context.getConfiguration().getFilter();
            Filter.Result result = filter == null ? Filter.Result.NEUTRAL
                    : filter.filter(logger, event.getLevel(), null, event.getMessage(), event.getThrown());
            if (result == Filter.Result.NEUTRAL && filter != null) {
                result = filter.filter(event);
            }
            LoggerConfig target = logger.get();
            if (result == Filter.Result.DENY
                    || result == Filter.Result.NEUTRAL && !event.getLevel().isMoreSpecificThan(target.getLevel())) {
                return false;
            }
            target.log(event);
            return passage.arrived;
        } finally {
            PASSAGE.remove();
        }
    }

    private static final class HostConfiguration extends AbstractConfiguration {
        HostConfiguration(LoggerContext context) {
            super(context, ConfigurationSource.NULL_SOURCE);
        }

        @Override
        protected void doConfigure() {
            HostAppender appender = new HostAppender();
            appender.start();
            addAppender(appender);
            LoggerConfig root = getRootLogger();
            root.setLevel(Level.INFO);
            root.addAppender(appender, null, null);
            Log4jFactory.context = getLoggerContext();
            Logging.log4j = true;
        }
    }

    private static final class HostAppender extends AbstractAppender {
        HostAppender() {
            super("Gopher", null, null, true, Property.EMPTY_ARRAY);
        }

        @Override
        public void append(LogEvent event) {
            Passage passage = PASSAGE.get();
            if (passage != null && passage.event == event) {
                passage.arrived = true;
                return;
            }
            Logging.output().write(level(event.getLevel()), Logging.tag(event.getLoggerName()),
                    event.getMessage().getFormattedMessage(), event.getThrown());
        }

        private static LogOutput.Level level(Level level) {
            if (level.isMoreSpecificThan(Level.ERROR)) {
                return LogOutput.Level.ERROR;
            }
            if (level.isMoreSpecificThan(Level.WARN)) {
                return LogOutput.Level.WARN;
            }
            return level.isMoreSpecificThan(Level.INFO) ? LogOutput.Level.INFO : LogOutput.Level.DEBUG;
        }
    }
}
