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
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Supplier;

/** Builders of component values. What they collect is checked when the value is built. */
public final class Builders {
    private static final Map<Class<?>, Supplier<Object>> FACTORIES = new ConcurrentHashMap<>();

    private Builders() {}

    /** A value in the making. */
    public static final class Draft {
        private final Class<?> product;
        private final Shape shape;
        private Object value;

        private Draft(Class<?> product, Shape shape, Object value) {
            this.product = product;
            this.shape = shape;
            this.value = value;
        }

        Object value() {
            return value;
        }

        /** What has been collected, in the form the game would write. */
        Object checked() {
            return shape.normalise(value == null ? Compound.EMPTY : value);
        }

        void set(String field, Object stored) {
            if (field.isEmpty()) {
                value = stored;
            } else {
                value = with(value == null ? Compound.EMPTY : (Compound) value, field, stored);
            }
        }

        private static Compound with(Compound whole, String field, Object stored) {
            int slash = field.indexOf('/');
            if (slash < 0 || slash > field.indexOf(':') && field.indexOf(':') >= 0) {
                return stored == null ? whole.without(field) : whole.with(field, stored);
            }
            String outer = field.substring(0, slash);
            Compound inner = whole.compound(outer);
            return whole.with(outer, with(inner == null ? Compound.EMPTY : inner, field.substring(slash + 1), stored));
        }

        void add(String field, Object stored) {
            Object known = field.isEmpty() ? value : value == null ? null : ((Compound) value).get(field);
            List<Object> elements = new ArrayList<>(Nbt.elements(known == null ? List.of() : known));
            elements.add(stored);
            set(field, List.copyOf(elements));
        }

        Object build() {
            boolean list = shape.element() != null && !shape.isMap();
            return build(value != null ? value : list ? List.of() : Compound.EMPTY);
        }

        Object build(Object whole) {
            return ValueObjects.create(product, shape.normalise(whole), shape);
        }
    }

    static Draft draft(Object builder) {
        return HostObject.stateOf(builder);
    }

    /** A builder that starts with everything the value has. */
    static Object of(Object value) {
        ValueObjects.Stored stored = ValueObjects.of(value);
        for (Class<?> nested : value.getClass().getInterfaces()[0].getDeclaredClasses()) {
            if (nested.getSimpleName().equals("Builder")) {
                return create(nested, stored.shape(), stored.value());
            }
        }
        throw new IllegalArgumentException(value.getClass().getName() + " has no builder");
    }

    static Object create(Class<?> type, Shape shape, Object start) {
        Supplier<Object> factory = FACTORIES.get(type);
        if (factory == null) {
            Class<?> implementation = HostContext.current().synthesizer().familyMember(
                    type.getName(), Object.class.getName(), Builders.class.getName(), SpecialValues.traitsOf(type));
            FACTORIES.put(type, factory = HostContext.current().synthesizer().factory(implementation));
        }
        Object builder = factory.get();
        ((HostObject) builder).gopher$state(new Draft(productOf(type), shape, start));
        return builder;
    }

    /** The method that builds is declared for all builders at once, so only the name of the builder tells. */
    static Class<?> productOf(Class<?> builderType) {
        return builderType.getEnclosingClass();
    }

    private interface Step {
        Object run(Object self, Object[] arguments);
    }

    public static MethodHandle bind(MethodRef ref) throws ReflectiveOperationException {
        return MethodHandles.lookup()
                .findVirtual(Step.class, "run", MethodType.methodType(Object.class, Object.class, Object[].class))
                .bindTo(step(ref));
    }

    private static Step step(MethodRef ref) throws ReflectiveOperationException {
        if (ref.name().equals("build")) {
            return (self, arguments) -> draft(self).build();
        }
        Method method = ValueObjects.method(ref);
        if (ref.arity() == 0) {
            String field = FieldNames.ofGetter(method);
            return (self, arguments) -> {
                Draft draft = draft(self);
                Object value = draft.value == null ? Compound.EMPTY : draft.value;
                return ValueObjects.read(
                        new ValueObjects.Stored(value, draft.shape), field, method.getGenericReturnType());
            };
        }
        String type = productOf(method.getDeclaringClass()).getSimpleName();
        if (ref.arity() != 1) {
            throw new UnsupportedOperationException("Gopher does not implement " + ref + " yet");
        }
        if (ref.name().startsWith("add")) {
            String field = FieldNames.ofAdder(type, ref.name());
            return (self, arguments) -> {
                each(arguments[0]).forEach(element -> draft(self).add(field, Forms.toStored(element)));
                return self;
            };
        }
        String field = FieldNames.of(type, ref.name());
        return (self, arguments) -> {
            draft(self).set(field, arguments[0] == null ? null : Forms.toStored(arguments[0]));
            return self;
        };
    }

    private static Collection<?> each(Object argument) {
        return switch (argument) {
            case Collection<?> elements -> elements;
            case Object[] elements -> Arrays.asList(elements);
            default -> List.of(argument);
        };
    }
}
