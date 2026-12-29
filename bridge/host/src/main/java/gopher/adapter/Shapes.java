package gopher.adapter;

import java.lang.classfile.ClassFile;
import java.lang.classfile.CodeBuilder;
import java.lang.classfile.TypeKind;
import java.lang.constant.ClassDesc;
import java.lang.constant.ConstantDescs;
import java.lang.constant.MethodTypeDesc;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.reflect.Constructor;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.util.Collection;
import java.util.LinkedHashMap;
import java.util.Map;

/**
 * Gives a class of ours the shape of an interface that a plugin brings along. The class stands in the loader and the
 * package of the interface, so the plugin finds it by its name. Nothing of the plugin has to be known when we are built.
 */
final class Shapes {
    private static final String PART = "part";
    private static final ClassFile WRITER = ClassFile.of(ClassFile.StackMapsOption.DROP_STACK_MAPS);

    private Shapes() {}

    /**
     * A method of the interface goes to the method of the base with the same name and as many parameters. Where the plugin
     * has a type of its own, the base has Object. What the base lacks keeps its default or says so when it is called.
     */
    static <T> Class<? extends T> implement(Class<?> shape, Class<T> base, String simpleName) throws IllegalAccessException {
        ClassDesc self = ClassDesc.of(shape.getPackageName(), simpleName);
        ClassDesc parent = base.describeConstable().orElseThrow();
        byte[] type = WRITER.build(self, builder -> {
            builder.withFlags(ClassFile.ACC_PUBLIC | ClassFile.ACC_FINAL | ClassFile.ACC_SUPER);
            builder.withSuperclass(parent);
            builder.withInterfaceSymbols(shape.describeConstable().orElseThrow());
            builder.withMethodBody(ConstantDescs.INIT_NAME, ConstantDescs.MTD_void, ClassFile.ACC_PUBLIC, code -> code
                    .aload(0).invokespecial(parent, ConstantDescs.INIT_NAME, ConstantDescs.MTD_void).return_());
            for (Method method : shape.getMethods()) {
                if (Modifier.isStatic(method.getModifiers())) {
                    continue;
                }
                Method ours = match(base, method);
                if (ours != null && !descriptor(ours).equals(descriptor(method))) {
                    builder.withMethodBody(method.getName(), descriptor(method), ClassFile.ACC_PUBLIC,
                            code -> forward(code, parent, ours, method));
                } else if (ours == null && Modifier.isAbstract(method.getModifiers())) {
                    builder.withMethodBody(method.getName(), descriptor(method), ClassFile.ACC_PUBLIC,
                            code -> refuse(code, method));
                }
            }
        });
        return MethodHandles.privateLookupIn(shape, MethodHandles.lookup()).defineClass(type).asSubclass(base);
    }

    /**
     * Makes a class below an abstract one of the plugin. It keeps a part of ours, which gets the calls of the methods that it
     * has, also of protected ones. The constructor takes the part and then what the one of the parent wants.
     */
    static MethodHandle extend(Class<?> parent, Class<?> part, String simpleName) throws ReflectiveOperationException {
        Constructor<?> above = parent.getDeclaredConstructors()[0];
        MethodType taken = MethodType.methodType(void.class, above.getParameterTypes());
        ClassDesc self = ClassDesc.of(parent.getPackageName(), simpleName);
        ClassDesc superclass = parent.describeConstable().orElseThrow();
        ClassDesc partType = part.describeConstable().orElseThrow();
        byte[] type = WRITER.build(self, builder -> {
            builder.withFlags(ClassFile.ACC_PUBLIC | ClassFile.ACC_FINAL | ClassFile.ACC_SUPER);
            builder.withSuperclass(superclass);
            builder.withField(PART, partType, ClassFile.ACC_PRIVATE | ClassFile.ACC_FINAL);
            builder.withMethodBody(ConstantDescs.INIT_NAME, desc(taken.insertParameterTypes(0, part)), ClassFile.ACC_PUBLIC, code -> {
                code.aload(0).aload(1).putfield(self, PART, partType).aload(0);
                pass(code, taken.parameterArray(), 2);
                code.invokespecial(superclass, ConstantDescs.INIT_NAME, desc(taken)).return_();
            });
            for (Method method : open(parent)) {
                Method ours = match(part, method);
                if (ours != null) {
                    builder.withMethodBody(method.getName(), descriptor(method), ClassFile.ACC_PUBLIC, code -> {
                        code.aload(0).getfield(self, PART, partType);
                        pass(code, method.getParameterTypes(), 1);
                        code.invokevirtual(partType, ours.getName(), descriptor(ours));
                        answer(code, ours, method);
                    });
                } else if (Modifier.isAbstract(method.getModifiers())) {
                    builder.withMethodBody(method.getName(), descriptor(method), ClassFile.ACC_PUBLIC, code -> refuse(code, method));
                }
            }
        });
        MethodHandles.Lookup inside = MethodHandles.privateLookupIn(parent, MethodHandles.lookup());
        return inside.findConstructor(inside.defineClass(type), taken.insertParameterTypes(0, part));
    }

    /** What a class below may replace, from the lowest class up. */
    private static Collection<Method> open(Class<?> parent) {
        Map<String, Method> found = new LinkedHashMap<>();
        for (Class<?> type = parent; type != Object.class; type = type.getSuperclass()) {
            for (Method method : type.getDeclaredMethods()) {
                if ((method.getModifiers() & (Modifier.PUBLIC | Modifier.PROTECTED)) != 0) {
                    found.putIfAbsent(method.getName() + descriptor(method).descriptorString(), method);
                }
            }
        }
        for (Method method : parent.getMethods()) {
            found.putIfAbsent(method.getName() + descriptor(method).descriptorString(), method);
        }
        found.values().removeIf(method -> (method.getModifiers() & (Modifier.STATIC | Modifier.FINAL)) != 0
                || method.getDeclaringClass() == Object.class);
        return found.values();
    }

    private static MethodTypeDesc desc(MethodType type) {
        return type.describeConstable().orElseThrow();
    }

    private static MethodTypeDesc descriptor(Method method) {
        return MethodTypeDesc.ofDescriptor(
                MethodType.methodType(method.getReturnType(), method.getParameterTypes()).descriptorString());
    }

    /** The method of ours with the most parameters of exactly the wanted types, or null. */
    private static Method match(Class<?> base, Method wanted) {
        Method best = null;
        int most = -1;
        for (Method method : base.getMethods()) {
            if (method.getName().equals(wanted.getName()) && !method.isBridge() && method.getDeclaringClass() != Object.class
                    && answers(method.getReturnType(), wanted.getReturnType())) {
                int exact = exactParameters(method.getParameterTypes(), wanted.getParameterTypes());
                if (exact > most) {
                    most = exact;
                    best = method;
                }
            }
        }
        return best;
    }

    /** Methods for the types of the plugin return an Object. One that returns something else is meant for that only. */
    private static boolean answers(Class<?> ours, Class<?> theirs) {
        return ours == Object.class ? !theirs.isPrimitive() : theirs == void.class || theirs.isAssignableFrom(ours);
    }

    private static int exactParameters(Class<?>[] ours, Class<?>[] theirs) {
        if (ours.length != theirs.length) {
            return -1;
        }
        int exact = 0;
        for (int i = 0; i < ours.length; i++) {
            if (ours[i] == theirs[i]) {
                exact++;
            } else if (theirs[i].isPrimitive() || !ours[i].isAssignableFrom(theirs[i])) {
                return -1;
            }
        }
        return exact;
    }

    private static void forward(CodeBuilder code, ClassDesc parent, Method ours, Method theirs) {
        code.aload(0);
        pass(code, theirs.getParameterTypes(), 1);
        code.invokespecial(parent, ours.getName(), descriptor(ours));
        answer(code, ours, theirs);
    }

    private static void pass(CodeBuilder code, Class<?>[] parameters, int slot) {
        for (Class<?> parameter : parameters) {
            TypeKind kind = TypeKind.from(parameter);
            code.loadLocal(kind, slot);
            slot += kind.slotSize();
        }
    }

    private static void answer(CodeBuilder code, Method ours, Method theirs) {
        Class<?> result = theirs.getReturnType();
        if (result != void.class && !result.isAssignableFrom(ours.getReturnType())) {
            code.checkcast(result.describeConstable().orElseThrow());
        }
        code.return_(TypeKind.from(result));
    }

    private static void refuse(CodeBuilder code, Method method) {
        ClassDesc failure = ClassDesc.of(UnsupportedOperationException.class.getName());
        code.new_(failure).dup().loadConstant("this server cannot do " + method.getName())
                .invokespecial(failure, ConstantDescs.INIT_NAME, MethodTypeDesc.of(ConstantDescs.CD_void, ConstantDescs.CD_String))
                .athrow();
    }
}
