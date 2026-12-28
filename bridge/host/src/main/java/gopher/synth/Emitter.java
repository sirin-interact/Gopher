package gopher.synth;

import static java.lang.constant.ConstantDescs.CD_CallSite;
import static java.lang.constant.ConstantDescs.CD_Class;
import static java.lang.constant.ConstantDescs.CD_Object;
import static java.lang.constant.ConstantDescs.CD_String;
import static java.lang.constant.ConstantDescs.CD_int;
import static java.lang.constant.ConstantDescs.CD_void;

import java.lang.classfile.CodeBuilder;
import java.lang.classfile.TypeKind;
import java.lang.constant.ClassDesc;
import java.lang.constant.ConstantDesc;
import java.lang.constant.ConstantDescs;
import java.lang.constant.DirectMethodHandleDesc;
import java.lang.constant.DynamicCallSiteDesc;
import java.lang.constant.MethodTypeDesc;

/** Method bodies of generated classes. None of them branches, so no stack maps are needed. */
final class Emitter {
    private static final ClassDesc CONVERT = descOf(Convert.class);
    private static final ClassDesc LINKAGE = descOf(Linkage.class);
    private static final DirectMethodHandleDesc MISSING =
            ConstantDescs.ofCallsiteBootstrap(LINKAGE, "missing", CD_CallSite, CD_String, CD_int);
    private static final DirectMethodHandleDesc GENERIC =
            ConstantDescs.ofCallsiteBootstrap(LINKAGE, "generic", CD_CallSite, CD_Class, CD_String, CD_int);

    private Emitter() {}

    static ClassDesc descOf(Class<?> type) {
        return type.describeConstable().orElseThrow();
    }

    static void callTrait(CodeBuilder code, MethodInfo trait, MethodTypeDesc type) {
        MethodTypeDesc target = MethodTypeDesc.ofDescriptor(trait.descriptor());
        code.aload(0);
        if (!target.parameterType(0).equals(CD_Object)) {
            code.checkcast(target.parameterType(0));
        }
        loadParameters(code, type, type);
        code.invokestatic(ClassDesc.ofInternalName(trait.owner()), trait.name(), target);
        convert(code, target.returnType(), type.returnType());
        code.return_(TypeKind.from(type.returnType()));
    }

    static void callBridged(CodeBuilder code, ClassDesc self, MethodInfo method, MethodTypeDesc type) {
        MethodTypeDesc target = MethodTypeDesc.ofDescriptor(method.descriptor());
        code.aload(0);
        loadParameters(code, type, target);
        code.invokevirtual(self, method.name(), target);
        convert(code, target.returnType(), type.returnType());
        code.return_(TypeKind.from(type.returnType()));
    }

    static void callSuperConstructor(CodeBuilder code, ClassDesc superClass, MethodTypeDesc type) {
        code.aload(0);
        loadParameters(code, type, type);
        code.invokespecial(superClass, ConstantDescs.INIT_NAME, type).return_();
    }

    static void missing(CodeBuilder code, ClassDesc self, MethodInfo method, MethodTypeDesc type) {
        linked(code, self, method, type, MISSING, dotted(method.owner()), method.nullable() ? 1 : 0);
    }

    static void generic(CodeBuilder code, ClassDesc self, MethodInfo method, MethodTypeDesc type, ClassDesc body) {
        linked(code, self, method, type, GENERIC, body, dotted(method.owner()),
                method.nullable() ? 1 : 0);
    }

    private static void linked(CodeBuilder code, ClassDesc self, MethodInfo method, MethodTypeDesc type,
            DirectMethodHandleDesc bootstrap, ConstantDesc... arguments) {
        code.aload(0);
        loadParameters(code, type, type);
        MethodTypeDesc withSelf = type.insertParameterTypes(0, self);
        code.invokedynamic(DynamicCallSiteDesc.of(bootstrap, method.name(), withSelf, arguments));
        code.return_(TypeKind.from(type.returnType()));
    }

    private static void loadParameters(CodeBuilder code, MethodTypeDesc from, MethodTypeDesc to) {
        int slot = 1;
        for (int i = 0; i < from.parameterCount(); i++) {
            TypeKind kind = TypeKind.from(from.parameterType(i));
            code.loadLocal(kind, slot);
            slot += kind.slotSize();
            convert(code, from.parameterType(i), to.parameterType(i));
        }
    }

    static void convert(CodeBuilder code, ClassDesc from, ClassDesc to) {
        if (from.equals(to)) {
            return;
        }
        if (to.equals(CD_void)) {
            if (TypeKind.from(from).slotSize() == 2) {
                code.pop2();
            } else {
                code.pop();
            }
            return;
        }
        if (from.equals(CD_void)) {
            code.aconst_null();
        } else if (from.isPrimitive()) {
            box(code, from);
        }
        if (to.isPrimitive()) {
            String name = to.displayName();
            code.invokestatic(CONVERT, "to" + Character.toUpperCase(name.charAt(0)) + name.substring(1),
                    MethodTypeDesc.of(to, CD_Object));
        } else if (!to.equals(CD_Object)) {
            code.loadConstant(to)
                    .invokestatic(CONVERT, "to", MethodTypeDesc.of(CD_Object, CD_Object, CD_Class))
                    .checkcast(to);
        }
    }

    private static void box(CodeBuilder code, ClassDesc primitive) {
        ClassDesc wrapper = switch (primitive.descriptorString()) {
            case "I" -> ConstantDescs.CD_Integer;
            case "J" -> ConstantDescs.CD_Long;
            case "Z" -> ConstantDescs.CD_Boolean;
            case "D" -> ConstantDescs.CD_Double;
            case "F" -> ConstantDescs.CD_Float;
            case "S" -> ConstantDescs.CD_Short;
            case "B" -> ConstantDescs.CD_Byte;
            default -> ConstantDescs.CD_Character;
        };
        code.invokestatic(wrapper, "valueOf", MethodTypeDesc.of(wrapper, primitive));
    }

    private static String dotted(String internalName) {
        return internalName.replace('/', '.');
    }
}
