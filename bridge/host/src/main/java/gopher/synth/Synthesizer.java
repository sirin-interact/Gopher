package gopher.synth;

import static java.lang.constant.ConstantDescs.CD_Object;
import static java.lang.constant.ConstantDescs.CD_void;

import gopher.boot.launch.ApiLoader;
import java.lang.classfile.ClassBuilder;
import java.lang.classfile.ClassFile;
import java.lang.classfile.CodeBuilder;
import java.lang.classfile.TypeKind;
import java.lang.constant.ClassDesc;
import java.lang.constant.ConstantDescs;
import java.lang.constant.MethodTypeDesc;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.Consumer;
import java.util.function.Supplier;

/** Generates concrete classes for abstract bridge classes and bare API types, whatever methods this API version has. */
public final class Synthesizer {
    private static final String IMPLEMENTATIONS = "gopher.impl.";
    private static final String OBJECT = "java/lang/Object";
    private static final String HOST_OBJECT = internal(HostObject.class.getName());
    private static final String STATE = "gopher$state";
    private static final MethodTypeDesc GET_STATE = MethodTypeDesc.of(CD_Object);
    private static final MethodTypeDesc SET_STATE = MethodTypeDesc.of(CD_void, CD_Object);
    private static final int PUBLIC_CLASS = ClassFile.ACC_PUBLIC | ClassFile.ACC_SUPER;
    private static final int BRIDGE_METHOD = ClassFile.ACC_PUBLIC | ClassFile.ACC_BRIDGE | ClassFile.ACC_SYNTHETIC;

    private final ApiLoader loader;
    private final ClassIndex index;
    private final ClassFile writer = ClassFile.of(ClassFile.StackMapsOption.DROP_STACK_MAPS);
    private final Map<String, List<MethodInfo>> traitMethods = new ConcurrentHashMap<>();
    private final Map<String, Class<?>> implementations = new ConcurrentHashMap<>();
    private final Map<String, Class<?>> registered = new ConcurrentHashMap<>();
    private final Map<Class<?>, Supplier<Object>> factories = new ConcurrentHashMap<>();
    private final AtomicInteger sequence = new AtomicInteger();

    public Synthesizer(ApiLoader loader) {
        this.loader = loader;
        this.index = new ClassIndex(loader::classFile);
    }

    public ClassIndex index() {
        return index;
    }

    public boolean exists(String className) {
        return index.find(internal(className)) != null;
    }

    /** Makes the class available to the API loader. It is generated when somebody first asks for it. */
    public String register(ClassSpec spec) {
        loader.generate(spec.name(), () -> generate(spec));
        return spec.name();
    }

    /**
     * An implementation of one API type. The class is loaded but not initialised, because initialising it runs the
     * initialiser of the API type, which may come straight back here.
     */
    public Class<?> implementationOf(String apiType, String... traits) {
        return implementation(apiType + Arrays.toString(traits), () -> {
            ClassSpec spec = ClassSpec.named(freshName(apiType)).traits(traits);
            return index.get(internal(apiType)).isInterface() ? spec.implementing(apiType) : spec.extending(apiType);
        });
    }

    /** One bridge class that serves a family of API types, such as every kind of block data. */
    public Class<?> familyMember(String apiType, String base, String genericBody, String... traits) {
        String key = apiType + '<' + base + '<' + genericBody + Arrays.toString(traits);
        return implementation(key, () -> ClassSpec.named(freshName(apiType))
                .extending(base).implementing(apiType).genericBody(genericBody).traits(traits));
    }

    private Class<?> implementation(String key, Supplier<ClassSpec> spec) {
        Class<?> known = implementations.get(key);
        if (known != null) {
            return known;
        }
        Class<?> fresh = load(register(spec.get()));
        Class<?> earlier = implementations.putIfAbsent(key, fresh);
        return earlier == null ? fresh : earlier;
    }

    private String freshName(String apiType) {
        String simpleName = apiType.substring(apiType.lastIndexOf('.') + 1).replace('$', '_');
        return IMPLEMENTATIONS + simpleName + '_' + sequence.incrementAndGet();
    }

    public Class<?> load(String className) {
        try {
            return Class.forName(className, false, loader);
        } catch (ClassNotFoundException e) {
            throw new IllegalStateException(className, e);
        }
    }

    public static void initialise(Class<?> type) {
        try {
            Class.forName(type.getName(), true, type.getClassLoader());
        } catch (ClassNotFoundException e) {
            throw new IllegalStateException(type.getName(), e);
        }
    }

    public <T> T create(String apiType, Object state, String... traits) {
        return instantiate(implementationOf(apiType, traits), state);
    }

    /** An instance of a class that was registered under its own name. */
    public <T> T create(String className) {
        Class<?> known = registered.get(className);
        if (known == null) {
            registered.put(className, known = load(className));
        }
        return instantiate(known, null);
    }

    @SuppressWarnings("unchecked")
    public <T> T instantiate(Class<?> implementation, Object state) {
        Supplier<Object> factory = factories.get(implementation);
        if (factory == null) {
            factories.put(implementation, factory = factory(implementation));
        }
        Object instance = factory.get();
        ((HostObject) instance).gopher$state(state);
        return (T) instance;
    }

    /** A fast constructor for classes with many instances. */
    public <T> Supplier<T> factory(Class<?> implementation) {
        MethodHandle constructor;
        try {
            constructor = MethodHandles.publicLookup()
                    .findConstructor(implementation, MethodType.methodType(void.class))
                    .asType(MethodType.methodType(Object.class));
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(implementation.getName() + " has no usable constructor", e);
        }
        return () -> construct(constructor);
    }

    @SuppressWarnings("unchecked")
    private static <T> T construct(MethodHandle constructor) {
        try {
            return (T) (Object) constructor.invokeExact();
        } catch (RuntimeException | Error e) {
            throw e;
        } catch (Throwable e) {
            throw new IllegalStateException(e);
        }
    }

    byte[] generate(ClassSpec spec) {
        return new Generation(spec).write();
    }

    private List<MethodInfo> traitMethodsOf(String traitClass) {
        return traitMethods.computeIfAbsent(traitClass, name -> {
            ClassInfo info = index.get(internal(name));
            if ((info.flags() & ClassFile.ACC_PUBLIC) == 0) {
                throw new IllegalArgumentException("trait class " + name + " must be public");
            }
            return info.methods().values().stream()
                    .filter(method -> method.isStatic() && method.isPublic())
                    .toList();
        });
    }

    static String internal(String binaryName) {
        return binaryName.replace('.', '/');
    }

    private static MethodTypeDesc withoutReceiver(MethodInfo trait) {
        return MethodTypeDesc.ofDescriptor(trait.descriptor()).dropParameterTypes(0, 1);
    }

    private final class Generation {
        private final ClassSpec spec;
        private final ClassDesc self;
        private final ClassDesc superClass;
        private final List<ClassInfo> superClasses = new ArrayList<>();
        private final Map<String, ClassInfo> superInterfaces = new LinkedHashMap<>();
        private final List<MethodInfo> traits = new ArrayList<>();
        private final List<MethodInfo> fallbacks = new ArrayList<>();
        private final Map<String, List<MethodInfo>> handWritten = new HashMap<>();
        private final Set<String> written = new HashSet<>();

        Generation(ClassSpec spec) {
            this.spec = spec;
            spec.interfaces().forEach(this::requireOpen);
            requireOpen(spec.superName());
            self = ClassDesc.of(spec.name());
            superClass = ClassDesc.of(spec.superName());
            collectSupertypes(internal(spec.superName()));
            spec.interfaces().forEach(name -> collectSupertypes(internal(name)));
            spec.traits().forEach(name -> traits.addAll(traitMethodsOf(name)));
            spec.fallbacks().forEach(name -> fallbacks.addAll(traitMethodsOf(name)));
            for (ClassInfo type : superClasses) {
                if (type.name().equals(OBJECT)) {
                    continue;
                }
                for (MethodInfo method : type.methods().values()) {
                    if (!method.isAbstract() && !method.isStatic()) {
                        handWritten.computeIfAbsent(method.name(), ignored -> new ArrayList<>()).add(method);
                    }
                }
            }
        }

        private void requireOpen(String supertype) {
            if (index.get(internal(supertype)).sealed()) {
                throw new IllegalArgumentException(supertype + " is sealed and cannot be implemented by the host");
            }
        }

        private void collectSupertypes(String name) {
            ClassInfo info = index.find(name);
            if (info == null) {
                return;
            }
            if (info.isInterface()) {
                if (superInterfaces.putIfAbsent(name, info) != null) {
                    return;
                }
            } else {
                superClasses.add(info);
                if (info.superName() != null) {
                    collectSupertypes(info.superName());
                }
            }
            info.interfaces().forEach(this::collectSupertypes);
        }

        byte[] write() {
            boolean needsState = !superInterfaces.containsKey(HOST_OBJECT);
            List<ClassDesc> interfaces = new ArrayList<>(spec.interfaces().stream().map(ClassDesc::of).toList());
            if (needsState) {
                interfaces.add(ClassDesc.ofInternalName(HOST_OBJECT));
            }
            return writer.build(self, type -> {
                type.withVersion(ClassFile.JAVA_21_VERSION, 0)
                        .withFlags(spec.isOpen() ? PUBLIC_CLASS : PUBLIC_CLASS | ClassFile.ACC_FINAL)
                        .withSuperclass(superClass)
                        .withInterfaceSymbols(interfaces);
                if (needsState) {
                    writeState(type);
                }
                writeConstructors(type);
                spec.fields().forEach((name, fieldType) -> writeField(type, name, "boolean".equals(fieldType) ? ConstantDescs.CD_boolean : ClassDesc.of(fieldType)));
                if (!spec.constants().isEmpty()) {
                    writeConstants(type);
                }
                List<MethodInfo> missing = missingMethods();
                writeOverridingTraits(type, missing);
                missing.forEach(method -> writeMissing(type, method));
            });
        }

        private void writeState(ClassBuilder type) {
            type.withField(STATE, CD_Object, ClassFile.ACC_PRIVATE);
            method(type, STATE, GET_STATE, ClassFile.ACC_PUBLIC,
                    code -> code.aload(0).getfield(self, STATE, CD_Object).areturn());
            method(type, STATE, SET_STATE, ClassFile.ACC_PUBLIC,
                    code -> code.aload(0).aload(1).putfield(self, STATE, CD_Object).return_());
        }

        private void writeConstructors(ClassBuilder type) {
            for (String descriptor : superClasses.getFirst().constructors()) {
                MethodTypeDesc constructor = MethodTypeDesc.ofDescriptor(descriptor);
                type.withMethodBody(ConstantDescs.INIT_NAME, constructor, ClassFile.ACC_PUBLIC,
                        code -> Emitter.callSuperConstructor(code, superClass, constructor));
            }
        }

        private void writeField(ClassBuilder type, String name, ClassDesc fieldType) {
            String accessor = "field$" + name;
            type.withField(name, fieldType, ClassFile.ACC_PRIVATE);
            method(type, accessor, MethodTypeDesc.of(fieldType), ClassFile.ACC_PUBLIC,
                    code -> code.aload(0).getfield(self, name, fieldType).return_(TypeKind.from(fieldType)));
            method(type, accessor, MethodTypeDesc.of(CD_void, fieldType), ClassFile.ACC_PUBLIC,
                    code -> code.aload(0).loadLocal(TypeKind.from(fieldType), 1).putfield(self, name, fieldType).return_());
        }

        private void writeConstants(ClassBuilder type) {
            spec.constants().forEach((name, constant) ->
                    type.withField(name, ClassDesc.of(constant.typeName()), ClassFile.ACC_STATIC | ClassFile.ACC_FINAL));
            type.withMethodBody(ConstantDescs.CLASS_INIT_NAME, ConstantDescs.MTD_void, ClassFile.ACC_STATIC, code -> {
                spec.constants().forEach((name, constant) -> {
                    ClassDesc fieldType = ClassDesc.of(constant.typeName());
                    code.invokestatic(ClassDesc.of(constant.sourceClass()), constant.sourceMethod(), MethodTypeDesc.of(fieldType))
                            .putstatic(self, name, fieldType);
                });
                code.return_();
            });
        }

        /** Traits may also replace concrete methods: those of Object and the defaults of API interfaces. */
        private void writeOverridingTraits(ClassBuilder type, List<MethodInfo> missing) {
            for (MethodInfo trait : traits) {
                MethodTypeDesc target = withoutReceiver(trait);
                String parameters = MethodInfo.parameters(target.descriptorString());
                boolean covered = missing.stream()
                        .anyMatch(method -> method.name().equals(trait.name()) && method.parameters().equals(parameters));
                if (!covered && isOverridable(trait.name() + target.descriptorString())) {
                    method(type, trait.name(), target, ClassFile.ACC_PUBLIC,
                            code -> Emitter.callTrait(code, trait, target));
                }
            }
        }

        private boolean isOverridable(String signature) {
            for (ClassInfo info : superClasses) {
                MethodInfo method = info.methods().get(signature);
                if (method != null) {
                    return !method.isFinal();
                }
            }
            return superInterfaces.values().stream().anyMatch(info -> info.methods().containsKey(signature));
        }

        private void writeMissing(ClassBuilder type, MethodInfo method) {
            MethodTypeDesc descriptor = MethodTypeDesc.ofDescriptor(method.descriptor());
            MethodInfo wanted = traitFor(method, traits);
            MethodInfo bridged = wanted == null ? bridgeTarget(method) : null;
            MethodInfo trait = wanted == null && bridged == null ? traitFor(method, fallbacks) : wanted;
            method(type, method.name(), descriptor, bridged == null ? ClassFile.ACC_PUBLIC : BRIDGE_METHOD, code -> {
                if (trait != null) {
                    Emitter.callTrait(code, trait, descriptor);
                } else if (bridged != null) {
                    Emitter.callBridged(code, self, bridged, descriptor);
                } else if (spec.genericBody() != null) {
                    Emitter.generic(code, self, method, descriptor, ClassDesc.of(spec.genericBody()));
                } else {
                    Emitter.missing(code, self, method, descriptor);
                }
            });
        }

        private void method(ClassBuilder type, String name, MethodTypeDesc descriptor, int flags,
                Consumer<CodeBuilder> body) {
            if (written.add(name + descriptor.descriptorString())) {
                type.withMethodBody(name, descriptor, flags, body);
            }
        }

        private static MethodInfo traitFor(MethodInfo method, List<MethodInfo> traits) {
            for (MethodInfo trait : traits) {
                if (trait.name().equals(method.name())
                        && withoutReceiver(trait).descriptorString().startsWith(method.parameters())) {
                    return trait;
                }
            }
            return null;
        }

        /**
         * A hand-written method of the same name whose erased signature differs in this API version. Equal parameters
         * win, otherwise the only candidate of the same arity whose parameters can be cast.
         */
        private MethodInfo bridgeTarget(MethodInfo method) {
            List<MethodInfo> candidates = handWritten.getOrDefault(method.name(), List.of());
            for (MethodInfo candidate : candidates) {
                if (candidate.parameters().equals(method.parameters())) {
                    return candidate;
                }
            }
            MethodInfo match = null;
            for (MethodInfo candidate : candidates) {
                if (!acceptsParameters(candidate, method)) {
                    continue;
                }
                if (match != null) {
                    return null;
                }
                match = candidate;
            }
            return match;
        }

        private boolean acceptsParameters(MethodInfo candidate, MethodInfo method) {
            List<ClassDesc> have = MethodTypeDesc.ofDescriptor(candidate.descriptor()).parameterList();
            List<ClassDesc> want = MethodTypeDesc.ofDescriptor(method.descriptor()).parameterList();
            if (have.size() != want.size() || have.isEmpty()) {
                return false;
            }
            for (int i = 0; i < have.size(); i++) {
                if (!have.get(i).equals(want.get(i)) && !isCastable(have.get(i), want.get(i))) {
                    return false;
                }
            }
            return true;
        }

        private boolean isCastable(ClassDesc one, ClassDesc other) {
            if (!one.isClassOrInterface() || !other.isClassOrInterface()) {
                return false;
            }
            String first = nameOf(one);
            String second = nameOf(other);
            return index.isSubtype(first, second) || index.isSubtype(second, first);
        }

        private static String nameOf(ClassDesc type) {
            String descriptor = type.descriptorString();
            return descriptor.substring(1, descriptor.length() - 1);
        }

        /** The abstract methods left over after the selection rules of the JVM. */
        private List<MethodInfo> missingMethods() {
            Map<String, MethodInfo> missing = new LinkedHashMap<>();
            Set<String> concrete = new HashSet<>();
            for (ClassInfo type : superClasses) {
                for (MethodInfo method : type.methods().values()) {
                    String signature = method.signature();
                    if (method.isStatic() || concrete.contains(signature) || missing.containsKey(signature)) {
                        continue;
                    }
                    if (method.isAbstract()) {
                        missing.put(signature, method);
                    } else {
                        concrete.add(signature);
                    }
                }
            }
            Map<String, List<MethodInfo>> declared = new LinkedHashMap<>();
            for (ClassInfo type : superInterfaces.values()) {
                for (MethodInfo method : type.methods().values()) {
                    if (!method.isStatic() && !concrete.contains(method.signature())) {
                        declared.computeIfAbsent(method.signature(), ignored -> new ArrayList<>(2)).add(method);
                    }
                }
            }
            declared.forEach((signature, methods) -> {
                List<MethodInfo> mostSpecific = methods.stream()
                        .filter(method -> methods.stream().noneMatch(other -> overrides(other, method)))
                        .toList();
                long defaults = mostSpecific.stream().filter(method -> !method.isAbstract()).count();
                if (defaults != 1 || missing.containsKey(signature)) {
                    missing.putIfAbsent(signature, mostSpecific.stream()
                            .filter(MethodInfo::nullable).findFirst().orElse(mostSpecific.getFirst()));
                }
            });
            return List.copyOf(missing.values());
        }

        private boolean overrides(MethodInfo other, MethodInfo method) {
            return !other.owner().equals(method.owner()) && index.isSubtype(other.owner(), method.owner());
        }
    }
}
