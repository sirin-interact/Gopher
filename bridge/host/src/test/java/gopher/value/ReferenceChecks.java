package gopher.value;

import static gopher.value.Check.same;

import java.io.IOException;
import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassModel;
import java.lang.classfile.constantpool.ClassEntry;
import java.lang.classfile.constantpool.FieldRefEntry;
import java.lang.classfile.constantpool.MemberRefEntry;
import java.lang.classfile.constantpool.PoolEntry;
import java.lang.invoke.MethodType;
import java.net.URISyntaxException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import java.util.stream.Stream;

/** The host is compiled against the newest API only, so what it calls must also exist in the older ones. */
final class ReferenceChecks {
    /** Only reached through methods that versions without these types do not have. */
    private static final Set<String> NEWER = Set.of("io.papermc.paper.persistence.PersistentDataKey",
            "io.papermc.paper.world.WorldClock");

    private ReferenceChecks() {}

    public static void everyReferenceExists() throws IOException, URISyntaxException {
        Path classes = Path.of(Values.class.getProtectionDomain().getCodeSource().getLocation().toURI());
        Set<String> missing = new TreeSet<>();
        List<Path> files;
        try (Stream<Path> all = Files.walk(classes.resolve("gopher/value"))) {
            files = all.filter(file -> file.toString().endsWith(".class")).toList();
        }
        for (Path file : files) {
            ClassModel model = ClassFile.of().parse(file);
            for (PoolEntry entry : model.constantPool()) {
                String reference = switch (entry) {
                    case MemberRefEntry member when !exists(member) -> member.owner().asInternalName() + '.'
                            + member.name().stringValue() + member.type().stringValue();
                    case ClassEntry type when !type.asInternalName().startsWith("[")
                            && load(type.asInternalName()) == null -> type.asInternalName();
                    default -> null;
                };
                if (reference != null && NEWER.stream().noneMatch(type -> reference.startsWith(type.replace('.', '/')))) {
                    missing.add(classes.relativize(file) + " needs " + reference);
                }
            }
        }
        same(Set.of(), missing);
    }

    private static Class<?> load(String internalName) {
        try {
            return Class.forName(internalName.replace('/', '.'), false, ReferenceChecks.class.getClassLoader());
        } catch (ClassNotFoundException e) {
            return null;
        }
    }

    private static boolean exists(MemberRefEntry member) {
        String owner = member.owner().asInternalName();
        if (owner.startsWith("[") || owner.startsWith("java/")) {
            return true;
        }
        Class<?> type = load(owner);
        String name = member.name().stringValue();
        String descriptor = member.type().stringValue();
        return type == null || (member instanceof FieldRefEntry
                ? hasField(type, name, descriptor) : hasMethod(type, name, descriptor));
    }

    private static Stream<Class<?>> supertypes(Class<?> type) {
        Stream<Class<?>> parents = Stream.of(type.getInterfaces());
        return type.getSuperclass() == null ? parents : Stream.concat(Stream.of(type.getSuperclass()), parents);
    }

    private static boolean hasField(Class<?> type, String name, String descriptor) {
        return Stream.of(type.getDeclaredFields()).anyMatch(field ->
                field.getName().equals(name) && field.getType().descriptorString().equals(descriptor))
                || supertypes(type).anyMatch(parent -> hasField(parent, name, descriptor));
    }

    private static boolean hasMethod(Class<?> type, String name, String descriptor) {
        if (name.equals("<init>")) {
            return Stream.of(type.getDeclaredConstructors()).anyMatch(constructor -> descriptor.equals(
                    MethodType.methodType(void.class, constructor.getParameterTypes()).descriptorString()));
        }
        return declaresMethod(type, name, descriptor)
                || supertypes(type).anyMatch(parent -> hasMethod(parent, name, descriptor))
                || type.isInterface() && declaresMethod(Object.class, name, descriptor);
    }

    private static boolean declaresMethod(Class<?> type, String name, String descriptor) {
        return Stream.of(type.getDeclaredMethods()).anyMatch(method -> method.getName().equals(name)
                && MethodType.methodType(method.getReturnType(), method.getParameterTypes()).descriptorString()
                        .equals(descriptor));
    }
}
