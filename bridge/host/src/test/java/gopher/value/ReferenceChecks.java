package gopher.value;

import static gopher.value.Check.same;

import gopher.boot.HostContext;
import gopher.value.item.HostStack;
import java.io.IOException;
import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassModel;
import java.lang.classfile.MethodModel;
import java.lang.classfile.constantpool.ClassEntry;
import java.lang.classfile.constantpool.FieldRefEntry;
import java.lang.classfile.constantpool.MemberRefEntry;
import java.lang.classfile.constantpool.PoolEntry;
import java.lang.classfile.instruction.FieldInstruction;
import java.lang.invoke.MethodType;
import java.lang.reflect.Modifier;
import java.net.URISyntaxException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import java.util.stream.Stream;
import org.bukkit.inventory.ItemStack;

/** The host is compiled against the newest API only, so what it calls must also exist in the older ones. */
final class ReferenceChecks {
    /** Only reached through methods that versions without these types do not have. */
    private static final Set<String> NEWER = Set.of("io.papermc.paper.persistence.PersistentDataKey",
            "io.papermc.paper.world.WorldClock");

    private ReferenceChecks() {}

    private static List<ClassModel> classes() throws IOException, URISyntaxException {
        Path root = Path.of(Values.class.getProtectionDomain().getCodeSource().getLocation().toURI());
        List<ClassModel> classes = new ArrayList<>();
        try (Stream<Path> files = Files.walk(root.resolve("gopher/value"))) {
            for (Path file : files.filter(path -> path.toString().endsWith(".class")
                    && !path.getFileName().toString().startsWith("Newer")).toList()) {
                classes.add(ClassFile.of().parse(file));
            }
        }
        return classes;
    }

    /** Classes that are not generated do not get bodies for what only some versions declare. */
    public static void classesWrittenByHandAreComplete() throws IOException, URISyntaxException {
        Set<String> missing = new TreeSet<>();
        for (ClassModel model : classes()) {
            Class<?> type = load(model.thisClass().asInternalName());
            boolean inherits = type.getInterfaces().length > 0 || type.getSuperclass() != Object.class;
            if (inherits && !Modifier.isAbstract(type.getModifiers())) {
                Stream.of(type.getMethods()).filter(method -> Modifier.isAbstract(method.getModifiers()))
                        .forEach(method -> missing.add(type.getName() + " lacks " + method));
            }
        }
        same(Set.of(), missing);
    }

    public static void everyReferenceExists() throws IOException, URISyntaxException {
        Set<String> missing = new TreeSet<>();
        for (ClassModel model : classes()) {
            for (PoolEntry entry : model.constantPool()) {
                String reference = switch (entry) {
                    case MemberRefEntry member when !exists(member) -> member.owner().asInternalName() + '.'
                            + member.name().stringValue() + member.type().stringValue();
                    case ClassEntry type when !type.asInternalName().startsWith("[")
                            && load(type.asInternalName()) == null -> type.asInternalName();
                    default -> null;
                };
                if (reference != null && NEWER.stream().noneMatch(type -> reference.startsWith(type.replace('.', '/')))) {
                    missing.add(model.thisClass().asInternalName() + " needs " + reference);
                }
            }
        }
        same(Set.of(), missing);
    }

    /** The stacks of the API hand their questions to ours. One that ours does not answer would go round for ever. */
    public static void stacksAnswerWhateverTheApiForwards() {
        ClassModel api = ClassFile.of().parse(
                HostContext.current().loader().classFile(ItemStack.class.getName()));
        Set<String> unanswered = new TreeSet<>();
        for (MethodModel method : api.methods()) {
            String name = method.methodName().stringValue();
            boolean open = (method.flags().flagsMask() & (ClassFile.ACC_PRIVATE | ClassFile.ACC_STATIC)) == 0;
            boolean forwards = method.code().isPresent() && method.code().get().elementStream().anyMatch(element ->
                    element instanceof FieldInstruction field && field.name().equalsString("craftDelegate"));
            if (open && forwards && !name.equals("<init>")
                    && !declaresMethod(HostStack.class, name, method.methodType().stringValue())) {
                unanswered.add(name + method.methodType().stringValue());
            }
        }
        same(Set.of(), unanswered);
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
