package gopher.value.component;

import static gopher.value.component.Vocabulary.unexpected;

import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtException;
import gopher.value.nbt.Snbt;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.Function;
import java.util.function.IntFunction;
import java.util.function.UnaryOperator;

/** The building blocks of component values that do not depend on the Minecraft version. */
final class Shapes {
    static final Shape VAR_INT = of(value -> number(value).intValue(), Wire::varInt);
    static final Shape INT = of(value -> number(value).intValue(), Wire::integer);
    static final Shape LONG = of(value -> number(value).longValue(), Wire::longInteger);
    static final Shape FLOAT = of(value -> number(value).floatValue(), Wire::decimal);
    static final Shape DOUBLE = of(value -> number(value).doubleValue(), Wire::longDecimal);
    static final Shape NOT_NEGATIVE = decimal(0, Float.MAX_VALUE);
    static final Shape POSITIVE = decimal(Float.MIN_VALUE, Float.MAX_VALUE);
    static final Shape BOOL = of(value -> Nbt.flag(number(value).byteValue() != 0), Wire::flagValue);
    static final Shape UNSIGNED_BYTE = of(Shapes::unsignedByte, in -> (byte) in.varInt());
    static final Shape STRING = of(Shapes::string, Wire::string);
    static final Shape IDENTIFIER = of(Vocabulary::identifier, Wire::string);
    static final Shape COLOR = of(Shapes::color, Wire::integer);
    static final Shape UNIT = of(value -> Compound.EMPTY, in -> Compound.EMPTY);
    static final Shape COMPOUND = of(Shapes::compoundOrText, in -> compound(in.nbt()));
    static final Shape UUID = of(value -> numbers(value, 4), in ->
            new int[] {in.integer(), in.integer(), in.integer(), in.integer()});
    static final Shape POSITION = of(value -> numbers(value, 3), in -> {
        long packed = in.longInteger();
        return new int[] {(int) (packed >> 38), (int) (packed << 52 >> 52), (int) (packed << 26 >> 38)};
    });

    private static final int MAX_COLOR_CHANNEL = 255;

    private Shapes() {}

    static Shape of(UnaryOperator<Object> normalise, Function<Wire, Object> read) {
        return new Shape() {
            @Override
            public Object normalise(Object value) {
                return normalise.apply(value);
            }

            @Override
            public Object read(Wire in) {
                return read.apply(in);
            }
        };
    }

    /** A value of which the pack never holds a network form. */
    static Shape storedOnly(UnaryOperator<Object> normalise) {
        return of(normalise, in -> {
            throw new NbtException("the network form is not known");
        });
    }

    static Number number(Object value) {
        if (value instanceof Number number) {
            return number;
        }
        throw unexpected("a number", value);
    }

    private static Object unsignedByte(Object value) {
        return (byte) range(number(value).intValue() & (value instanceof Byte ? 0xFF : -1), 0, 255);
    }

    static Object string(Object value) {
        if (value instanceof String) {
            return value;
        }
        throw unexpected("text", value);
    }

    static Compound compound(Object value) {
        if (value instanceof Compound compound) {
            return compound;
        }
        throw unexpected("a compound", value);
    }

    private static Object compoundOrText(Object value) {
        return value instanceof String text ? Snbt.parseCompound(text) : compound(value);
    }

    static List<Object> elements(Object value) {
        List<Object> elements = Nbt.elements(value);
        if (elements == null) {
            throw unexpected("a list", value);
        }
        return elements;
    }

    private static Object numbers(Object value, int count) {
        List<Object> elements = elements(value);
        if (elements.size() != count) {
            throw unexpected(count + " numbers", value);
        }
        return elements.stream().mapToInt(element -> number(element).intValue()).toArray();
    }

    /** Also accepts a list of three or four parts between 0 and 1. */
    private static Object color(Object value) {
        List<Object> parts = Nbt.elements(value);
        if (parts == null) {
            return number(value).intValue();
        }
        if (parts.size() < 3 || parts.size() > 4) {
            throw unexpected("a colour", value);
        }
        int color = 0;
        for (int i = 0; i < 3; i++) {
            color = color << 8 | channel(parts.get(i));
        }
        return color | (parts.size() == 4 ? channel(parts.get(3)) : MAX_COLOR_CHANNEL) << 24;
    }

    private static int channel(Object part) {
        return (int) Math.floor(Math.clamp(number(part).floatValue(), 0f, 1f) * MAX_COLOR_CHANNEL);
    }

    private static int range(int number, int low, int high) {
        if (number < low || number > high) {
            throw new NbtException(number + " is not between " + low + " and " + high);
        }
        return number;
    }

    static Shape between(int low, int high) {
        return of(value -> range(number(value).intValue(), low, high), Wire::varInt);
    }

    static Shape atLeast(int low) {
        return between(low, Integer.MAX_VALUE);
    }

    static Shape decimal(float low, float high) {
        return of(value -> {
            float number = number(value).floatValue();
            if (!(number >= low && number <= high)) {
                throw new NbtException(number + " is not between " + low + " and " + high);
            }
            return number;
        }, Wire::decimal);
    }

    static Shape text(int limit) {
        return of(value -> {
            if (((String) string(value)).length() > limit) {
                throw new NbtException("text is longer than " + limit + " characters");
            }
            return value;
        }, Wire::string);
    }

    /** An enum that counts from zero. */
    static Shape names(String... names) {
        return coded(List.of(names), id -> id >= 0 && id < names.length ? names[id] : names[0]);
    }

    /** An enum with numbers of its own. */
    static Shape coded(Map<String, Integer> codes) {
        Map<Integer, String> names = new LinkedHashMap<>();
        codes.forEach((name, code) -> names.put(code, name));
        return coded(List.copyOf(codes.keySet()), names::get);
    }

    private static Shape coded(List<String> names, IntFunction<String> name) {
        return of(value -> {
            if (value instanceof String text && names.contains(text)) {
                return value;
            }
            throw unexpected("one of " + names, value);
        }, in -> name.apply(in.varInt()));
    }

    static Shape list(Shape element) {
        return list(element, Integer.MAX_VALUE);
    }

    private static Shape containing(Shape element, boolean named, Shape whole) {
        return new Shape() {
            @Override
            public Object normalise(Object value) {
                return whole.normalise(value);
            }

            @Override
            public Object read(Wire in) {
                return whole.read(in);
            }

            @Override
            public Shape element() {
                return element;
            }

            @Override
            public boolean isMap() {
                return named;
            }
        };
    }

    static Shape list(Shape element, int limit) {
        return containing(element, false, of(value -> {
            List<Object> elements = elements(value);
            if (elements.size() > limit) {
                throw new NbtException(elements.size() + " elements are more than " + limit);
            }
            return normaliseAll(element, elements);
        }, in -> readAll(element, in, in.count())));
    }

    static Shape fixed(Shape element, int count) {
        return of(value -> {
            List<Object> elements = elements(value);
            if (elements.size() != count) {
                throw unexpected("a list of " + count, value);
            }
            return normaliseAll(element, elements);
        }, in -> readAll(element, in, count));
    }

    /** A list that is written without brackets when it has a single element. */
    static Shape compact(Shape element) {
        return containing(element, false, of(value -> {
            List<Object> elements = Nbt.elements(value);
            return elements == null ? element.normalise(value) : single(normaliseAll(element, elements));
        }, in -> single(readAll(element, in, in.count()))));
    }

    static Object single(Object list) {
        List<Object> elements = Nbt.elements(list);
        return elements.size() == 1 ? elements.getFirst() : list;
    }

    private static Object normaliseAll(Shape element, List<Object> elements) {
        List<Object> result = new ArrayList<>(elements.size());
        for (Object value : elements) {
            result.add(element.normalise(value));
        }
        return Collections.unmodifiableList(result);
    }

    private static Object readAll(Shape element, Wire in, int count) {
        List<Object> result = new ArrayList<>(count);
        for (int i = 0; i < count; i++) {
            result.add(element.read(in));
        }
        return Collections.unmodifiableList(result);
    }

    static Shape map(Shape key, Shape element) {
        return containing(element, true, of(value -> {
            Map<String, Object> result = new LinkedHashMap<>();
            compound(value).forEach((name, entry) ->
                    result.put((String) key.normalise(name), within(name, () -> element.normalise(entry))));
            return Compound.owning(result);
        }, in -> {
            Map<String, Object> result = new LinkedHashMap<>();
            for (int left = in.count(); left > 0; left--) {
                result.put((String) key.read(in), element.read(in));
            }
            return Compound.owning(result);
        }));
    }

    interface Step {
        Object run();
    }

    /** Names the place of an error in a larger value. */
    static Object within(String place, Step step) {
        try {
            return step.run();
        } catch (NbtException e) {
            throw new NbtException(place + ": " + e.getMessage());
        }
    }

    /** One part of a record, in the order of the network form. */
    record Field(String name, Shape shape, Object fallback, boolean optional, boolean always) {}

    static Field required(String name, Shape shape) {
        return new Field(name, shape, null, false, false);
    }

    /** Left out on disk when it equals the fallback. */
    static Field defaulted(String name, Shape shape, Object fallback) {
        return new Field(name, shape, fallback instanceof Boolean flag ? Nbt.flag(flag) : fallback, false, false);
    }

    /** Written even when it equals the fallback. */
    static Field always(String name, Shape shape, Object fallback) {
        return new Field(name, shape, fallback instanceof Boolean flag ? Nbt.flag(flag) : fallback, false, true);
    }

    /** Announced by a flag in the network form. */
    static Field optional(String name, Shape shape) {
        return new Field(name, shape, null, true, false);
    }

    static Shape record(Field... fields) {
        return new Record(List.of(fields));
    }

    private record Record(List<Field> fields) implements Shape {
        @Override
        public Object normalise(Object value) {
            Compound given = compound(value);
            Map<String, Object> result = new LinkedHashMap<>();
            for (Field field : fields) {
                Object part = given.get(field.name);
                if (part != null) {
                    put(field, within(field.name, () -> field.shape.normalise(part)), result);
                } else if (field.always) {
                    result.put(field.name, field.fallback);
                } else if (field.fallback == null && !field.optional) {
                    throw new NbtException("field " + field.name + " is missing");
                }
            }
            return Compound.owning(result);
        }

        @Override
        public Object read(Wire in) {
            Map<String, Object> result = new LinkedHashMap<>();
            for (Field field : fields) {
                if (!field.optional || in.flag()) {
                    put(field, field.shape.read(in), result);
                }
            }
            return Compound.owning(result);
        }

        private static void put(Field field, Object value, Map<String, Object> result) {
            if (field.always || field.fallback == null || !Nbt.equal(value, field.fallback)) {
                result.put(field.name, value);
            }
        }

        private Field find(String name) {
            for (Field field : fields) {
                if (field.name.equals(name)) {
                    return field;
                }
            }
            return null;
        }

        @Override
        public Object fallback(String name) {
            Field field = find(name);
            return field == null ? null : field.fallback;
        }

        @Override
        public Shape field(String name) {
            Field field = find(name);
            return field == null ? null : field.shape;
        }
    }

    /** A record whose layout depends on its field "type". */
    static Shape tagged(Shape type, Map<String, Shape> layouts) {
        return new Shape() {
            @Override
            public Object normalise(Object value) {
                String name = (String) type.normalise(compound(value).get("type"));
                return ((Compound) layout(name).normalise(value)).with("type", name);
            }

            @Override
            public Object read(Wire in) {
                String name = (String) type.read(in);
                return ((Compound) layout(name).read(in)).with("type", name);
            }

            @Override
            public Shape layout(String name) {
                return layouts.get(name);
            }
        };
    }

    /** The same parts as another shape, but written or read in a way of its own. */
    static Shape like(Shape parts, UnaryOperator<Object> normalise, Function<Wire, Object> read) {
        return new Shape() {
            @Override
            public Object normalise(Object value) {
                return normalise.apply(value);
            }

            @Override
            public Object read(Wire in) {
                return read.apply(in);
            }

            @Override
            public Object fallback(String name) {
                return parts.fallback(name);
            }

            @Override
            public Shape field(String name) {
                return parts.field(name);
            }

            @Override
            public Shape element() {
                return parts.element();
            }

            @Override
            public boolean isMap() {
                return parts.isMap();
            }
        };
    }

    /** The bare value stands for a record that only has this field. */
    static Shape shorthand(String field, Shape record) {
        return like(record, value ->
                record.normalise(value instanceof String ? Compound.of(field, value) : value), record::read);
    }
}
