package gopher.plugin;

import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStreamReader;
import java.io.UncheckedIOException;
import java.nio.charset.StandardCharsets;
import java.util.HashSet;
import java.util.Map;
import java.util.Set;
import java.util.TreeSet;
import java.util.concurrent.ConcurrentHashMap;
import java.util.logging.Logger;
import java.util.stream.Collectors;
import org.bukkit.event.Event;
import org.bukkit.plugin.Plugin;

/** Tells once which plugins wait for events that never come, because they would only seem to work otherwise. */
public final class Silence {
    private static final String LIST = "/gopher/plugin/silent-events.txt";
    /** Comes behind events that the host could pass on, with the name of the one that the core never sends. */
    private static final String FROM_CORE = " ";

    private final Map<String, Set<String>> waiting = new ConcurrentHashMap<>();
    private final Set<String> told = ConcurrentHashMap.newKeySet();

    private static final class Names {
        private static final Set<String> ALL = read();

        private static Set<String> read() {
            try (BufferedReader lines = new BufferedReader(new InputStreamReader(
                    Silence.class.getResourceAsStream(LIST), StandardCharsets.UTF_8))) {
                return lines.lines().map(line -> line.split(FROM_CORE)[0]).collect(Collectors.toCollection(HashSet::new));
            } catch (IOException e) {
                throw new UncheckedIOException(e);
            }
        }
    }

    /** The names of the classes of all events that nobody fires. */
    public static Set<String> events() {
        return Names.ALL;
    }

    /** Any thread. */
    void listens(Plugin plugin, Class<? extends Event> event) {
        if (Names.ALL.contains(event.getName()) && told.add(plugin.getName() + ' ' + event.getName())) {
            waiting.computeIfAbsent(plugin.getName(), name -> ConcurrentHashMap.newKeySet()).add(event.getSimpleName());
        }
    }

    /** Server thread only. */
    public void tell(Logger logger) {
        if (waiting.isEmpty()) {
            return;
        }
        for (String plugin : new TreeSet<>(waiting.keySet())) {
            logger.warning(plugin + " listens to events that this server does not have yet: "
                    + String.join(", ", new TreeSet<>(waiting.remove(plugin))));
        }
    }
}
