package gopher.synth;

import java.lang.invoke.CallSite;
import java.lang.invoke.ConstantCallSite;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;

/** Bootstrap methods of generated classes. Each API method is linked once, at its first call. */
public final class Linkage {
    private static final MethodHandle CONVERT;
    private static final MethodHandle MISSING_CALL;

    static {
        MethodHandles.Lookup lookup = MethodHandles.lookup();
        try {
            CONVERT = lookup.findStatic(Convert.class, "to", MethodType.methodType(Object.class, Object.class, Class.class));
            MISSING_CALL = lookup.findVirtual(Missing.Method.class, "call", MethodType.methodType(Object.class));
        } catch (ReflectiveOperationException e) {
            throw new ExceptionInInitializerError(e);
        }
    }

    private Linkage() {}

    public static CallSite missing(
            MethodHandles.Lookup caller, String name, MethodType type, String owner, int nullable) {
        MethodRef ref = new MethodRef(owner, name, type.dropParameterTypes(0, 1));
        MethodHandle answer = MISSING_CALL.bindTo(new Missing.Method(ref, nullable != 0));
        MethodHandle typed = result(answer, type.returnType());
        return new ConstantCallSite(MethodHandles.dropArguments(typed, 0, type.parameterList()));
    }

    /** The body class supplies a handle of type (Object self, Object[] arguments) -> Object, or null for none. */
    public static CallSite generic(
            MethodHandles.Lookup caller, String name, MethodType type, Class<?> bodyClass, String owner, int nullable)
            throws ReflectiveOperationException {
        MethodRef ref = new MethodRef(owner, name, type.dropParameterTypes(0, 1));
        MethodHandle body;
        try {
            MethodHandle bind = MethodHandles.publicLookup()
                    .findStatic(bodyClass, "bind", MethodType.methodType(MethodHandle.class, MethodRef.class));
            body = (MethodHandle) bind.invokeExact(ref);
        } catch (ReflectiveOperationException | RuntimeException | Error e) {
            throw e;
        } catch (Throwable e) {
            throw new IllegalStateException("binding " + ref, e);
        }
        if (body == null) {
            return missing(caller, name, type, owner, nullable);
        }
        MethodHandle spread = body.asType(MethodType.methodType(Object.class, Object.class, Object[].class))
                .asCollector(Object[].class, ref.arity());
        return new ConstantCallSite(result(spread, type.returnType()).asType(type));
    }

    private static MethodHandle result(MethodHandle handle, Class<?> type) {
        if (type == void.class) {
            return handle.asType(handle.type().changeReturnType(void.class));
        }
        if (!type.isPrimitive()) {
            MethodHandle convert = MethodHandles.insertArguments(CONVERT, 1, type);
            return MethodHandles.filterReturnValue(handle, convert).asType(handle.type().changeReturnType(type));
        }
        String converter = "to" + Character.toUpperCase(type.getName().charAt(0)) + type.getName().substring(1);
        try {
            MethodHandle unbox = MethodHandles.publicLookup()
                    .findStatic(Convert.class, converter, MethodType.methodType(type, Object.class));
            return MethodHandles.filterReturnValue(handle, unbox);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(converter, e);
        }
    }
}
