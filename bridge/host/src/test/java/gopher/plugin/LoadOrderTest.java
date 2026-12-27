package gopher.plugin;

import static org.junit.jupiter.api.Assertions.assertEquals;

import java.io.StringReader;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import org.bukkit.plugin.InvalidDescriptionException;
import org.bukkit.plugin.PluginDescriptionFile;
import org.junit.jupiter.api.Test;

class LoadOrderTest {
    private final List<PluginEntry> plugins = new ArrayList<>();
    private final List<String> cycles = new ArrayList<>();

    private void plugin(String name, String... lines) throws InvalidDescriptionException {
        String descriptor = "name: " + name + "\nversion: 1\nmain: some.Main\n" + String.join("\n", lines);
        plugins.add(new PluginEntry(Path.of(name + ".jar"), new PluginDescriptionFile(new StringReader(descriptor))));
    }

    private String order() {
        return String.join(" ", LoadOrder.of(plugins, cycles::add).stream().map(PluginEntry::name).toList());
    }

    @Test
    void dependenciesComeFirst() throws InvalidDescriptionException {
        plugin("A", "depend: [C]");
        plugin("B", "softdepend: [D, Absent]");
        plugin("C");
        plugin("D", "loadbefore: [A]");
        assertEquals("C D A B", order());
        assertEquals(List.of(), cycles);
    }

    @Test
    void unrelatedPluginsKeepTheirOrder() throws InvalidDescriptionException {
        plugin("Z");
        plugin("A");
        plugin("M");
        assertEquals("Z A M", order());
    }

    @Test
    void anotherPluginCanStandInForADependency() throws InvalidDescriptionException {
        plugin("Shop", "depend: [Economy]");
        plugin("Modern", "provides: [Economy]");
        assertEquals("Modern Shop", order());
    }

    @Test
    void optionalDependenciesGiveWayInACircle() throws InvalidDescriptionException {
        plugin("Core", "softdepend: [Addon]");
        plugin("Addon", "depend: [Core]");
        plugin("Bridge", "softdepend: [Main]");
        plugin("Extension", "depend: [Library]");
        plugin("Library", "depend: [Main]");
        plugin("Main", "softdepend: [Extension]");
        assertEquals("Core Addon Main Bridge Library Extension", order());
        assertEquals(List.of(), cycles);
    }

    @Test
    void circlesAreNamedAndDoNotDropAnybody() throws InvalidDescriptionException {
        plugin("A", "softdepend: [B]");
        plugin("B", "softdepend: [C]");
        plugin("C", "softdepend: [A]");
        assertEquals("C B A", order());
        assertEquals(List.of("A -> B -> C -> A"), cycles);
    }
}
