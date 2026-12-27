package gopher.boot.log;

import java.net.URI;
import org.apache.logging.log4j.Level;
import org.apache.logging.log4j.core.LogEvent;
import org.apache.logging.log4j.core.LoggerContext;
import org.apache.logging.log4j.core.appender.AbstractAppender;
import org.apache.logging.log4j.core.config.AbstractConfiguration;
import org.apache.logging.log4j.core.config.Configuration;
import org.apache.logging.log4j.core.config.ConfigurationFactory;
import org.apache.logging.log4j.core.config.ConfigurationSource;
import org.apache.logging.log4j.core.config.LoggerConfig;
import org.apache.logging.log4j.core.config.Property;

/** Configures log4j without a file. Created by log4j itself when the first plugin asks for a logger. */
public final class Log4jFactory extends ConfigurationFactory {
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
        }
    }

    private static final class HostAppender extends AbstractAppender {
        HostAppender() {
            super("Gopher", null, null, true, Property.EMPTY_ARRAY);
        }

        @Override
        public void append(LogEvent event) {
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
