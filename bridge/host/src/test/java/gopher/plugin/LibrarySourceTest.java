package gopher.plugin;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

import java.net.SocketTimeoutException;
import java.util.logging.Logger;
import org.eclipse.aether.DefaultRepositorySystemSession;
import org.junit.jupiter.api.Test;

class LibrarySourceTest {
    private static final Logger LOGGER = Logger.getLogger("LibrarySourceTest");

    /** Like the ones of the API. */
    private static final class Source {
        private final DefaultRepositorySystemSession session = new DefaultRepositorySystemSession();
        private int asked;

        String answer(int silent) throws Exception {
            if (++asked <= silent) {
                throw new RuntimeException("Error resolving libraries", new SocketTimeoutException("Read timed out"));
            }
            return "found";
        }
    }

    @Test
    void asksAgainWhenAConnectionGoesSilent() throws Exception {
        Source source = new Source();
        source.session.setReadOnly();
        assertEquals("found", LibrarySource.fetch(source, "Plugin", LOGGER, () -> source.answer(3)));
        assertEquals(4, source.asked);
        assertEquals(10_000, source.session.getConfigProperties().get(LibrarySource.LIMIT));
    }

    @Test
    void givesUpInTheEnd() {
        Source source = new Source();
        assertThrows(RuntimeException.class, () -> LibrarySource.fetch(source, "Plugin", LOGGER, () -> source.answer(100)));
        assertEquals(5, source.asked);
    }

    @Test
    void countsForEachFile() throws Exception {
        int[] asked = {0};
        assertEquals("found", LibrarySource.fetch(new Source(), "Plugin", LOGGER, () -> {
            if (asked[0]++ < 12) {
                throw new RuntimeException("Could not transfer file " + asked[0] / 4, new SocketTimeoutException("Read timed out"));
            }
            return "found";
        }));
    }

    @Test
    void doesNotRepeatOtherFailures() {
        int[] asked = {0};
        assertThrows(IllegalStateException.class, () -> LibrarySource.fetch(new Object(), "Plugin", LOGGER, () -> {
            asked[0]++;
            throw new IllegalStateException("there is no such library");
        }));
        assertEquals(1, asked[0]);
    }
}
