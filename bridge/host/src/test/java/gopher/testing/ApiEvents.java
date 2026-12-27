package gopher.testing;

import gopher.synth.ClassIndex;
import gopher.synth.ClassInfo;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.lang.constant.ClassDesc;
import java.lang.constant.MethodTypeDesc;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;

/** The events of an API and what their longest constructors take. */
final class ApiEvents {
    private static final String EVENT = "org/bukkit/event/Event";
    private static final String CLASS = ".class";
    private static final String ADDRESS = "Ljava/net/SocketAddress;";

    private ApiEvents() {}

    /** Lines with the descriptor of an event and those of its arguments, in both types where the type has changed. */
    static List<String> of(Path apiJar) throws IOException {
        List<String> events = new ArrayList<>();
        try (JarFile jar = new JarFile(apiJar.toFile())) {
            ClassIndex index = new ClassIndex(name -> read(jar, name.replace('.', '/') + CLASS));
            for (JarEntry entry : jar.stream().filter(entry -> entry.getName().endsWith(CLASS)).toList()) {
                ClassInfo type = index.get(entry.getName().substring(0, entry.getName().length() - CLASS.length()));
                if (type.isAbstract() || !index.isSubtype(type.name(), EVENT)) {
                    continue;
                }
                StringBuilder line = new StringBuilder("L" + type.name() + ";");
                for (ClassDesc parameter : longest(type.constructors())) {
                    line.append(' ').append(parameter.descriptorString());
                    if (parameter.descriptorString().equals(ADDRESS)) {
                        line.append(" Ljava/net/InetAddress;");
                    }
                }
                if (type.name().endsWith("CompostItemEvent")) {
                    line.append(" Z");
                }
                events.add(line.toString());
            }
        }
        return events;
    }

    private static List<ClassDesc> longest(List<String> constructors) {
        List<ClassDesc> longest = List.of();
        for (String constructor : constructors) {
            List<ClassDesc> parameters = MethodTypeDesc.ofDescriptor(constructor).parameterList();
            longest = parameters.size() > longest.size() ? parameters : longest;
        }
        return longest;
    }

    private static byte[] read(JarFile jar, String path) {
        JarEntry entry = jar.getJarEntry(path);
        try {
            return entry == null ? null : jar.getInputStream(entry).readAllBytes();
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }
}
