package gopher.value;

import static org.junit.jupiter.api.Assertions.assertAll;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;

import gopher.testing.HostRun;
import java.nio.file.Path;
import java.util.List;
import org.junit.jupiter.api.io.TempDir;
import org.junit.jupiter.api.parallel.Execution;
import org.junit.jupiter.api.parallel.ExecutionMode;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.MethodSource;

/** Runs the checks of all value types against every supported version of the API. */
@Execution(ExecutionMode.CONCURRENT)
class ValueTest {
    @TempDir
    Path folder;

    static List<String> versions() {
        return HostRun.versions();
    }

    @ParameterizedTest
    @MethodSource("versions")
    void valuesBehaveLikeThoseOfAServer(String version) {
        HostRun run = HostRun.start(version, folder, "values");
        assertAll(
                () -> assertEquals(0, run.exitCode(), run::toString),
                () -> assertEquals(List.of(), run.results("value.failed")),
                () -> assertEquals(List.of(), run.results("missing")),
                () -> assertTrue(Integer.parseInt(run.results("value.passed").getFirst()) > 40, run::toString));
    }
}
