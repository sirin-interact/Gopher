package gopher.command;

import com.sun.management.HotSpotDiagnosticMXBean;
import gopher.boot.HostContext;
import gopher.gen.Ask;
import gopher.gen.Events;
import gopher.plugin.HandlerTiming;
import gopher.plugin.Ledger;
import gopher.plugin.PluginHost;
import gopher.value.text.Texts;
import io.papermc.paper.plugin.configuration.PluginMeta;
import java.io.IOException;
import java.lang.management.GarbageCollectorMXBean;
import java.lang.management.ManagementFactory;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.LocalDateTime;
import java.time.format.DateTimeFormatter;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.TreeMap;
import java.util.stream.Collectors;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.event.HandlerList;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.RegisteredListener;

/** What the core asks about plugins for the commands of owners. */
public final class HostReports {
    private static final DateTimeFormatter STAMP = DateTimeFormatter.ofPattern("yyyy-MM-dd_HH.mm.ss", Locale.ROOT);
    private static final int MOST_WORKS = 3;
    private static final double NANOS_PER_MILLI = 1e6;

    private static Pauses before = new Pauses(0, 0);

    /** How often Java has stopped to clean up its memory, and for how long. */
    private record Pauses(long count, long millis) {
        static Pauses now() {
            long count = 0;
            long millis = 0;
            for (GarbageCollectorMXBean collector : ManagementFactory.getGarbageCollectorMXBeans()) {
                String name = collector.getName();
                if (!name.contains("Cycles") && !name.contains("Concurrent")) { // these run beside everything else
                    count += Math.max(collector.getCollectionCount(), 0);
                    millis += Math.max(collector.getCollectionTime(), 0);
                }
            }
            return new Pauses(count, millis);
        }
    }

    private HostReports() {}

    public static void answer(Events.HostReport e) {
        PluginHost plugins = PluginHost.current();
        Ask what = e.what() < Ask.values().length ? Ask.values()[e.what()] : Ask.TIMES;
        try {
            switch (what) {
                case TIMES -> say(e, times(plugins.versions(), plugins.timings()));
                case OPEN -> {
                    before = Pauses.now();
                    plugins.activity().open();
                }
                case CLOSE -> close(e, plugins);
                case PLUGINS -> say(e, List.of(written("plugins", describe(plugins))));
                case LISTENERS -> say(e, listeners(e.about()));
                case HEAP -> say(e, List.of("Wrote the memory of the plugins to " + dumpHeap()));
            }
        } catch (IOException failure) {
            say(e, List.of("Cannot write the file: " + failure));
        }
    }

    private static void say(Events.HostReport e, List<String> lines) {
        e.lines(lines.stream().map(line -> Texts.toBytes(Component.text(line))).toList());
    }

    /** versions leads from the names of the plugins to their versions. */
    static List<String> times(Map<String, String> versions, Collection<HandlerTiming> timings) {
        Map<String, Map<String, Long>> spent = timings.stream().collect(Collectors.groupingBy(HandlerTiming::plugin,
                Collectors.groupingBy(HandlerTiming::event, Collectors.summingLong(HandlerTiming::nanos))));
        record Load(String plugin, long nanos, String event) {}
        List<String> lines = new ArrayList<>(List.of("Time in event handlers since the start, slowest plugin first:"));
        versions.keySet().stream().map(plugin -> {
            Map<String, Long> events = spent.getOrDefault(plugin, Map.of());
            return new Load(plugin, events.values().stream().mapToLong(Long::longValue).sum(),
                    events.entrySet().stream().max(Map.Entry.comparingByValue()).map(Map.Entry::getKey).orElse(""));
        }).sorted(Comparator.comparingLong(Load::nanos).reversed().thenComparing(Load::plugin)).map(load ->
                String.format(Locale.ROOT, " - %s %s: %.1f ms", load.plugin, versions.get(load.plugin), load.nanos / NANOS_PER_MILLI)
                        + (load.nanos == 0 ? "" : ", most of it for " + load.event)).forEach(lines::add);
        return lines;
    }

    private static void close(Events.HostReport e, PluginHost plugins) {
        Ledger ledger = plugins.activity().close();
        if (ledger == null) {
            return;
        }
        Map<String, List<Ledger.Entry>> works = new LinkedHashMap<>();
        for (Ledger.Entry entry : ledger.entries()) {
            String name = plugins.nameOf(entry.work().plugin());
            if (name != null) {
                works.computeIfAbsent(name, ignored -> new ArrayList<>()).add(entry);
            }
        }
        record Load(String plugin, long nanos, String line) {}
        List<Load> loads = new ArrayList<>();
        works.forEach((plugin, entries) -> loads.add(new Load(plugin, total(entries), shares(entries))));
        loads.sort(Comparator.comparingLong(Load::nanos).reversed());
        e.names(loads.stream().map(Load::plugin).toList());
        e.nanos(loads.stream().mapToLong(Load::nanos).toArray());
        List<String> lines = new ArrayList<>(loads.stream().map(Load::line).toList());
        Runtime java = Runtime.getRuntime();
        lines.add("  " + mebibytes(java.totalMemory() - java.freeMemory()) + " of " + mebibytes(java.maxMemory())
                + " MiB of memory for plugins");
        Pauses now = Pauses.now();
        if (now.millis > before.millis) {
            lines.add("  Java stopped the plugins " + (now.count - before.count) + " times to clean up its memory, for "
                    + (now.millis - before.millis) + " ms in total");
        }
        say(e, lines);
    }

    private static long mebibytes(long bytes) {
        return bytes >> 20;
    }

    private static long total(List<Ledger.Entry> entries) {
        return entries.stream().mapToLong(Ledger.Entry::nanos).sum();
    }

    static String shares(List<Ledger.Entry> entries) {
        long total = Math.max(total(entries), 1);
        return entries.stream().limit(MOST_WORKS).filter(entry -> entry.nanos() * 100 / total > 0)
                .map(entry -> entry.work().what() + " " + entry.nanos() * 100 / total + "%").collect(Collectors.joining(", "));
    }

    private static Path fresh(String folder, String name) throws IOException {
        Path files = HostContext.current().serverFolder().resolve(folder);
        Files.createDirectories(files);
        return files.resolve(name.formatted(LocalDateTime.now().format(STAMP)));
    }

    private static String shown(Path file) {
        return HostContext.current().serverFolder().relativize(file).toString().replace('\\', '/');
    }

    private static String written(String what, List<String> lines) throws IOException {
        Path file = fresh("debug", what + "-%s.txt");
        Files.write(file, lines);
        return "Wrote the " + what + " to " + shown(file);
    }

    private static List<String> describe(PluginHost plugins) {
        List<String> lines = new ArrayList<>();
        for (Plugin plugin : Bukkit.getPluginManager().getPlugins()) {
            PluginMeta about = plugin.getPluginMeta();
            Path file = plugins.fileOf(plugin);
            lines.add(about.getName() + " " + about.getVersion() + (plugin.isEnabled() ? "" : " (disabled)"));
            lines.add("  file: " + (file == null ? "none" : file.getFileName()));
            lines.add("  main class: " + about.getMainClass());
            lines.add("  API version: " + about.getAPIVersion());
            lines.add("  loaded: " + about.getLoadOrder());
            lines.add("  needs: " + about.getPluginDependencies());
            lines.add("  uses: " + about.getPluginSoftDependencies());
            lines.add("  loaded before: " + about.getLoadBeforePlugins());
            lines.add("  stands for: " + about.getProvidedPlugins());
        }
        lines.addAll(plugins.doubts());
        return lines;
    }

    private static List<String> listeners(String about) throws IOException {
        Map<String, List<String>> byEvent = new TreeMap<>();
        for (HandlerList list : HandlerList.getHandlerLists()) {
            for (RegisteredListener listener : list.getRegisteredListeners()) {
                String event = PluginHost.eventOf(listener);
                boolean wanted = about.isEmpty() || about.equalsIgnoreCase(event)
                        || event.toLowerCase(Locale.ROOT).endsWith("." + about.toLowerCase(Locale.ROOT));
                if (wanted) {
                    byEvent.computeIfAbsent(event, ignored -> new ArrayList<>()).add("  " + listener.getPriority() + " "
                            + listener.getPlugin().getName() + ": " + listener.getListener().getClass().getName()
                            + (listener.isIgnoringCancelled() ? ", not when it is cancelled" : ""));
                }
            }
        }
        List<String> lines = new ArrayList<>();
        byEvent.forEach((event, entries) -> {
            lines.add(event + ":");
            lines.addAll(entries);
        });
        if (about.isEmpty()) {
            return List.of(written("listeners", lines));
        }
        return lines.isEmpty() ? List.of("No plugin listens to " + about) : lines;
    }

    /** Everything stands still meanwhile, a few seconds for each gigabyte. */
    private static String dumpHeap() throws IOException {
        Path file = fresh("dumps", "heap-dump-%s-plugins.hprof");
        ManagementFactory.getPlatformMXBean(HotSpotDiagnosticMXBean.class).dumpHeap(file.toString(), true);
        return shown(file);
    }
}
