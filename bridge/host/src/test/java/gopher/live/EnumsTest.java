package gopher.live;

import static org.junit.jupiter.api.Assertions.assertArrayEquals;
import static org.junit.jupiter.api.Assertions.assertEquals;

import org.junit.jupiter.api.Test;

class EnumsTest {
    /** Like the causes of kicks, where KICKED has been KICK_COMMAND up to 26.1.2. */
    public enum Api {
        PLUGIN, KICKED, UNKNOWN;

        public static final Api KICK_COMMAND = KICKED;
    }

    enum Bridge { KICKCOMMAND, PLUGIN, SPAM }

    @Test
    void constantsHaveTheirFormerNames() {
        assertArrayEquals(new Api[] {Api.KICKED, Api.PLUGIN, Api.UNKNOWN}, Enums.table(Api.class, Bridge.values(), Api.UNKNOWN));
        assertEquals(Api.KICKED, Enums.named(Api.class, "KICK_COMMAND", Api.UNKNOWN));
        assertEquals(Api.UNKNOWN, Enums.named(Api.class, "SPAM", Api.UNKNOWN));
    }
}
