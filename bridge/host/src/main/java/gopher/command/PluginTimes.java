package gopher.command;

import gopher.plugin.HandlerTiming;
import gopher.plugin.PluginHost;
import java.util.Collection;
import java.util.Comparator;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.stream.Collectors;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;

/** /gopher plugins tells which plugins take the most time. */
final class PluginTimes extends Command {
    static final String PERMISSION = "gopher.command";
    private static final String WORD = "plugins";

    PluginTimes() {
        super("gopher", "Shows how much time each plugin has taken", "/gopher " + WORD, List.of());
        setPermission(PERMISSION);
    }

    @Override
    public boolean execute(CommandSender sender, String label, String[] arguments) {
        if (!testPermission(sender)) {
            return true;
        }
        if (arguments.length != 1 || !arguments[0].equals(WORD)) {
            sender.sendMessage("Usage: " + getUsage());
            return true;
        }
        sender.sendMessage("Time in event handlers since the start, slowest plugin first:");
        lines(PluginHost.current().versions(), PluginHost.current().timings()).forEach(sender::sendMessage);
        return true;
    }

    /** versions leads from the names of the plugins to their versions. */
    static List<String> lines(Map<String, String> versions, Collection<HandlerTiming> timings) {
        Map<String, Map<String, Long>> spent = timings.stream().collect(Collectors.groupingBy(HandlerTiming::plugin,
                Collectors.groupingBy(HandlerTiming::event, Collectors.summingLong(HandlerTiming::nanos))));
        record Load(String plugin, long nanos, String event) {}
        return versions.keySet().stream().map(plugin -> {
            Map<String, Long> events = spent.getOrDefault(plugin, Map.of());
            return new Load(plugin, events.values().stream().mapToLong(Long::longValue).sum(),
                    events.entrySet().stream().max(Map.Entry.comparingByValue()).map(Map.Entry::getKey).orElse(""));
        }).sorted(Comparator.comparingLong(Load::nanos).reversed().thenComparing(Load::plugin)).map(load ->
                String.format(Locale.ROOT, " - %s %s: %.1f ms", load.plugin, versions.get(load.plugin), load.nanos / 1e6)
                        + (load.nanos == 0 ? "" : ", most of it for " + load.event)).toList();
    }

    @Override
    public List<String> tabComplete(CommandSender sender, String alias, String[] arguments) {
        return arguments.length == 1 && WORD.startsWith(arguments[0]) ? List.of(WORD) : List.of();
    }
}
