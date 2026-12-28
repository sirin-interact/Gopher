package gopher.boot.log;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.io.ByteArrayOutputStream;
import java.nio.charset.StandardCharsets;
import org.junit.jupiter.api.Test;

class LogOutputTest {
    private final ByteArrayOutputStream bytes = new ByteArrayOutputStream();

    private String written() {
        return bytes.toString(StandardCharsets.UTF_8);
    }

    @Test
    void framesCarryThreadTagAndSeveralLines() {
        new LogOutput(bytes, true).write(LogOutput.Level.WARN, "Plugin", "\u00a7afirst\nsecond \u0003 \u001f", null);
        assertEquals("\u0002W\u001f" + Thread.currentThread().getName() + "\u001fPlugin\u001f\u00a7afirst\nsecond ? ?\u0003\n",
                written());
    }

    @Test
    void failuresThatCannotBePrintedAreNamed() {
        RuntimeException failure = new RuntimeException() {
            private static final long serialVersionUID = 1L;

            @Override
            public String getMessage() {
                throw new NoClassDefFoundError();
            }
        };
        failure.initCause(new IllegalStateException("the reason"));
        new LogOutput(bytes, false).write(LogOutput.Level.ERROR, "Plugin", "It broke", failure);
        assertTrue(written().contains("It broke\n" + failure.getClass().getName()), this::written);
        assertTrue(written().contains("\n\tat ") && written().contains("Caused by: " + failure.getCause()), this::written);
    }

    @Test
    void linesAreForPeople() {
        new LogOutput(bytes, false).write(LogOutput.Level.INFO, "Plugin", "\u00a7aHello \uac00", new RuntimeException("why"));
        assertTrue(written().matches("(?s)\\[\\d\\d:\\d\\d:\\d\\d INFO\\]: \\[Plugin\\] Hello \uac00\n"
                + "java.lang.RuntimeException: why\n\tat .*"), this::written);
    }
}
