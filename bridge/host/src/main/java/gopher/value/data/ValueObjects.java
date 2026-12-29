package gopher.value.data;

import gopher.boot.HostContext;
import gopher.synth.HostObject;
import gopher.synth.MethodRef;
import gopher.value.component.Shape;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.reflect.Method;
import java.lang.reflect.Type;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Supplier;

/** Component values of the API. Each is a view of the stored value, so nothing gets lost on the way back. */
public final class ValueObjects {
    /** What a value object holds. */
    public record Stored(Object value, Shape shape) {}

    private static final Map<Class<?>, Supplier<Object>> FACTORIES = new ConcurrentHashMap<>();

    private ValueObjects() {}

    /** The type may be a general one whose stored values say which kind they are. */
    public static Object create(Class<?> general, Object stored, Shape shape) {
        String kind = stored instanceof Compound compound ? compound.string("type") : null;
        Class<?> type = SpecialValues.concrete(general, kind);
        Shape layout = shape == null || kind == null ? shape : shape.layout(kind);
        Supplier<Object> factory = FACTORIES.get(type);
        if (factory == null) {
            Class<?> implementation = HostContext.current().synthesizer().familyMember(
                    type.getName(), Object.class.getName(), ValueObjects.class.getName(),
                    SpecialValues.traitsOf(type, Traits.class));
            FACTORIES.put(type, factory = HostContext.current().synthesizer().factory(implementation));
        }
        Object value = factory.get();
        ((HostObject) value).gopher$state(new Stored(stored, layout));
        return value;
    }

    static Stored of(Object value) {
        return HostObject.stateOf(value);
    }

    /** Links a getter of a value type to the field it reads. */
    public static MethodHandle bind(MethodRef ref) throws ReflectiveOperationException {
        Method method = method(ref);
        String field = FieldNames.ofGetter(method);
        Object body = method.getName().equals("toBuilder")
                ? (Getter) Builders::of
                : (Getter) self -> read(of(self), field, method.getGenericReturnType());
        MethodHandle handle = MethodHandles.lookup()
                .findVirtual(Getter.class, "get", MethodType.methodType(Object.class, Object.class)).bindTo(body);
        return MethodHandles.dropArguments(handle, 1, Object[].class);
    }

    private interface Getter {
        Object get(Object self);
    }

    static Method method(MethodRef ref) throws ReflectiveOperationException {
        return Class.forName(ref.owner(), false, ValueObjects.class.getClassLoader())
                .getMethod(ref.name(), ref.type().parameterArray());
    }

    /** An empty field name stands for the value as a whole. */
    static Object read(Stored stored, String field, Type type) {
        if (field.isEmpty()) {
            return Forms.toJava(type, stored.value, stored.shape);
        }
        int slash = field.indexOf('/');
        if (slash >= 0) {
            Compound inner = ((Compound) stored.value).compound(field.substring(0, slash));
            return inner == null ? null : read(new Stored(inner, null), field.substring(slash + 1), type);
        }
        Object part = ((Compound) stored.value).get(field);
        Shape shape = stored.shape == null ? null : stored.shape.field(field);
        if (part == null && stored.shape != null) {
            part = stored.shape.fallback(field);
        }
        return Forms.toJava(type, part, shape);
    }

    public static final class Traits {
        private Traits() {}

        public static boolean equals(Object self, Object other) {
            return other instanceof HostObject object && object.gopher$state() instanceof Stored stored
                    && Nbt.equal(of(self).value, stored.value);
        }

        public static int hashCode(Object self) {
            return Nbt.hash(of(self).value);
        }

        public static String toString(Object self) {
            Class<?> type = self.getClass().getInterfaces()[0];
            return type.getSimpleName() + of(self).value;
        }
    }
}
