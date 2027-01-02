package gopher.relink;

import static java.lang.constant.ConstantDescs.CD_Object;
import static java.lang.constant.ConstantDescs.CD_void;

import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassModel;
import java.lang.classfile.CodeBuilder;
import java.lang.classfile.CodeElement;
import java.lang.classfile.CodeTransform;
import java.lang.classfile.MethodModel;
import java.lang.classfile.MethodTransform;
import java.lang.classfile.instruction.ReturnInstruction;
import java.lang.constant.ClassDesc;
import java.lang.constant.MethodTypeDesc;
import java.util.Set;

/** Observe the public listener registry, including changes made after login. */
final class ListenerHooks {
    private static final String ASYNC = "com/comphenix/protocol/async/AsyncFilterManager.class";
    private static final String MANAGER = "com/comphenix/protocol/injector/PacketFilterManager.class";
    private static final ClassDesc TARGET = ClassDesc.of("gopher.nms.ProtocolListeners");
    private static final Set<String> CHANGES = Set.of("addPacketListener", "removePacketListener", "removePacketListeners", "close");

    private static final Set<String> HANDLERS = Set.of("registerAsyncHandler", "unregisterAsyncHandler", "unregisterAsyncHandlers");

    private ListenerHooks() {}

    static boolean registry(String path) {
        return MANAGER.equals(path) || ASYNC.equals(path);
    }

    static byte[] observe(ClassFile writer, byte[] original) {
        ClassModel model = ClassFile.of().parse(original);
        String path = model.thisClass().asInternalName() + ".class";
        Set<String> edits = path.equals(ASYNC) ? HANDLERS : CHANGES;
        if (!registry(path) || !model.methods().stream().filter(m -> changes(m, edits))
                .map(m -> m.methodName().stringValue()).toList().containsAll(edits)) {
            return original;
        }
        return writer.transformClass(model, (type, element) -> {
            if (element instanceof MethodModel method && (changes(method, edits) || method.methodName().equalsString("<init>"))) {
                boolean constructor = method.methodName().equalsString("<init>");
                type.transformMethod(method, MethodTransform.transformingCode(notifications(constructor)));
            } else {
                type.with(element);
            }
        });
    }

    private static boolean changes(MethodModel method, Set<String> edits) {
        return edits.contains(method.methodName().stringValue())
                && !method.flags().has(java.lang.reflect.AccessFlag.STATIC) && method.code().isPresent();
    }

    // An exceptional exit intentionally leaves the full pipeline enabled.
    private static CodeTransform notifications(boolean constructor) {
        return new CodeTransform() {
            @Override
            public void atStart(CodeBuilder code) {
                if (!constructor) {
                    code.invokestatic(TARGET, "changing", MethodTypeDesc.of(CD_void));
                }
            }

            @Override
            public void accept(CodeBuilder code, CodeElement element) {
                if (element instanceof ReturnInstruction) {
                    code.aload(0).invokestatic(TARGET, constructor ? "ready" : "changed", MethodTypeDesc.of(CD_void, CD_Object));
                }
                code.with(element);
            }
        };
    }
}
