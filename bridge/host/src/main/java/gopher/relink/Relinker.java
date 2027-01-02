package gopher.relink;

import static java.lang.constant.ConstantDescs.CD_Class;
import static java.lang.constant.ConstantDescs.CD_Object;
import static java.lang.constant.ConstantDescs.CD_String;
import static java.lang.constant.ConstantDescs.CD_void;

import gopher.command.GameArguments;
import gopher.live.WholeServer;
import gopher.nms.Differences;
import gopher.synth.ClassIndex;
import gopher.synth.ClassInfo;
import gopher.synth.Convert;
import gopher.synth.MethodInfo;
import java.io.IOException;
import java.io.InputStream;
import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassHierarchyResolver;
import java.lang.classfile.ClassHierarchyResolver.ClassHierarchyInfo;
import java.lang.classfile.ClassModel;
import java.lang.classfile.ClassTransform;
import java.lang.classfile.CodeBuilder;
import java.lang.classfile.CodeElement;
import java.lang.classfile.MethodModel;
import java.lang.classfile.MethodTransform;
import java.lang.classfile.Opcode;
import java.lang.classfile.Superclass;
import java.lang.classfile.TypeKind;
import java.lang.classfile.constantpool.ClassEntry;
import java.lang.classfile.constantpool.FieldRefEntry;
import java.lang.classfile.constantpool.InterfaceMethodRefEntry;
import java.lang.classfile.constantpool.MemberRefEntry;
import java.lang.classfile.constantpool.PoolEntry;
import java.lang.classfile.constantpool.Utf8Entry;
import java.lang.classfile.instruction.FieldInstruction;
import java.lang.classfile.instruction.InvokeDynamicInstruction;
import java.lang.classfile.instruction.InvokeInstruction;
import java.lang.classfile.instruction.NewObjectInstruction;
import java.lang.constant.ClassDesc;
import java.lang.constant.ConstantDesc;
import java.lang.constant.ConstantDescs;
import java.lang.constant.DirectMethodHandleDesc;
import java.lang.constant.DirectMethodHandleDesc.Kind;
import java.lang.constant.DynamicCallSiteDesc;
import java.lang.constant.MethodHandleDesc;
import java.lang.constant.MethodTypeDesc;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeSet;
import java.util.concurrent.ConcurrentHashMap;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.logging.Level;
import java.util.logging.Logger;
import java.util.regex.Pattern;

/**
 * Links the bytecode of one plugin against the API that is loaded. Moves between class and interface and changed types
 * are read from the class files of that API, only renamed and removed members need tables.
 */
public final class Relinker {
    private static final String CLASS_SUFFIX = ".class";
    private static final String VERSIONED = "META-INF/";
    private static final String INIT = "<init>";
    /** Where a class file says for which Java it is. */
    private static final int VERSION = 7;
    private static final String ENUM = "java/lang/Enum";
    private static final String ENUM_MAP = "java/util/EnumMap";
    private static final String ENUM_SET = "java/util/EnumSet";
    private static final String MATERIAL = "org/bukkit/Material";
    private static final String ITEM_STACK = "org/bukkit/inventory/ItemStack";
    private static final String COMMAND_MAP = "org/bukkit/command/SimpleCommandMap";
    private static final String CRAFT_STACK = "org/bukkit/craftbukkit/inventory/CraftItemStack";
    private static final String HANDLE = "handle";
    private static final String FIELD = "java/lang/reflect/Field";
    private static final String CONSTANT_LOOKUP = "(Ljava/lang/Class;Ljava/lang/String;)Ljava/lang/Enum;";
    private static final String LOOKUP = "java/lang/invoke/MethodHandles$Lookup";
    private static final List<String> GETTERS = List.of("unreflectGetter", "findGetter");
    private static final String URL_LOADER = "java/net/URLClassLoader";
    private static final ClassDesc MODULE_LOADER = descOf(ModuleLoader.class);
    private static final String MATERIAL_DESCRIPTOR = "L" + MATERIAL + ";";
    private static final String OLD_DATA = "org/bukkit/material/";
    private static final String OLD_COMMAND_MAP = "(Lorg/bukkit/Server;)V";
    private static final String OFFICIAL = "net/minecraft/";
    private static final String OFFICIAL_SERVER = "net/minecraft/server/MinecraftServer";
    private static final Pattern OTHER_VERSION = Pattern.compile("(?:net/minecraft/server|org/bukkit/craftbukkit)/v\\d+_");
    private static final String CLOUD_ARGUMENTS = "/bukkit/internal/MinecraftArgumentTypes";
    private static final String CLOUD_LOOKUP = "getClassByKey";
    /** Classes that are only parents here. Those of plugins extend others in their place, which can do everything. */
    private static final Set<String> VIEWS = Set.of("CraftEntity", "CraftLivingEntity", "CraftMob", "CraftCreature");
    private static final String VIEW_PLACE = "org/bukkit/craftbukkit/entity/";
    private static final ClassDesc CD_ENUM = ClassDesc.ofInternalName(ENUM);
    private static final ClassDesc CD_ENUM_MAP = ClassDesc.ofInternalName(ENUM_MAP);
    private static final ClassDesc CD_MATERIAL = ClassDesc.ofInternalName(MATERIAL);
    private static final MethodTypeDesc MATERIAL_CHANGE = MethodTypeDesc.of(CD_MATERIAL, CD_MATERIAL);
    private static final ClassDesc CD_MAP = ClassDesc.of("java.util.Map");
    private static final ClassDesc CD_HASH_MAP = ClassDesc.of("java.util.HashMap");
    private static final ClassDesc CD_SERVER = ClassDesc.of("org.bukkit.Server");
    private static final ClassDesc CONVERT = descOf(Convert.class);
    private static final ClassDesc REMOVED = descOf(RemovedMembers.class);
    private static final ClassDesc NAMES = descOf(ApiNames.class);
    private static final ClassDesc ARGUMENTS = descOf(GameArguments.class);
    private static final ClassDesc FORMER_ENUMS = descOf(FormerEnums.class);
    private static final ClassDesc FORMER_MAP = descOf(FormerEnumMap.class);
    private static final String FORMER_SET = FormerEnumSet.class.getName().replace('.', '/');
    /** Only used once server internals are there. */
    private static final ClassDesc BRIDGES = ClassDesc.of("gopher.nms.Bridges");
    private static final ClassDesc HANDLES = ClassDesc.of("gopher.nms.Handles");
    private static final ClassDesc NEWCOMERS = ClassDesc.of("gopher.nms.Newcomers");
    private static final ClassDesc CHANNEL_LISTENERS = ClassDesc.of("gopher.nms.ChannelListeners");
    private static final String NETTY_CONTEXT = "io/netty/channel/ChannelHandlerContext";
    private static final String PIPELINE = "()Lio/netty/channel/ChannelPipeline;";
    private static final ClassDesc REFLECTIONS = descOf(Reflections.class);
    private static final ClassDesc MODERN_REFLECTIONS = descOf(Reflections.Modern.class);
    private static final ClassDesc WHOLE_SERVER = descOf(WholeServer.class);
    private static final MethodTypeDesc CONVERSION = MethodTypeDesc.of(CD_Object, CD_Object, CD_Class);

    private final ClassIndex index;
    private final Path jar;
    private final ApiNames names;
    private final Map<String, String> types;
    /** Whether the plugin is from before 1.13 and means the old materials. */
    private final boolean legacy;
    private final boolean hasInternals;
    private final LinkReport report;
    private final Logger logger;
    /** Kept for all classes of the plugin, because each question about one of them opens the jar. */
    private final ClassHierarchyResolver hierarchy = new Hierarchy().cached(ConcurrentHashMap::new);
    /** Null when the plugin has the right names. */
    private Translation translation;
    /** Whether the plugin may have names of Spigot. The first scan finds out whether it has any at all. */
    private boolean foreign;
    /** Whether the names of Spigot are also found by those who look for them while they run. All plugins do on Paper. */
    private final boolean searches;
    /** Whether the plugin says that it uses the names of today. */
    private final boolean modern;
    /** Whether the plugin has names that nobody can translate here. */
    private boolean untranslated;

    private static ClassDesc descOf(Class<?> type) {
        return type.describeConstable().orElseThrow();
    }

    /**
     * Scans the jar. Plugins from before 1.13 have no API version, but others may have forgotten it. Some plugins do not
     * see the internals that are there for others.
     */
    public Relinker(ClassIndex index, Path jar, boolean versionless, boolean seesInternals, Logger logger) {
        this.index = index;
        this.jar = jar;
        this.logger = logger;
        hasInternals = seesInternals && index.find(OFFICIAL_SERVER) != null;
        names = new ApiNames(index);
        types = names.renamedTypes();
        legacy = versionless && !namesNewMaterial();
        searches = hasInternals && SpigotNames.mayExist();
        foreign = hasInternals && isForeign();
        modern = !foreign;
        LinkReport first = scan();
        if (foreign) {
            readNames();
        }
        report = translation == null ? first : scan();
    }

    public LinkReport report() {
        return report;
    }

    private boolean isForeign() {
        try (JarFile file = new JarFile(jar.toFile(), false)) {
            return SpigotNames.concern(file);
        } catch (IOException e) {
            logger.log(Level.FINE, "Cannot read the manifest of " + jar.getFileName(), e);
            return false;
        }
    }

    private void readNames() {
        try (JarFile file = new JarFile(jar.toFile(), false)) {
            translation = Translation.of(file, index);
            untranslated = translation == null;
        } catch (IOException e) {
            logger.log(Level.WARNING, "Cannot translate " + jar.getFileName(), e);
        }
    }

    private byte[] translated(String path, byte[] classFile) {
        if (translation == null) {
            if (untranslated && SpigotNames.areNeeded(classFile)) {
                untranslated = false;
                SpigotNames.missedBy(jar);
            }
            return classFile;
        }
        try {
            return translation.translate(classFile);
        } catch (RuntimeException e) {
            logger.log(Level.WARNING, "Cannot translate " + path + " of " + jar.getFileName() + ", using it as it is", e);
            return classFile;
        }
    }

    public static boolean isView(String type) {
        return type.startsWith(VIEW_PLACE) && VIEWS.contains(type.substring(VIEW_PLACE.length()));
    }

    /** The class that plugins extend in place of one that is only a parent here. */
    public static String wholeView(String type) {
        return type + "$View";
    }

    /** Cloud, which many plugins carry along for their commands, looks for the argument types of the game there. */
    private boolean findsArguments(String type) {
        return type.endsWith(CLOUD_ARGUMENTS) && !hasInternals;
    }

    private static byte[] withOwnArguments(ClassModel model) {
        return ClassFile.of().transformClass(model, (type, element) -> {
            boolean lookup = element instanceof MethodModel method && method.methodName().equalsString(CLOUD_LOOKUP);
            boolean start = element instanceof MethodModel method
                    && method.methodName().equalsString(ConstantDescs.CLASS_INIT_NAME);
            if (!lookup && !start) {
                type.with(element);
                return;
            }
            MethodModel method = (MethodModel) element;
            MethodTypeDesc form = method.methodTypeSymbol();
            type.withMethodBody(method.methodName().stringValue(), form, method.flags().flagsMask(), code -> {
                if (lookup) {
                    code.aload(0).invokestatic(ARGUMENTS, "byKey", form).areturn();
                } else {
                    code.return_();
                }
            });
        });
    }

    /** The class as it can be linked today. Most classes are returned untouched. */
    public byte[] process(String path, byte[] original) {
        byte[] classFile = translated(path, original);
        boolean filters = ListenerHooks.registry(path);
        if (!filters && !report.adapted().contains(path)) {
            return classFile;
        }
        try {
            ClassModel model = ClassFile.of().parse(withClassConstants(withRenamedTypes(classFile)));
            if (findsArguments(model.thisClass().asInternalName())) {
                return withOwnArguments(model);
            }
            ClassDesc self = model.thisClass().asSymbol();
            boolean formerEnums = mentionsFormerEnum(model);
            boolean keepsSets = givesSetsToTheGame(model);
            byte[] rewritten = writer().transformClass(model, (type, element) -> {
                if (element instanceof MethodModel method) {
                    boolean givesEnum = method.methodTypeSymbol().returnType().equals(CD_ENUM);
                    type.transformMethod(method, MethodTransform.transformingCode((code, part) -> {
                        InvokeInstruction call = part instanceof InvokeInstruction instruction ? instruction : null;
                        boolean kept = keepsSets && call != null && call.owner().asInternalName().equals(ENUM_SET);
                        if (kept || !rewrite(code, part, formerEnums, self)) {
                            code.with(part);
                        } else if (givesEnum && call != null && call.type().equalsString(CONSTANT_LOOKUP)) {
                            code.checkcast(CD_ENUM); // the method is for enums of any kind and gives away what it has found
                        }
                    }));
                } else if (hasInternals && element instanceof Superclass parent && parent.superclassEntry().asInternalName().equals(URL_LOADER)) {
                    type.withSuperclass(MODULE_LOADER);
                } else if (hasInternals && element instanceof Superclass parent && isView(parent.superclassEntry().asInternalName())) {
                    type.withSuperclass(ClassDesc.ofInternalName(wholeView(parent.superclassEntry().asInternalName())));
                } else {
                    type.with(element);
                }
            });
            if (filters) {
                rewritten = ListenerHooks.observe(writer(), rewritten);
            }
            return report.formerEnumSets() && !keepsSets ? ConstantPool.renameType(rewritten, ENUM_SET, FORMER_SET) : rewritten;
        } catch (RuntimeException e) {
            logger.log(Level.WARNING, "Cannot adapt " + path + " to this API, using it as it is", e);
            return classFile;
        }
    }

    /** Before Java 5 the code of a class could not name classes as constants, which calls that were redirected do. */
    private static byte[] withClassConstants(byte[] classFile) {
        if (classFile[VERSION] >= ClassFile.JAVA_5_VERSION) {
            return classFile;
        }
        byte[] raised = classFile.clone();
        raised[VERSION] = ClassFile.JAVA_5_VERSION;
        return raised;
    }

    private byte[] withRenamedTypes(byte[] classFile) {
        byte[] renamed = classFile;
        for (Map.Entry<String, String> type : types.entrySet()) {
            if (ConstantPool.mentions(renamed, type.getKey())) {
                renamed = ConstantPool.renameType(renamed, type.getKey(), type.getValue());
            }
        }
        return renamed;
    }

    /** A class that extends EnumMap has to stay as it is: its superclass cannot be replaced. */
    private boolean mentionsFormerEnum(ClassModel model) {
        if (model.superclass().map(ClassEntry::asInternalName).filter(ENUM_MAP::equals).isPresent()) {
            return false;
        }
        for (PoolEntry entry : model.constantPool()) {
            if (entry instanceof ClassEntry type && names.isFormerEnum(type.asInternalName())) {
                return true;
            }
        }
        return false;
    }

    /** The official classes take no other sets than those of Java. A class that extends one of them names itself instead. */
    private static boolean givesSetsToTheGame(ClassModel model) {
        String self = model.thisClass().asInternalName();
        boolean extended = model.superclass().filter(type -> type.asInternalName().startsWith(OFFICIAL)).isPresent();
        for (PoolEntry entry : model.constantPool()) {
            if (entry instanceof MemberRefEntry member && member.type().stringValue().contains(ENUM_SET)
                    && (member.owner().asInternalName().startsWith(OFFICIAL) || extended && member.owner().asInternalName().equals(self))) {
                return true;
            }
        }
        return false;
    }

    private ClassFile writer() {
        return ClassFile.of(ClassFile.StackMapsOption.STACK_MAPS_WHEN_REQUIRED,
                ClassFile.ClassHierarchyResolverOption.of(hierarchy));
    }

    /** New stack maps name the common supertype of what meets after a branch, also for types of the plugin itself. */
    private final class Hierarchy implements ClassHierarchyResolver {
        @Override
        public ClassHierarchyInfo getClassInfo(ClassDesc type) {
            String descriptor = type.descriptorString();
            String name = descriptor.substring(1, descriptor.length() - 1);
            if (type.equals(MODULE_LOADER)) {
                return ClassHierarchyInfo.ofClass(ClassDesc.ofInternalName(URL_LOADER));
            }
            ClassInfo info = index.find(name);
            info = info == null ? ownClass(name) : info;
            if (info == null) {
                return ClassHierarchyInfo.ofClass(CD_Object);
            }
            if (info.isInterface()) {
                return ClassHierarchyInfo.ofInterface();
            }
            return ClassHierarchyInfo.ofClass(
                    info.superName() == null ? null : ClassDesc.ofInternalName(info.superName()));
        }

        private ClassInfo ownClass(String name) {
            try (JarFile file = new JarFile(jar.toFile(), false)) {
                JarEntry entry = file.getJarEntry(name + CLASS_SUFFIX);
                if (entry == null) {
                    return null;
                }
                try (InputStream in = file.getInputStream(entry)) {
                    return ClassInfo.parse(in.readAllBytes());
                }
            } catch (IOException e) {
                throw new IllegalStateException("reading " + name + " of " + jar.getFileName(), e);
            }
        }
    }

    private final class Scan {
        private final Set<String> adapted = new HashSet<>();
        private final Set<String> usesEnumSet = new HashSet<>();
        private final Set<String> broken = new TreeSet<>();
        private final Set<String> internals = new TreeSet<>();
        private final Set<String> own;
        private boolean formerEnumSets;
        private boolean bundled;
        private int classes;

        Scan(Set<String> own) {
            this.own = own;
        }

        /** Copies of API classes are left out: the class loader takes the original. */
        void add(String path, ClassModel model) {
            String self = model.thisClass().asInternalName();
            bundled = ApiNames.isApi(self);
            if (bundled && index.find(self) != null) {
                return;
            }
            classes++;
            boolean formerEnums = false;
            boolean enums = false;
            boolean enumSet = false;
            boolean changed = findsArguments(self) || hasInternals && model.superclass().filter(parent -> isView(parent.asInternalName())).isPresent();
            for (PoolEntry entry : model.constantPool()) {
                if (entry instanceof ClassEntry type) {
                    String name = type.asInternalName();
                    formerEnums |= names.isFormerEnum(name);
                    enums |= name.equals(ENUM_MAP) || name.equals(ENUM);
                    if (ApiNames.isInternal(name) && !own.contains(name) && index.find(name) == null && !isOfAnotherVersion(name)) {
                        internals.add(name.replace('/', '.'));
                    }
                } else if (entry instanceof MemberRefEntry member) {
                    changed |= ApiNames.isApi(member.owner().asInternalName()) ? needsWork(member)
                            : makesLoader(member) || isOfficialTick(member) || looksForNames(member) || asksJava(member)
                                    || hasInternals && (readsHandle(member) || contextPipeline(member));
                } else if (entry instanceof Utf8Entry text) { // also those that only read a field of this type
                    enumSet |= text.stringValue().contains(ENUM_SET);
                }
            }
            if (enumSet) {
                usesEnumSet.add(path);
                formerEnumSets |= formerEnums;
            }
            if (changed || formerEnums && enums) {
                adapted.add(path);
            }
        }

        /** Plugins carry code for many versions along, and no server of this one has what the others call differently. */
        private boolean isOfAnotherVersion(String name) {
            String here = Differences.spigotPlace();
            if (OTHER_VERSION.matcher(name).lookingAt()) {
                return here == null || !name.startsWith(here.replace('.', '/') + '/');
            }
            return hasInternals && name.startsWith(OFFICIAL);
        }

        /** What a plugin loads in its own way may read the same field. */
        private boolean makesLoader(MemberRefEntry member) {
            return hasInternals && member.owner().asInternalName().equals(URL_LOADER) && member.name().equalsString(ConstantDescs.INIT_NAME);
        }

        private boolean looksForNames(MemberRefEntry member) {
            return searches && Reflections.replace(member.owner().asInternalName(), member.name().stringValue(),
                    member.type().stringValue());
        }

        private static boolean asksJava(MemberRefEntry member) {
            return WholeServer.replaces(member.owner().asInternalName(), member.name().stringValue());
        }

        private boolean needsWork(MemberRefEntry member) {
            String owner = member.owner().asInternalName();
            String name = member.name().stringValue();
            String type = member.type().stringValue();
            ClassInfo info = index.find(owner);
            if (info == null) {
                return false;
            }
            if (member instanceof FieldRefEntry) {
                if (legacy && isLegacyMaterial(owner, name)) {
                    return true;
                }
                if (index.hasField(owner, name, type)) {
                    return false;
                }
                boolean fixable = names.renamed(owner, name, type) != null || index.fieldType(owner, name) != null
                        || isLegacyMaterial(owner, name);
                return noteUnless(fixable, owner, name, "");
            }
            String parameters = MethodInfo.parameters(type);
            if (legacy && passesMaterial(owner, name, type)) {
                return true;
            }
            if (name.equals(INIT)) {
                boolean replaced = isOldCommandMap(owner, type) || itemFactory(owner, type) != null;
                return replaced || !info.constructors().contains(type) && noteUnless(false, owner, name, type);
            }
            if (RemovedMembers.find(owner, name, parameters, legacy) != null && isReplaced(owner, name, type, parameters)) {
                return true;
            }
            if (index.method(owner, name, type) != null) {
                return member instanceof InterfaceMethodRefEntry != info.isInterface()
                        || ApiNames.isLookup(owner, name, parameters);
            }
            boolean fixable = present(owner, name, type) != null || names.isFormerEnum(owner) && isEnumMethod(name);
            return noteUnless(fixable, owner, name, parameters);
        }

        private boolean noteUnless(boolean fixable, String owner, String name, String parameters) {
            if (!fixable && !bundled) {
                broken.add(owner.substring(owner.lastIndexOf('/') + 1) + '.' + name + (parameters.isEmpty() ? "" : "()"));
            }
            return fixable;
        }

        LinkReport finish() {
            if (formerEnumSets) {
                adapted.addAll(usesEnumSet);
            }
            return new LinkReport(classes, adapted, broken, internals, formerEnumSets);
        }
    }

    /** Signatures are for the class loader to check. */
    private LinkReport scan() {
        try (JarFile file = new JarFile(jar.toFile(), false)) {
            Set<String> own = new HashSet<>();
            for (JarEntry entry : Collections.list(file.entries())) {
                String path = entry.getName();
                if (path.endsWith(CLASS_SUFFIX) && !path.startsWith(VERSIONED)) {
                    own.add(path.substring(0, path.length() - CLASS_SUFFIX.length()));
                }
            }
            Scan scan = new Scan(own);
            boolean namesInternals = false;
            for (String name : own) {
                String path = name + CLASS_SUFFIX;
                try (InputStream in = file.getInputStream(file.getJarEntry(path))) {
                    byte[] classFile = in.readAllBytes();
                    namesInternals = namesInternals || foreign && SpigotNames.areInternalsIn(classFile);
                    classFile = translation == null ? classFile : translation.translate(classFile);
                    byte[] renamed = withRenamedTypes(classFile);
                    if (renamed != classFile) {
                        scan.adapted.add(path);
                    }
                    scan.add(path, ClassFile.of().parse(renamed));
                } catch (RuntimeException | IOException e) {
                    logger.log(Level.FINE, "Cannot read " + name + " of " + jar.getFileName(), e);
                }
            }
            foreign = namesInternals;
            return scan.finish();
        } catch (IOException e) {
            logger.log(Level.WARNING, "Cannot scan " + jar.getFileName() + ", its classes are used as they are", e);
            return LinkReport.EMPTY;
        }
    }

    /** Nobody who uses materials of today means those from before 1.13. */
    private boolean namesNewMaterial() {
        try (JarFile file = new JarFile(jar.toFile(), false)) {
            for (JarEntry entry : Collections.list(file.entries())) {
                if (!entry.getName().endsWith(CLASS_SUFFIX) || entry.getName().startsWith(VERSIONED)) {
                    continue;
                }
                try (InputStream in = file.getInputStream(entry)) {
                    byte[] classFile = in.readAllBytes();
                    if (ConstantPool.mentions(classFile, MATERIAL) && namesNewMaterial(ClassFile.of().parse(classFile))) {
                        return true;
                    }
                } catch (RuntimeException e) {
                    logger.log(Level.FINE, "Cannot read " + entry.getName() + " of " + jar.getFileName(), e);
                }
            }
        } catch (IOException e) {
            logger.log(Level.FINE, "Cannot look for materials in " + jar.getFileName(), e);
        }
        return false;
    }

    private boolean namesNewMaterial(ClassModel model) {
        for (PoolEntry entry : model.constantPool()) {
            if (entry instanceof FieldRefEntry field && field.owner().asInternalName().equals(MATERIAL)) {
                String name = field.name().stringValue();
                if (index.fieldType(MATERIAL, name) != null && !isLegacyMaterial(MATERIAL, name)) {
                    return true;
                }
            }
        }
        return false;
    }

    /** Whether a call takes or returns a material that old and new code see in different ways. */
    private boolean passesMaterial(String owner, String name, String descriptor) {
        return !owner.startsWith(OLD_DATA) && descriptor.contains(MATERIAL_DESCRIPTOR) && index.find(owner) != null
                && !isMaterialLookup(owner, name) || isAskedOfMaterial(owner, name);
    }

    private static boolean isMaterialLookup(String owner, String name) {
        return owner.equals(MATERIAL) && List.of("valueOf", "getMaterial", "matchMaterial", "values").contains(name);
    }

    /** Questions to a material that only those of today can answer. */
    private static boolean isAskedOfMaterial(String owner, String name) {
        return owner.equals(MATERIAL) && !isEnumMethod(name) && !isMaterialLookup(owner, name)
                && !List.of("getId", "getData", "getNewData", "isLegacy").contains(name);
    }

    /** What a method is today when its result has another type or its parameters became more general, or null. */
    private MethodInfo present(String owner, String name, String descriptor) {
        String parameters = MethodInfo.parameters(descriptor);
        MethodInfo method = index.methodIgnoringReturn(owner, name, parameters);
        method = method == null ? index.methodAccepting(owner, name, parameters) : method;
        if (method == null) {
            return null;
        }
        ClassDesc now = MethodTypeDesc.ofDescriptor(method.descriptor()).returnType();
        ClassDesc wanted = MethodTypeDesc.ofDescriptor(descriptor).returnType();
        return wanted.equals(CD_void) || now.isPrimitive() == wanted.isPrimitive() && !now.equals(CD_void) ? method : null;
    }

    private boolean isLegacyMaterial(String owner, String name) {
        return owner.equals(MATERIAL) && index.fieldType(MATERIAL, "LEGACY_" + name) != null;
    }

    /** Whether the member is gone, or still exists with a meaning that plugins of this age do not expect. */
    private boolean isReplaced(String owner, String name, String type, String parameters) {
        return legacy || index.method(owner, name, type) == null || RemovedMembers.differsToday(owner, name, parameters);
    }

    private static boolean isEnumMethod(String name) {
        return List.of("compareTo", "getDeclaringClass", "name", "ordinal", "equals", "hashCode", "toString").contains(name);
    }

    private boolean rewrite(CodeBuilder code, CodeElement element, boolean formerEnums, ClassDesc self) {
        return switch (element) {
            case NewObjectInstruction creation
                    when formerEnums && creation.className().asInternalName().equals(ENUM_MAP) -> {
                code.new_(FORMER_MAP);
                yield true;
            }
            case NewObjectInstruction creation when hasInternals && creation.className().asInternalName().equals(URL_LOADER) -> {
                code.new_(MODULE_LOADER);
                yield true;
            }
            case FieldInstruction access -> rewriteField(code, access);
            case InvokeInstruction call when legacy && passesMaterial(call.owner().asInternalName(),
                    call.name().stringValue(), call.type().stringValue()) -> rewriteOldCall(code, call, formerEnums, self);
            case InvokeInstruction call -> rewriteCall(code, call, formerEnums, self);
            case InvokeDynamicInstruction call -> rewriteReferences(code, call);
            default -> false;
        };
    }

    private static boolean rewriteHandle(CodeBuilder code, FieldInstruction access) {
        boolean concernsUs = access.opcode() == Opcode.GETFIELD && access.owner().asInternalName().equals(CRAFT_STACK)
                && access.name().equalsString(HANDLE);
        if (concernsUs) {
            code.invokestatic(BRIDGES, "handleOf", MethodTypeDesc.of(CD_Object, CD_Object)).checkcast(access.typeSymbol());
        }
        return concernsUs;
    }

    private static boolean rewriteLookup(CodeBuilder code, String owner, String name, MethodTypeDesc type) {
        boolean isGetter = owner.equals(LOOKUP) && GETTERS.contains(name);
        if (!isGetter && !(owner.equals(FIELD) && name.equals("get"))) {
            return false;
        }
        code.invokestatic(HANDLES, isGetter ? "getter" : "read", type.insertParameterTypes(0, ClassDesc.ofInternalName(owner)));
        return true;
    }

    /** What an item stack holds is no field here, so the instructions that read it have to change. */
    private static boolean readsHandle(MemberRefEntry member) {
        String owner = member.owner().asInternalName();
        return owner.equals(CRAFT_STACK) && member.name().equalsString(HANDLE) || owner.equals(FIELD) && member.name().equalsString("get")
                || owner.equals(LOOKUP) && GETTERS.contains(member.name().stringValue());
    }

    /** A class that a plugin loads on its own, with nothing but the ways to what an item stack holds changed. */
    static byte[] withHandles(byte[] classFile, ClassHierarchyResolver hierarchy) {
        if (!ConstantPool.mentions(classFile, "/CraftItemStack") && !ConstantPool.mentions(classFile, FIELD) && !ConstantPool.mentions(classFile, LOOKUP)) {
            return classFile;
        }
        ClassFile files = ClassFile.of(ClassFile.ClassHierarchyResolverOption.of(hierarchy));
        ClassModel model = files.parse(classFile);
        boolean concernsUs = false;
        for (PoolEntry entry : model.constantPool()) {
            concernsUs |= entry instanceof MemberRefEntry member && readsHandle(member);
        }
        return !concernsUs ? classFile : files.transformClass(model, ClassTransform.transformingMethodBodies((code, element) -> {
            boolean done = switch (element) {
                case FieldInstruction access -> rewriteHandle(code, access);
                case InvokeInstruction call when call.opcode() == Opcode.INVOKEVIRTUAL -> rewriteLookup(code,
                        call.owner().asInternalName(), call.name().stringValue(), call.typeSymbol());
                default -> false;
            };
            if (!done) {
                code.with(element);
            }
        }));
    }

    static boolean hasInternals(ClassLoader loader) {
        return loader.getResource(OFFICIAL_SERVER + CLASS_SUFFIX) != null;
    }

    static boolean hasArguments(String className) {
        return className.replace('.', '/').endsWith(CLOUD_ARGUMENTS);
    }

    /** A class of a library, with nothing but the ways changed in which it looks for classes and members of the game. */
    static byte[] ofLibrary(byte[] classFile, boolean hasInternals, ClassHierarchyResolver hierarchy) {
        if (hasInternals && !SpigotNames.mayExist()) {
            return classFile;
        }
        ClassFile files = ClassFile.of(ClassFile.ClassHierarchyResolverOption.of(hierarchy));
        ClassModel model = files.parse(classFile);
        ClassDesc self = model.thisClass().asSymbol();
        if (!hasInternals) {
            return withOwnArguments(model);
        }
        for (PoolEntry entry : model.constantPool()) {
            if (entry instanceof MemberRefEntry member && Reflections.replace(member.owner().asInternalName(),
                    member.name().stringValue(), member.type().stringValue())) {
                return files.transformClass(model, ClassTransform.transformingMethodBodies((code, element) -> {
                    boolean done = element instanceof InvokeInstruction call && call.opcode() != Opcode.INVOKESPECIAL
                            && Reflections.replace(call.owner().asInternalName(), call.name().stringValue(), call.type().stringValue())
                            && lookUp(code, call, self, true);
                    if (!done) {
                        code.with(element);
                    }
                }));
            }
        }
        return classFile;
    }

    private boolean rewriteField(CodeBuilder code, FieldInstruction access) {
        String owner = access.owner().asInternalName();
        String name = access.name().stringValue();
        String type = access.type().stringValue();
        if (legacy && access.opcode() == Opcode.GETSTATIC && isLegacyMaterial(owner, name)) {
            code.getstatic(CD_MATERIAL, "LEGACY_" + name, CD_MATERIAL);
            return true;
        }
        if (rewriteHandle(code, access)) {
            return true;
        }
        boolean concernsUs = access.opcode() == Opcode.GETSTATIC && ApiNames.isApi(owner)
                && index.find(owner) != null && !index.hasField(owner, name, type);
        if (!concernsUs) {
            return false;
        }
        String renamed = names.renamed(owner, name, type);
        if (renamed != null) {
            code.getstatic(access.owner().asSymbol(), renamed, access.typeSymbol());
            return true;
        }
        if (isLegacyMaterial(owner, name)) {
            code.loadConstant(name)
                    .invokestatic(REMOVED, "legacyMaterial", MethodTypeDesc.of(CD_MATERIAL, CD_String));
            return true;
        }
        String now = index.fieldType(owner, name);
        if (now == null) {
            return false;
        }
        ClassDesc newType = ClassDesc.ofDescriptor(now);
        code.getstatic(access.owner().asSymbol(), name, newType);
        convert(code, newType, access.typeSymbol());
        return true;
    }

    /** Old code only sees old materials, everything else only those of today. */
    private boolean rewriteOldCall(CodeBuilder code, InvokeInstruction call, boolean formerEnums, ClassDesc self) {
        String owner = call.owner().asInternalName();
        String name = call.name().stringValue();
        MethodTypeDesc type = call.typeSymbol();
        if (itemFactory(owner, type.descriptorString()) == null) {
            List<ClassDesc> arguments = new ArrayList<>(type.parameterList());
            if (isAskedOfMaterial(owner, name) && call.opcode() != Opcode.INVOKESTATIC) {
                arguments.addFirst(CD_MATERIAL);
            }
            modernMaterials(code, arguments);
        }
        if (!rewriteCall(code, call, formerEnums, self)) {
            code.with(call);
        }
        if (type.returnType().equals(CD_MATERIAL)) {
            boolean ofItem = owner.startsWith("org/bukkit/inventory/") || name.equals("getMaterial")
                    || name.equals("getBucket");
            code.invokestatic(REMOVED, ofItem ? "oldItem" : "oldBlock", MATERIAL_CHANGE);
        }
        return true;
    }

    /** The arguments are on the stack. Those above the first material wait in variables of their own. */
    private static void modernMaterials(CodeBuilder code, List<ClassDesc> arguments) {
        int first = arguments.indexOf(CD_MATERIAL);
        if (first < 0) {
            return;
        }
        int[] slots = new int[arguments.size()];
        for (int i = slots.length - 1; i > first; i--) {
            TypeKind kind = TypeKind.from(arguments.get(i));
            slots[i] = code.allocateLocal(kind);
            code.storeLocal(kind, slots[i]);
        }
        code.invokestatic(REMOVED, "modernMaterial", MATERIAL_CHANGE);
        for (int i = first + 1; i < slots.length; i++) {
            code.loadLocal(TypeKind.from(arguments.get(i)), slots[i]);
            if (arguments.get(i).equals(CD_MATERIAL)) {
                code.invokestatic(REMOVED, "modernMaterial", MATERIAL_CHANGE);
            }
        }
    }

    /** The core moves entities, so the official class must not do it as well when a subclass of a plugin asks for it. */
    private static boolean isOfficialTick(MemberRefEntry member) {
        return member.owner().asInternalName().startsWith("net/minecraft/world/entity/")
                && member.name().equalsString("tick") && member.type().equalsString("()V");
    }

    private static boolean contextPipeline(MemberRefEntry member) {
        return member.owner().asInternalName().equals(NETTY_CONTEXT) && member.name().equalsString("pipeline")
                && member.type().equalsString(PIPELINE);
    }

    private boolean rewriteCall(CodeBuilder code, InvokeInstruction call, boolean formerEnums, ClassDesc self) {
        if (hasInternals && call.opcode() == Opcode.INVOKEINTERFACE && contextPipeline(call.method())) {
            code.invokestatic(CHANNEL_LISTENERS, "pipeline", call.typeSymbol().insertParameterTypes(0, ClassDesc.ofInternalName(NETTY_CONTEXT)));
            return true;
        }
        if (call.opcode() == Opcode.INVOKESPECIAL && isOfficialTick(call.method())) {
            code.invokestatic(NEWCOMERS, "live", MethodTypeDesc.of(CD_void, CD_Object));
            return true;
        }
        String owner = call.owner().asInternalName();
        String name = call.name().stringValue();
        MethodTypeDesc type = call.typeSymbol();
        if (hasInternals && call.opcode() == Opcode.INVOKESPECIAL && isView(owner)) {
            code.invokespecial(ClassDesc.ofInternalName(wholeView(owner)), name, type);
            return true;
        }
        if (searches && call.opcode() != Opcode.INVOKESPECIAL
                && Reflections.replace(owner, name, type.descriptorString())) {
            return lookUp(code, call, self, modern);
        }
        if (WholeServer.replaces(owner, name)) {
            code.invokestatic(WHOLE_SERVER, name, type);
            return true;
        }
        switch (owner) {
            case LOOKUP, FIELD -> {
                return hasInternals && rewriteLookup(code, owner, name, type);
            }
            case URL_LOADER -> {
                boolean concernsUs = hasInternals && call.opcode() == Opcode.INVOKESPECIAL && name.equals(ConstantDescs.INIT_NAME);
                if (concernsUs) {
                    code.invokespecial(MODULE_LOADER, name, type);
                }
                return concernsUs;
            }
            case ENUM_MAP -> {
                return formerEnums && rewriteEnumMapCall(code, name, type);
            }
            case ENUM_SET -> {
                return call.opcode() == Opcode.INVOKESTATIC && report.formerEnumSets()
                        && callWithoutEnums(code, ClassDesc.ofInternalName(ENUM_SET), name, type, null);
            }
            case ENUM -> {
                boolean onConstant = call.opcode() == Opcode.INVOKEVIRTUAL && isEnumMethod(name);
                return formerEnums && (onConstant || name.equals("valueOf"))
                        && callWithoutEnums(code, FORMER_ENUMS, name, type, onConstant ? CD_Object : null);
            }
            default -> {
                return ApiNames.isApi(owner) && index.find(owner) != null && rewriteApiCall(code, call, owner, name, type);
            }
        }
    }

    private static boolean lookUp(CodeBuilder code, InvokeInstruction call, ClassDesc self, boolean modern) {
        String name = call.name().stringValue();
        MethodTypeDesc type = call.typeSymbol();
        if (Reflections.needsCaller(name, type.descriptorString())) {
            code.loadConstant(self);
            type = type.insertParameterTypes(type.parameterCount(), CD_Class);
        } else if (call.opcode() != Opcode.INVOKESTATIC) {
            type = type.insertParameterTypes(0, call.owner().asSymbol());
        }
        code.invokestatic(modern && Reflections.findsClass(name) ? MODERN_REFLECTIONS : REFLECTIONS, name, type);
        return true;
    }

    /** Method references such as InventoryView::getTitle name the kind of their owner as well. */
    private boolean rewriteReferences(CodeBuilder code, InvokeDynamicInstruction call) {
        boolean changed = false;
        List<ConstantDesc> arguments = new ArrayList<>();
        for (ConstantDesc argument : call.bootstrapArgs()) {
            ConstantDesc current = argument instanceof DirectMethodHandleDesc handle ? relinked(handle) : argument;
            changed |= current != argument;
            arguments.add(current);
        }
        if (changed) {
            code.invokedynamic(DynamicCallSiteDesc.of(call.bootstrapMethod(), call.name().stringValue(),
                    call.typeSymbol(), arguments.toArray(ConstantDesc[]::new)));
        }
        return changed;
    }

    private DirectMethodHandleDesc relinked(DirectMethodHandleDesc handle) {
        String descriptor = handle.owner().descriptorString();
        String owner = descriptor.substring(1, descriptor.length() - 1);
        if (hasInternals && handle.kind() == Kind.INTERFACE_VIRTUAL && owner.equals(NETTY_CONTEXT)
                && handle.methodName().equals("pipeline") && handle.lookupDescriptor().equals(PIPELINE)) {
            return MethodHandleDesc.ofMethod(Kind.STATIC, CHANNEL_LISTENERS, "pipeline", handle.invocationType());
        }
        boolean isMethod = switch (handle.kind()) {
            case VIRTUAL, INTERFACE_VIRTUAL, STATIC, INTERFACE_STATIC -> true;
            default -> false;
        };
        if (!isMethod || !ApiNames.isApi(owner) || index.find(owner) == null
                || index.get(owner).isInterface() == handle.isOwnerInterface()
                || index.method(owner, handle.methodName(), handle.lookupDescriptor()) == null) {
            return handle;
        }
        boolean isStatic = handle.kind() == Kind.STATIC || handle.kind() == Kind.INTERFACE_STATIC;
        Kind kind = handle.isOwnerInterface()
                ? isStatic ? Kind.STATIC : Kind.VIRTUAL
                : isStatic ? Kind.INTERFACE_STATIC : Kind.INTERFACE_VIRTUAL;
        return MethodHandleDesc.of(kind, handle.owner(), handle.methodName(), handle.lookupDescriptor());
    }

    private static boolean rewriteEnumMapCall(CodeBuilder code, String name, MethodTypeDesc type) {
        if (name.equals(INIT)) {
            code.invokespecial(FORMER_MAP, INIT, type);
            return true;
        }
        return type.parameterList().contains(CD_ENUM) && callWithoutEnums(code, FORMER_ENUMS, name, type, CD_ENUM_MAP);
    }

    /** Calls a static method of the same name in which every java.lang.Enum has become an Object. */
    private static boolean callWithoutEnums(
            CodeBuilder code, ClassDesc owner, String name, MethodTypeDesc type, ClassDesc receiver) {
        MethodTypeDesc erased = MethodTypeDesc.of(withoutEnum(type.returnType()),
                type.parameterList().stream().map(Relinker::withoutEnum).toList());
        code.invokestatic(owner, name, receiver == null ? erased : erased.insertParameterTypes(0, receiver));
        return true;
    }

    private static ClassDesc withoutEnum(ClassDesc type) {
        if (type.equals(CD_ENUM)) {
            return CD_Object;
        }
        return type.equals(CD_ENUM.arrayType()) ? CD_Object.arrayType() : type;
    }

    private boolean rewriteApiCall(
            CodeBuilder code, InvokeInstruction call, String owner, String name, MethodTypeDesc type) {
        ClassInfo info = index.get(owner);
        String descriptor = type.descriptorString();
        if (name.equals(INIT)) {
            return rewriteConstructor(code, call, owner, descriptor);
        }
        String parameters = MethodInfo.parameters(descriptor);
        RemovedMembers.Replacement replacement = RemovedMembers.find(owner, name, parameters, legacy);
        if (replacement != null && isReplaced(owner, name, descriptor, parameters)) {
            code.invokestatic(REMOVED, replacement.name(), replacement.type());
            convert(code, replacement.type().returnType(), type.returnType());
            return true;
        }
        if (ApiNames.isLookup(owner, name, parameters)) {
            code.loadConstant(owner).invokestatic(NAMES, "presentName", MethodTypeDesc.of(CD_String, CD_String, CD_String));
        }
        MethodInfo method = index.method(owner, name, descriptor);
        MethodTypeDesc target = type;
        if (method == null) {
            method = present(owner, name, descriptor);
            if (method == null) {
                return names.isFormerEnum(owner) && isEnumMethod(name)
                        && callWithoutEnums(code, FORMER_ENUMS, name, objects(type), CD_Object);
            }
            target = MethodTypeDesc.ofDescriptor(method.descriptor());
        }
        if (target.equals(type) && info.isInterface() == call.isInterface()) {
            return false;
        }
        code.invoke(opcode(call.opcode(), info.isInterface()), call.owner().asSymbol(), name, target, info.isInterface());
        convert(code, target.returnType(), type.returnType());
        return true;
    }

    private static MethodTypeDesc objects(MethodTypeDesc type) {
        return MethodTypeDesc.of(type.returnType(),
                type.parameterList().stream().map(parameter -> parameter.isPrimitive() ? parameter : CD_Object).toList());
    }

    private static Opcode opcode(Opcode original, boolean onInterface) {
        return switch (original) {
            case INVOKEVIRTUAL, INVOKEINTERFACE -> onInterface ? Opcode.INVOKEINTERFACE : Opcode.INVOKEVIRTUAL;
            default -> original;
        };
    }

    /** SimpleCommandMap used to create its own map. */
    private boolean isOldCommandMap(String owner, String descriptor) {
        return owner.equals(COMMAND_MAP) && descriptor.equals(OLD_COMMAND_MAP)
                && !index.get(owner).constructors().contains(descriptor);
    }

    /** Plugins of today may use the constructor with a damage. */
    private RemovedMembers.Replacement itemFactory(String owner, String descriptor) {
        boolean replaced = owner.equals(ITEM_STACK) && descriptor.endsWith(")V")
                && (legacy || !index.get(owner).constructors().contains(descriptor));
        return replaced ? RemovedMembers.itemFactory(MethodInfo.parameters(descriptor)) : null;
    }

    private boolean rewriteConstructor(CodeBuilder code, InvokeInstruction call, String owner, String descriptor) {
        ClassDesc type = call.owner().asSymbol();
        if (isOldCommandMap(owner, descriptor)) {
            code.new_(CD_HASH_MAP).dup().invokespecial(CD_HASH_MAP, INIT, MethodTypeDesc.of(CD_void))
                    .invokespecial(type, INIT, MethodTypeDesc.of(CD_void, CD_SERVER, CD_MAP));
            return true;
        }
        RemovedMembers.Replacement item = itemFactory(owner, descriptor);
        if (item != null) {
            code.invokestatic(REMOVED, item.name(), item.type())
                    .invokespecial(type, INIT, MethodTypeDesc.of(CD_void, type));
            return true;
        }
        return false;
    }

    private void convert(CodeBuilder code, ClassDesc from, ClassDesc to) {
        if (from.equals(to) || to.equals(CD_void) && from.equals(CD_void)) {
            return;
        }
        if (to.equals(CD_void)) {
            if (TypeKind.from(from).slotSize() == 2) {
                code.pop2();
            } else {
                code.pop();
            }
        } else if (from.isPrimitive()) {
            code.conversion(TypeKind.from(from), TypeKind.from(to));
        } else if (isGone(to)) {
            return; // the plugin casts it to a type that is still there
        } else if (!isAssignable(from, to)) {
            code.loadConstant(to).invokestatic(CONVERT, "to", CONVERSION).checkcast(to);
        }
    }

    private boolean isGone(ClassDesc type) {
        String descriptor = type.descriptorString();
        String name = descriptor.substring(1, descriptor.length() - 1);
        return type.isClassOrInterface() && ApiNames.isApi(name) && index.find(name) == null;
    }

    private boolean isAssignable(ClassDesc from, ClassDesc to) {
        if (!from.isClassOrInterface() || !to.isClassOrInterface()) {
            return false;
        }
        String source = from.descriptorString();
        String target = to.descriptorString();
        return index.isSubtype(source.substring(1, source.length() - 1), target.substring(1, target.length() - 1));
    }
}
