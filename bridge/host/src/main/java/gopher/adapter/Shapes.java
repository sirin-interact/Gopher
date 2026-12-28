package gopher.adapter;

import java.lang.classfile.ClassFile;
import java.lang.classfile.CodeBuilder;
import java.lang.classfile.TypeKind;
import java.lang.constant.ClassDesc;
import java.lang.constant.ConstantDescs;
import java.lang.constant.MethodTypeDesc;
import java.lang.invoke.MethodHandles;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;

/**
 * Gives a class of ours the shape of an interface that a plugin brings along. The class stands in the loader and the
 * package of the interface, so the plugin finds it by its name. Nothing of the plugin has to be known when we are built.
 */
final class Shapes {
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

    private static MethodTypeDesc descriptor(Method method) {
        return MethodTypeDesc.ofDescriptor(
                java.lang.invoke.MethodType.methodType(method.getReturnType(), method.getParameterTypes()).descriptorString());
    }

    /** The method of ours with the most parameters of exactly the wanted types, or null. */
    private static Method match(Class<?> base, Method wanted) {
        Method best = null;
        int most = -1;
        for (Method method : base.getMethods()) {
            if (method.getName().equals(wanted.getName()) && !method.isBridge() && method.getDeclaringClass() != Object.class) {
                int exact = exactParameters(method.getParameterTypes(), wanted.getParameterTypes());
                if (exact > most) {
                    most = exact;
                    best = method;
                }
            }
        }
        return best;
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
        int slot = 1;
        for (Class<?> parameter : theirs.getParameterTypes()) {
            TypeKind kind = TypeKind.from(parameter);
            code.loadLocal(kind, slot);
            slot += kind.slotSize();
        }
        code.invokespecial(parent, ours.getName(), descriptor(ours));
        Class<?> result = theirs.getReturnType();
        if (!result.isAssignableFrom(ours.getReturnType())) {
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
