package gopher.relink;

import static java.lang.constant.ConstantDescs.CD_Object;
import static java.lang.constant.ConstantDescs.CD_void;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertSame;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.lang.classfile.ClassFile;
import java.lang.classfile.instruction.InvokeInstruction;
import java.lang.constant.ClassDesc;
import java.lang.constant.MethodTypeDesc;
import java.util.List;
import org.junit.jupiter.api.Test;

class ListenerHooksTest {
    private static final ClassFile FILE = ClassFile.of();
    private static final MethodTypeDesc ACTION = MethodTypeDesc.of(CD_void);
    private static final String SYNC = "com.comphenix.protocol.injector.PacketFilterManager";
    private static final String ASYNC = "com.comphenix.protocol.async.AsyncFilterManager";

    private static byte[] registry(String type, List<String> methods) {
        return FILE.build(ClassDesc.of(type), builder -> {
            builder.withMethodBody("<init>", ACTION, ClassFile.ACC_PUBLIC,
                    code -> code.aload(0).invokespecial(CD_Object, "<init>", ACTION).return_());
            for (String method : methods) {
                if (method.equals("registerAsyncHandler")) {
                    builder.withMethodBody(method, MethodTypeDesc.of(CD_Object), ClassFile.ACC_PUBLIC,
                            code -> code.aload(0).areturn());
                } else {
                    builder.withMethodBody(method, ACTION, ClassFile.ACC_PUBLIC,
                            code -> code.invokestatic(ClassDesc.of("java.lang.Thread"), "yield", ACTION).return_());
                }
            }
        });
    }

    private static void check(String type, List<String> methods) {
        byte[] transformed = ListenerHooks.observe(FILE, registry(type, methods));
        assertTrue(FILE.verify(transformed).isEmpty());
        for (var method : FILE.parse(transformed).methods()) {
            var calls = method.code().orElseThrow().elementStream().filter(InvokeInstruction.class::isInstance)
                    .map(InvokeInstruction.class::cast).map(i -> i.name().stringValue()).toList();
            switch (method.methodName().stringValue()) {
                case "<init>" -> assertEquals(List.of("<init>", "ready"), calls);
                case "registerAsyncHandler" -> assertEquals(List.of("changing", "changed"), calls);
                default -> assertEquals(List.of("changing", "yield", "changed"), calls);
            }
        }
    }

    @Test
    void registriesMustBeObservableInBothDirections() {
        check(SYNC, List.of("addPacketListener", "removePacketListener", "removePacketListeners", "close"));
        check(ASYNC, List.of("registerAsyncHandler", "unregisterAsyncHandler", "unregisterAsyncHandlers"));
        byte[] partial = registry(SYNC, List.of("addPacketListener"));
        assertSame(partial, ListenerHooks.observe(FILE, partial));
        byte[] unknown = registry("example.OtherManager", List.of("addPacketListener"));
        assertSame(unknown, ListenerHooks.observe(FILE, unknown));
    }
}
