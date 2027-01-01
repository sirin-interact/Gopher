package gopher.nms;

import java.io.IOException;
import java.io.InputStream;
import java.io.UncheckedIOException;
import java.lang.classfile.ClassBuilder;
import java.lang.classfile.ClassElement;
import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassHierarchyResolver;
import java.lang.classfile.ClassModel;
import java.lang.classfile.ClassTransform;
import java.lang.classfile.CodeBuilder;
import java.lang.classfile.FieldModel;
import java.lang.classfile.MethodModel;
import java.lang.classfile.Opcode;
import java.lang.classfile.TypeKind;
import java.lang.classfile.constantpool.ClassEntry;
import java.lang.classfile.instruction.ConstantInstruction;
import java.lang.classfile.instruction.InvokeInstruction;
import java.lang.constant.ClassDesc;
import java.lang.constant.ConstantDescs;
import java.lang.constant.MethodTypeDesc;
import java.lang.reflect.AccessFlag;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.stream.Stream;

/**
 * Members that plugins find on a real server, but not in the official classes or the API. grafts.txt lists them together
 * with the methods of this package that do the work. In those, every type that exists only at run time is an Object.
 */
final class Grafts {
    /** Replaced methods that somebody here still needs go on under a name with this in front. */
    static final String REPLACED = "official$";
    private static final String IMPLEMENTS = "implements";
    static final String GET_HANDLE = "getHandle";
    private static final String NEW = "new";
    private static final String TABLE = "/gopher/nms/grafts.txt";
    private static final Pattern MEMBER = Pattern.compile(
            "(?<inherited>inherit )?(?<static>static )?(?<type>\\S+) (?<name>[\\w<>$]+)(?:\\((?<parameters>[^)]*)\\)"
                    + "(?: = (?:(?<helper>\\w+)\\.(?<method>\\w+)(?<kept> with official)?|this\\((?<passed>.*)\\)))?)?(?: = (?<initial>true|new|\\d+))?");
    private static final List<String> OFFICIAL = List.of("net.minecraft.", "com.mojang.", "org.bukkit.craftbukkit.", "org.spigotmc.",
            "io.papermc.paper.adventure.", "io.papermc.paper.network.", "joptsimple.");
    private static final Map<String, ClassDesc> PRIMITIVES = Map.of("void", ConstantDescs.CD_void,
            "boolean", ConstantDescs.CD_boolean, "byte", ConstantDescs.CD_byte, "char", ConstantDescs.CD_char,
            "short", ConstantDescs.CD_short, "int", ConstantDescs.CD_int, "long", ConstantDescs.CD_long,
            "float", ConstantDescs.CD_float, "double", ConstantDescs.CD_double);

    private enum Kind { EXISTING, CLASS, ABSTRACT, INTERFACE }

    /** The helper is null for fields, abstract methods and constructors that pass some arguments to another one. */
    private record Member(boolean isStatic, ClassDesc type, String name, MethodTypeDesc method, ClassDesc helper,
            String target, Map<Integer, ClassDesc> passed, String initial, boolean isKept, boolean inherited) {}

    /**
     * The others are interfaces that a class gets. In front of them comes the superclass of a new class. The code of a class
     * gets other numbers.
     */
    private record Owner(String name, Kind kind, List<String> others, List<Member> members, Map<Integer, Integer> numbers) {}

    /** A method of this package that does the work of a member. */
    private record Helper(String name, MethodTypeDesc type) {}

    private final Map<String, Owner> owners = new LinkedHashMap<>();
    private final Map<ClassDesc, List<Helper>> helpers = new ConcurrentHashMap<>();
    private final Map<String, String> imports = new HashMap<>();
    /** Classes that get another superclass, which extends the present one. */
    private final Map<String, String> parents = new HashMap<>();
    private final Differences version;

    Grafts() {
        this(Differences.here());
    }

    Grafts(Differences version) {
        this.version = version;
        read(Differences.lines(TABLE));
        read(version.grafts);
    }

    private void read(List<String> lines) {
        Owner owner = null;
        for (String line : lines) {
            String[] words = line.split(" ");
            switch (words[0]) {
                case "use" -> imports.put(words[1].substring(words[1].lastIndexOf('.') + 1), words[1]);
                case "parent" -> parents.put(words[1], name(words[2]));
                case "in", "class", "abstract", "interface" -> {
                    Kind kind = words[0].equals("in") ? Kind.EXISTING : Kind.valueOf(words[0].toUpperCase(Locale.ROOT));
                    List<String> others = new ArrayList<>(Arrays.stream(words).skip(3).filter(word -> !word.equals(IMPLEMENTS))
                            .map(this::name).filter(other -> !version.lacks(other)).toList());
                    if (kind != Kind.EXISTING && words.length > 2 && words[2].equals(IMPLEMENTS)) {
                        others.addFirst(Object.class.getName());
                    }
                    owner = owners.computeIfAbsent(name(words[1]), name -> new Owner(name, kind, others, new ArrayList<>(), new HashMap<>()));
                }
                case "number" -> owner.numbers.put(Integer.valueOf(words[1]), Integer.valueOf(words[2]));
                default -> {
                    Member member = member(line);
                    if (exists(owner, member)) {
                        owner.members.add(member);
                    }
                }
            }
        }
        owners.keySet().removeIf(version::lacks);
    }

    /** The class behind each kind of entity promises the official class of that kind. Plugins link to exactly this type. */
    void handles(String className, Set<String> descriptors) {
        Owner owner = owners.computeIfAbsent(className,
                name -> new Owner(name, Kind.EXISTING, List.of(), new ArrayList<>(), new HashMap<>()));
        for (String descriptor : descriptors) {
            MethodTypeDesc method = MethodTypeDesc.ofDescriptor(descriptor);
            if (owner.members.stream().noneMatch(member -> member.name.equals(GET_HANDLE) && method.equals(member.method))) {
                owner.members.add(new Member(false, method.returnType(), GET_HANDLE, method,
                        ClassDesc.of(Handles.class.getName()), "entity", null, null, false, false));
            }
        }
    }

    /** Plugins make subclasses for their own entities and give them the official one. */
    void views(String className, Set<String> descriptors) {
        Owner owner = owners.computeIfAbsent(className,
                name -> new Owner(name, Kind.EXISTING, List.of(), new ArrayList<>(), new HashMap<>()));
        for (String descriptor : descriptors) {
            MethodTypeDesc method = MethodTypeDesc.ofDescriptor(descriptor);
            if (owner.members.stream().noneMatch(member -> method.equals(member.method))) {
                owner.members.add(new Member(false, method.returnType(), ConstantDescs.INIT_NAME, method,
                        ClassDesc.of(Newcomers.class.getName()), "view", null, null, false, false));
            }
        }
    }

    private boolean exists(Owner owner, Member member) {
        return !version.lacks(owner.name, member.name) && types(member).stream().noneMatch(version::lacks);
    }

    /** All types that a member names. */
    private static List<String> types(Member member) {
        List<ClassDesc> types = new ArrayList<>(List.of(member.type));
        if (member.method != null) {
            types.addAll(member.method.parameterList());
            if (member.passed != null) {
                types.addAll(member.passed.values());
            }
        }
        return types.stream().map(Grafts::element).filter(type -> !type.isPrimitive()).map(Grafts::nameOf).toList();
    }

    private static ClassDesc element(ClassDesc type) {
        ClassDesc element = type;
        while (element.isArray()) {
            element = element.componentType();
        }
        return element;
    }

    private static String nameOf(ClassDesc type) {
        return type.packageName() + '.' + type.displayName();
    }

    private Member member(String line) {
        Matcher parts = MEMBER.matcher(line);
        if (!parts.matches()) {
            throw new IllegalStateException(TABLE + " has a wrong line: " + line);
        }
        ClassDesc type = type(parts.group("type"));
        String parameters = parts.group("parameters");
        MethodTypeDesc method = parameters == null ? null : MethodTypeDesc.of(type,
                parameters.isEmpty() ? List.of() : Arrays.stream(parameters.split(", ")).map(this::type).toList());
        String helper = parts.group("helper");
        String passed = parts.group("passed");
        return new Member(parts.group("static") != null, type, parts.group("name"), method,
                helper == null ? null : ClassDesc.of(Grafts.class.getPackageName() + "." + helper), parts.group("method"),
                passed == null ? null : arguments(method, passed),
                parts.group("initial"), parts.group("kept") != null, parts.group("inherited") != null);
    }

    /** Constructor arguments may be passed under a wider declared type, e.g. a read-only interface. */
    private Map<Integer, ClassDesc> arguments(MethodTypeDesc method, String list) {
        Map<Integer, ClassDesc> arguments = new HashMap<>();
        for (String argument : list.split(", ")) {
            String[] parts = argument.split(" as ", 2);
            int index = Integer.parseInt(parts[0]);
            ClassDesc actual = method.parameterType(index);
            arguments.put(index, parts.length == 1 ? actual : type(parts[1]));
        }
        return arguments;
    }

    private String name(String type) {
        return version.type(imports.getOrDefault(type, type));
    }

    private ClassDesc type(String name) {
        if (name.endsWith("[]")) {
            return type(name.substring(0, name.length() - 2)).arrayType();
        }
        String here = name(name);
        ClassDesc primitive = PRIMITIVES.get(here);
        return primitive == null ? ClassDesc.of(here) : primitive;
    }

    /** Whether the class exists already and has to be changed. */
    boolean concerns(String className) {
        Owner owner = owners.get(className);
        return owner != null && owner.kind == Kind.EXISTING || parents.containsKey(className);
    }

    Stream<String> changedClasses() {
        return owners.values().stream().filter(owner -> owner.kind == Kind.EXISTING).map(Owner::name);
    }

    /** Every type that a line names. */
    Stream<String> namedTypes() {
        return owners.values().stream().flatMap(owner -> Stream.concat(Stream.of(owner.name),
                owner.members.stream().flatMap(member -> types(member).stream())));
    }

    /** The classes that exist nowhere else. */
    List<String> newClasses() {
        return owners.entrySet().stream().filter(owner -> owner.getValue().kind != Kind.EXISTING)
                .map(Map.Entry::getKey).toList();
    }

    byte[] generate(String className) {
        Owner owner = owners.get(className);
        ClassDesc self = ClassDesc.of(className);
        return ClassFile.of().build(self, type -> {
            if (owner.kind == Kind.INTERFACE) {
                type.withFlags(ClassFile.ACC_PUBLIC | ClassFile.ACC_INTERFACE | ClassFile.ACC_ABSTRACT);
            } else {
                ClassDesc parent = owner.others.isEmpty()
                        ? ConstantDescs.CD_Object : ClassDesc.of(owner.others.getFirst());
                int flags = ClassFile.ACC_PUBLIC | ClassFile.ACC_SUPER;
                type.withFlags(owner.kind == Kind.ABSTRACT ? flags | ClassFile.ACC_ABSTRACT : flags).withSuperclass(parent)
                        .withInterfaceSymbols(owner.others.stream().skip(1).map(ClassDesc::of).toList());
                type.withMethodBody(ConstantDescs.INIT_NAME, ConstantDescs.MTD_void, ClassFile.ACC_PUBLIC, code ->
                        code.aload(0).invokespecial(parent, ConstantDescs.INIT_NAME, ConstantDescs.MTD_void).return_());
            }
            ClassDesc parent = owner.others.isEmpty() ? ConstantDescs.CD_Object : ClassDesc.of(owner.others.getFirst());
            owner.members.forEach(member -> add(type, self, parent, member));
            owner.members.stream().filter(member -> NEW.equals(member.initial)).forEach(member -> type.withMethodBody(
                    ConstantDescs.CLASS_INIT_NAME, ConstantDescs.MTD_void, ClassFile.ACC_STATIC, code -> code.new_(self).dup()
                            .invokespecial(self, ConstantDescs.INIT_NAME, ConstantDescs.MTD_void)
                            .putstatic(self, member.name, member.type).return_()));
        });
    }

    /** Adds the members to a class file. They take the place of those that have the same name and type. */
    byte[] graft(String className, byte[] classFile) {
        String parent = parents.get(className);
        byte[] result = parent == null ? classFile : reparent(classFile, ClassDesc.of(parent));
        Owner owner = owners.get(className);
        return owner == null ? result : graft(className, owner, result);
    }

    /** The present superclass becomes the one of the new parent. Only constructors name it in a way that matters. */
    private static byte[] reparent(byte[] classFile, ClassDesc parent) {
        ClassFile files = ClassFile.of(ClassFile.ClassHierarchyResolverOption.of(
                ClassHierarchyResolver.ofResourceParsing(Grafts.class.getClassLoader())));
        ClassModel model = files.parse(classFile);
        ClassDesc former = model.superclass().orElseThrow().asSymbol();
        ClassTransform constructors = ClassTransform.transformingMethodBodies(
                method -> method.methodName().equalsString(ConstantDescs.INIT_NAME), (code, element) -> {
            if (element instanceof InvokeInstruction call && call.name().equalsString(ConstantDescs.INIT_NAME)
                    && call.opcode() == Opcode.INVOKESPECIAL && call.owner().asSymbol().equals(former)) {
                code.invokespecial(parent, ConstantDescs.INIT_NAME, call.typeSymbol());
            } else {
                code.with(element);
            }
        });
        return files.transformClass(model, constructors.andThen(ClassTransform.endHandler(type -> type.withSuperclass(parent))));
    }

    private byte[] graft(String className, Owner owner, byte[] classFile) {
        ClassDesc self = ClassDesc.of(className);
        ClassTransform replace = (type, element) -> {
            List<Member> replacing = owner.members.stream()
                    .filter(member -> isSame(element, member) || isStandIn(className, element, member)).toList();
            if (replacing.isEmpty()) {
                type.with(element);
            } else if (replacing.getFirst().isKept && element instanceof MethodModel method) {
                keep(type, method);
            }
        };
        ClassTransform renumber = ClassTransform.transformingMethodBodies((code, element) -> {
            if (element instanceof ConstantInstruction constant && owner.numbers.get(constant.constantValue()) instanceof Integer number) {
                code.loadConstant(number);
            } else {
                code.with(element);
            }
        });
        ClassFile files = ClassFile.of();
        ClassModel model = files.parse(classFile);
        ClassTransform change = owner.numbers.isEmpty() ? replace : replace.andThen(renumber);
        // A plugin may expect an instance method where the official class has a private static one.
        // The class's own static calls still need the original method.
        List<Member> moved = owner.members.stream().filter(member -> member.isKept && !member.isStatic
                && model.methods().stream().anyMatch(method -> method.flags().has(AccessFlag.STATIC) && isSame(method, member))).toList();
        if (!moved.isEmpty()) {
            change = change.andThen(ClassTransform.transformingMethodBodies((code, element) -> {
                if (element instanceof InvokeInstruction call && call.opcode() == Opcode.INVOKESTATIC
                        && call.owner().asSymbol().equals(self) && moved.stream().anyMatch(member ->
                                call.name().equalsString(member.name) && call.typeSymbol().equals(member.method))) {
                    code.invokestatic(self, REPLACED + call.name().stringValue(), call.typeSymbol());
                } else {
                    code.with(element);
                }
            }));
        }
        List<Member> set = owner.members.stream().filter(member -> member.initial != null).toList();
        if (!set.isEmpty()) {
            ClassDesc parent = model.superclass().orElseThrow().asSymbol();
            change = change.andThen(ClassTransform.transformingMethodBodies(
                    method -> method.methodName().equalsString(ConstantDescs.INIT_NAME), (code, element) -> {
                code.with(element);
                if (element instanceof InvokeInstruction call && call.name().equalsString(ConstantDescs.INIT_NAME)
                        && call.owner().asSymbol().equals(parent)) {
                    set.forEach(field -> code.aload(0).loadConstant(number(field.initial)).putfield(self, field.name, field.type));
                }
            }));
        }
        return files.transformClass(model, change.andThen(ClassTransform.endHandler(type -> {
            if (!owner.others.isEmpty()) {
                List<ClassDesc> interfaces = new ArrayList<>(model.interfaces().stream().map(ClassEntry::asSymbol).toList());
                owner.others.stream().map(ClassDesc::of).forEach(interfaces::add);
                type.withInterfaceSymbols(interfaces);
            }
            if (owner.members.stream().anyMatch(member -> member.name.equals(ConstantDescs.INIT_NAME))) {
                type.withFlags(model.flags().flagsMask() & ~ClassFile.ACC_FINAL);
            }
            owner.members.forEach(member -> add(type, self, model.superclass().orElseThrow().asSymbol(), member));
        })));
    }

    private static int number(String initial) {
        return initial.equals("true") ? 1 : Integer.parseInt(initial);
    }

    private static boolean isSame(ClassElement element, Member member) {
        return switch (element) {
            case MethodModel method -> member.method != null && method.methodName().equalsString(member.name)
                    && method.methodTypeSymbol().equals(member.method);
            case FieldModel field -> member.method == null && field.fieldName().equalsString(member.name)
                    && field.fieldTypeSymbol().equals(member.type);
            default -> false;
        };
    }

    /** Without the official classes some methods of the server can only say that they give an Object. */
    private static boolean isStandIn(String className, ClassElement element, Member member) {
        return element instanceof MethodModel method && member.method != null && !member.isKept
                && className.startsWith("org.bukkit.craftbukkit.") && method.methodName().equalsString(member.name)
                && method.methodTypeSymbol().returnType().equals(ConstantDescs.CD_Object)
                && method.methodTypeSymbol().parameterList().equals(member.method.parameterList())
                && !method.flags().has(AccessFlag.BRIDGE);
    }

    private static void keep(ClassBuilder type, MethodModel method) {
        type.withMethod(REPLACED + method.methodName().stringValue(), method.methodTypeSymbol(), method.flags().flagsMask(),
                copy -> method.forEach(copy));
    }

    private void add(ClassBuilder type, ClassDesc self, ClassDesc parent, Member member) {
        if (member.inherited) {
            return; // Drop the declaration here. The interface supplies this descriptor.
        }
        int flags = ClassFile.ACC_PUBLIC | (member.isStatic ? ClassFile.ACC_STATIC : 0);
        if (member.method == null) {
            type.withField(member.name, member.type, flags);
        } else if (member.passed != null) {
            type.withMethodBody(member.name, member.method, flags, code -> delegate(code, self, member));
        } else if (member.helper == null) {
            type.withMethod(member.name, member.method, flags | ClassFile.ACC_ABSTRACT, method -> {});
        } else if (member.name.equals(ConstantDescs.INIT_NAME)) {
            type.withMethodBody(member.name, member.method, flags, code -> construct(code, parent, member));
        } else {
            type.withMethodBody(member.name, member.method, flags, code -> {
                if (!member.isStatic) {
                    code.aload(0);
                }
                load(code, member.method, member.isStatic ? 0 : 1);
                MethodTypeDesc helper = helperType(member);
                code.invokestatic(member.helper, member.target, helper);
                finish(code, helper.returnType(), member.type);
            });
        }
    }

    /** The superclass has a constructor without arguments. The helper fills in the fields. */
    private void construct(CodeBuilder code, ClassDesc parent, Member member) {
        code.aload(0).invokespecial(parent, ConstantDescs.INIT_NAME, ConstantDescs.MTD_void).aload(0);
        load(code, member.method, 1);
        code.invokestatic(member.helper, member.target, helperType(member)).return_();
    }

    /** The class file is read, because loading the class could need the one that is being changed. */
    private static List<Helper> publicMethods(ClassDesc helper) {
        String file = helper.displayName() + ".class";
        try (InputStream in = Grafts.class.getResourceAsStream(file)) {
            if (in == null) {
                throw new IllegalStateException(TABLE + " names the missing class " + helper.displayName());
            }
            return ClassFile.of().parse(in.readAllBytes()).methods().stream()
                    .filter(method -> method.flags().has(AccessFlag.PUBLIC) && method.flags().has(AccessFlag.STATIC))
                    .map(method -> new Helper(method.methodName().stringValue(), method.methodTypeSymbol())).toList();
        } catch (IOException e) {
            throw new UncheckedIOException("reading " + file, e);
        }
    }

    /** The helper takes the object first, unless the member is static, and may return a more precise type. */
    private MethodTypeDesc helperType(Member member) {
        MethodTypeDesc wanted = erased(member.method);
        List<ClassDesc> parameters = member.isStatic
                ? wanted.parameterList() : wanted.insertParameterTypes(0, ConstantDescs.CD_Object).parameterList();
        for (Helper helper : helpers.computeIfAbsent(member.helper, Grafts::publicMethods)) {
            if (helper.name.equals(member.target) && helper.type.parameterList().equals(parameters)) {
                return helper.type;
            }
        }
        throw new IllegalStateException("no public method " + member.helper.displayName() + '.' + member.target
                + " takes " + parameters.stream().map(ClassDesc::displayName).toList());
    }

    /** Fails when a line names a method that does not exist here. */
    void check() {
        owners.values().stream().flatMap(owner -> owner.members.stream())
                .filter(member -> member.helper != null).forEach(this::helperType);
    }

    /** Calls the constructor that takes only some of the arguments. */
    private static void delegate(CodeBuilder code, ClassDesc self, Member member) {
        code.aload(0);
        int slot = 1;
        List<ClassDesc> passed = new ArrayList<>();
        for (int i = 0; i < member.method.parameterCount(); i++) {
            TypeKind kind = TypeKind.from(member.method.parameterType(i));
            ClassDesc parameter = member.passed.get(i);
            if (parameter != null) {
                code.loadLocal(kind, slot);
                passed.add(parameter);
            }
            slot += kind.slotSize();
        }
        code.invokespecial(self, ConstantDescs.INIT_NAME, MethodTypeDesc.of(ConstantDescs.CD_void, passed)).return_();
    }

    private static void load(CodeBuilder code, MethodTypeDesc method, int first) {
        int slot = first;
        for (ClassDesc parameter : method.parameterList()) {
            TypeKind kind = TypeKind.from(parameter);
            code.loadLocal(kind, slot);
            slot += kind.slotSize();
        }
    }

    private static void finish(CodeBuilder code, ClassDesc from, ClassDesc to) {
        if (to.equals(ConstantDescs.CD_void) && !from.equals(to)) {
            code.pop();
        } else if (!from.equals(to)) {
            code.checkcast(to);
        }
        code.return_(TypeKind.from(to));
    }

    private static MethodTypeDesc erased(MethodTypeDesc method) {
        return MethodTypeDesc.of(erased(method.returnType()), method.parameterList().stream().map(Grafts::erased).toList());
    }

    private static ClassDesc erased(ClassDesc type) {
        ClassDesc element = element(type);
        if (element.isPrimitive()) {
            return type;
        }
        String name = element.packageName() + ".";
        return OFFICIAL.stream().anyMatch(name::startsWith) ? ConstantDescs.CD_Object : type;
    }
}
