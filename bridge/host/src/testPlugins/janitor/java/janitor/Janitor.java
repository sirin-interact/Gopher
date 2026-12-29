package janitor;

import java.util.List;
import java.util.concurrent.CopyOnWriteArrayList;
import org.apache.logging.log4j.LogManager;
import org.apache.logging.log4j.core.LogEvent;
import org.apache.logging.log4j.core.Logger;
import org.apache.logging.log4j.core.appender.AbstractAppender;
import org.apache.logging.log4j.core.config.Property;
import org.apache.logging.log4j.core.filter.AbstractFilter;
import org.apache.logging.log4j.message.Message;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.plugin.java.JavaPlugin;

/** Looks after the log and the switches of the server. */
public final class Janitor extends JavaPlugin {
    private final List<String> heard = new CopyOnWriteArrayList<>();

    @Override
    public void onEnable() {
        Logger root = (Logger) LogManager.getRootLogger();
        root.addFilter(new AbstractFilter() {
            @Override
            public Result filter(LogEvent event) {
                return judge(event.getMessage().getFormattedMessage());
            }

            @Override
            public Result filter(Logger logger, org.apache.logging.log4j.Level level, org.apache.logging.log4j.Marker marker,
                    Message message, Throwable failure) {
                return judge(message.getFormattedMessage());
            }

            private Result judge(String message) {
                return message.contains("/login ") ? Result.DENY : Result.NEUTRAL;
            }
        });
        AbstractAppender ear = new AbstractAppender("Janitor", null, null, true, Property.EMPTY_ARRAY) {
            @Override
            public void append(LogEvent event) {
                heard.add(event.getThreadName() + "|" + event.getLoggerName() + "|" + event.getLevel() + "|"
                        + event.getMessage().getFormattedMessage());
            }
        };
        ear.start();
        root.addAppender(ear);
        getLogger().info("my own line with /login 1234");
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] args) {
        switch (args[0]) {
            case "heard" -> {
                String wanted = String.join(" ", List.of(args).subList(1, args.length));
                List<String> found = heard.stream().filter(line -> line.contains(wanted) && !line.contains("janitor")).toList();
                getSLF4JLogger().info("janitor heard {}: {}", found.size(), found);
            }
            case "switches" -> {
                getServer().setWhitelist(true);
                getServer().setIdleTimeout(7);
            }
            case "restart" -> getServer().spigot().restart();
            default -> {
                return false;
            }
        }
        return true;
    }
}
