package gopher.boot.log;

import net.kyori.adventure.text.logger.slf4j.ComponentLogger;
import net.kyori.adventure.text.logger.slf4j.ComponentLoggerProvider;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import org.slf4j.LoggerFactory;

/** Loggers that take text components. Colours are passed on as section signs, like those of console messages. */
public abstract class ComponentLoggers implements ComponentLoggerProvider {
    public static final String SERVICE = "net.kyori.adventure.text.logger.slf4j.ComponentLoggerProvider";

    @Override
    public ComponentLogger logger(LoggerHelper helper, String name) {
        return helper.delegating(LoggerFactory.getLogger(name), LegacyComponentSerializer.legacySection()::serialize);
    }
}
