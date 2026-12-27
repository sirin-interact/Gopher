package gopher.testing;

import java.io.IOException;
import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassModel;
import java.lang.classfile.CodeElement;
import java.lang.classfile.instruction.FieldInstruction;
import java.lang.classfile.instruction.InvokeInstruction;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;

/** Finds the API classes whose static initialiser reaches the server. */
final class ServerRoots {
    private static final Set<String> SERVER = Set.of(
            "org/bukkit/Bukkit.getServer", "org/bukkit/Bukkit.getUnsafe", "org/bukkit/Bukkit.getRegistry",
            "org/bukkit/Bukkit.getTag", "org/bukkit/Bukkit.getItemFactory", "org/bukkit/Bukkit.createBlockData",
            "io/papermc/paper/registry/RegistryAccess.registryAccess", "io/papermc/paper/InternalAPIBridge.get",
            "java/util/ServiceLoader.load");

    private final Map<String, ClassModel> classes = new TreeMap<>();

    private ServerRoots(Path apiJar) throws IOException {
        try (JarFile jar = new JarFile(apiJar.toFile())) {
            for (JarEntry entry : Collections.list(jar.entries())) {
                if (entry.getName().endsWith(".class")) {
                    ClassModel model = ClassFile.of().parse(jar.getInputStream(entry).readAllBytes());
                    classes.put(model.thisClass().asInternalName(), model);
                }
            }
        }
    }

    static List<String> of(Path apiJar) throws IOException {
        ServerRoots roots = new ServerRoots(apiJar);
        List<String> found = new ArrayList<>();
        for (String name : roots.classes.keySet()) {
            if (roots.reachesServer(name, "<clinit>", "()V", new HashSet<>())) {
                found.add(name);
            }
        }
        return found;
    }

    private boolean reachesServer(String owner, String name, String descriptor, Set<String> seen) {
        ClassModel type = classes.get(owner);
        if (type == null || !seen.add(owner + '.' + name + descriptor)) {
            return false;
        }
        return type.methods().stream()
                .filter(method -> method.methodName().equalsString(name) && method.methodType().equalsString(descriptor))
                .flatMap(method -> method.code().stream())
                .flatMap(code -> code.elementStream())
                .anyMatch(element -> leadsToServer(owner, element, seen));
    }

    private boolean leadsToServer(String owner, CodeElement element, Set<String> seen) {
        if (element instanceof InvokeInstruction call) {
            String target = call.owner().asInternalName();
            String method = call.name().stringValue();
            return SERVER.contains(target + '.' + method)
                    || reachesServer(target, method, call.type().stringValue(), seen)
                    || !target.equals(owner) && reachesServer(target, "<clinit>", "()V", seen);
        }
        if (element instanceof FieldInstruction access) {
            String target = access.owner().asInternalName();
            return !target.equals(owner) && reachesServer(target, "<clinit>", "()V", seen);
        }
        return false;
    }
}
