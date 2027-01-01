package gopher.live;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNull;

import java.lang.ref.Reference;
import java.lang.ref.WeakReference;
import java.lang.reflect.Proxy;
import java.util.List;
import org.bukkit.metadata.FixedMetadataValue;
import org.bukkit.metadata.MetadataValue;
import org.bukkit.plugin.Plugin;
import org.junit.jupiter.api.Test;

class MetadataTest {
    private static final String MOB = "mob";
    private static final String MARK = "mark";

    private final Metadata metadata = new Metadata();

    /** Real ones equal each other, too, when they have the same name. */
    private static Plugin plugin() {
        return (Plugin) Proxy.newProxyInstance(Plugin.class.getClassLoader(), new Class<?>[] {Plugin.class},
                (self, method, arguments) -> switch (method.getName()) {
                    case "hashCode" -> 1;
                    case "equals" -> arguments[0] instanceof Plugin;
                    default -> null;
                });
    }

    private WeakReference<Plugin> marked(int value) {
        Plugin plugin = plugin();
        metadata.set(MOB, MARK, new FixedMetadataValue(plugin, value));
        assertEquals(List.of(value), marks());
        return new WeakReference<>(plugin);
    }

    private List<Integer> marks() {
        return metadata.get(MOB, MARK).stream().map(MetadataValue::asInt).toList();
    }

    private static void assertGoes(WeakReference<Plugin> plugin) throws InterruptedException {
        for (int i = 0; i < 200 && plugin.get() != null; i++) {
            System.gc();
            Thread.sleep(10);
        }
        assertNull(plugin.get(), "the metadata holds the plugin");
    }

    @Test
    void aPluginThatIsGoneTakesItsValuesAlong() throws InterruptedException {
        assertGoes(marked(1));
        assertEquals(List.of(), marks());
        assertFalse(metadata.has(MOB, MARK));
    }

    @Test
    void aPluginThatIsLoadedAgainTakesThePlaceOfTheFormer() throws InterruptedException {
        WeakReference<Plugin> former = marked(1);
        Plugin again = plugin();
        metadata.set(MOB, MARK, new FixedMetadataValue(again, 2));
        assertGoes(former);
        assertEquals(List.of(2), marks());
        metadata.remove(MOB, MARK, again);
        assertFalse(metadata.has(MOB, MARK));
        Reference.reachabilityFence(again);
    }
}
