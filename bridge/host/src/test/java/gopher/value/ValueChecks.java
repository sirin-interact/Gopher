package gopher.value;

import gopher.boot.HostRuntime;
import gopher.scenario.Scenario;
import gopher.value.data.DialogChecks;
import gopher.value.data.FieldChecks;
import gopher.value.profile.LookupChecks;
import java.io.IOException;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;

/** Runs all checks of the value types and reports those that fail. */
public final class ValueChecks {
    private static final List<Class<?>> GROUPS = List.of(TextChecks.class, StackChecks.class, MetaChecks.class,
            ComponentChecks.class, BlockChecks.class, DataChecks.class, RegistryChecks.class, StorageChecks.class,
            CoverageChecks.class, ReferenceChecks.class, DialogChecks.class, FieldChecks.class, LookupChecks.class);

    static Path folder;

    private ValueChecks() {}

    public static void run(HostRuntime runtime, Path serverFolder) throws IOException {
        folder = serverFolder;
        int passed = 0;
        for (Class<?> group : GROUPS) {
            for (Method check : group.getDeclaredMethods()) {
                if (Modifier.isPublic(check.getModifiers()) && check.getParameterCount() == 0) {
                    passed += run(group.getSimpleName() + '.' + check.getName(), check) ? 1 : 0;
                }
            }
        }
        Files.write(folder.resolve("written.txt"), Check.WRITTEN);
        Scenario.result("value.passed", passed);
    }

    private static boolean run(String name, Method check) {
        try {
            check.invoke(null);
            return true;
        } catch (InvocationTargetException e) {
            if (e.getCause() instanceof Check.NeedsPack) {
                Scenario.result("value.skipped", name);
                return false;
            }
            Throwable cause = e.getCause();
            Scenario.result("value.failed", name + ": " + cause);
            cause.printStackTrace();
        } catch (IllegalAccessException e) {
            Scenario.result("value.failed", name + ": " + e);
        }
        return false;
    }
}
