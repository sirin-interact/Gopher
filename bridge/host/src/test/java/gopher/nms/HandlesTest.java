package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

import java.lang.reflect.Field;
import org.junit.jupiter.api.Test;

class HandlesTest {
    private static final class Rule {
        private static final String SHARED = "all";
        private final int level = Integer.parseInt("7");
    }

    @Test
    void whoeverReadsAFieldNeedsTheRightToDoSo() throws ReflectiveOperationException {
        assertEquals(7, Handles.read(Rule.class.getDeclaredField("level"), new Rule()));
        assertEquals("all", Handles.read(Rule.class.getDeclaredField("SHARED"), null));
        Field foreign = Thread.class.getDeclaredField("name");
        assertThrows(IllegalAccessException.class, () -> Handles.read(foreign, Thread.currentThread()));
    }
}
