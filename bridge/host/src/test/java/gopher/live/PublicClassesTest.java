package gopher.live;

import static org.junit.jupiter.api.Assertions.assertEquals;

import java.io.IOException;
import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassModel;
import java.lang.reflect.AccessFlag;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.stream.Stream;
import org.junit.jupiter.api.Test;

/** Plugins ask what they get for its class and call methods of that by name, which Java refuses unless the class is public. */
final class PublicClassesTest {
    private static final List<String> API = List.of("org/bukkit/", "io/papermc/", "com/destroystokyo/", "net/kyori/");
    private static final List<String> OWN = List.of("gopher/live/", "gopher/command/", "gopher/value/", "gopher/plugin/");

    private final Map<String, ClassModel> classes = new HashMap<>();

    @Test
    void whatPluginsGetIsPublic() throws IOException {
        Path folder = Path.of("build/classes/java/main");
        try (Stream<Path> files = Files.walk(folder)) {
            for (Path file : files.filter(path -> path.toString().endsWith(".class")).toList()) {
                ClassModel model = ClassFile.of().parse(file);
                classes.put(model.thisClass().asInternalName(), model);
            }
        }
        List<String> hidden = classes.values().stream()
                .filter(model -> !model.flags().has(AccessFlag.PUBLIC) && !model.flags().has(AccessFlag.INTERFACE))
                .map(model -> model.thisClass().asInternalName())
                .filter(name -> startsWith(name, OWN) && !name.matches(".*\\$\\d+") && isOfApi(name)).sorted().toList();
        assertEquals(List.of(), hidden);
    }

    private boolean isOfApi(String name) {
        ClassModel model = classes.get(name);
        return startsWith(name, API) || model != null
                && (isOfApi(model.superclass().orElseThrow().asInternalName())
                        || model.interfaces().stream().anyMatch(parent -> isOfApi(parent.asInternalName())));
    }

    private static boolean startsWith(String name, List<String> packages) {
        return packages.stream().anyMatch(name::startsWith);
    }
}
