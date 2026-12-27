package gopher.value.block;

import com.google.common.base.CaseFormat;
import gopher.synth.MethodRef;
import gopher.value.data.EnumForms;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.reflect.ParameterizedType;
import java.util.Collection;
import java.util.HashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.TreeSet;
import java.util.function.Function;
import org.bukkit.Instrument;
import org.bukkit.Note;
import org.bukkit.block.BlockFace;

/** Bodies for the accessors of block data: getAge reads the property age, setHalf writes half. */
public final class PropertyAccess {
    private static final List<String> PREFIXES = List.of("get", "set", "is", "has", "can");
    private static final List<String> FACES = List.of("down", "up", "north", "south", "west", "east");

    /** Properties that do not have the name of their accessor. */
    private static final Map<String, List<String>> RENAMED = Map.of(
            "attached_face", List.of("face"),
            "faces", List.of("facing"),
            "axes", List.of("axis"),
            "vertical_directions", List.of("vertical_direction"),
            "record", List.of("has_record"),
            "book", List.of("has_book"),
            "segment_amount", List.of("segment_amount", "flower_amount"),
            "flower_amount", List.of("flower_amount", "segment_amount"));
    /** The upper half of a door is called upper, that of stairs top. */
    private static final Map<String, String> VALUES = Map.of("upper", "top", "lower", "bottom");

    private PropertyAccess() {}

    private interface Accessor {
        Object run(HostBlockData data, Object[] arguments);
    }

    public static MethodHandle bind(MethodRef ref) throws ReflectiveOperationException {
        Accessor accessor = accessor(ref);
        MethodHandle handle = MethodHandles.lookup().findVirtual(Accessor.class, "run",
                MethodType.methodType(Object.class, HostBlockData.class, Object[].class)).bindTo(accessor);
        return handle.asType(MethodType.methodType(Object.class, Object.class, Object[].class));
    }

    private static Accessor accessor(MethodRef ref) throws ReflectiveOperationException {
        String prefix = PREFIXES.stream().filter(ref.name()::startsWith).findFirst()
                .orElseThrow(() -> new UnsupportedOperationException("Gopher does not implement " + ref + " yet"));
        String name = CaseFormat.UPPER_CAMEL.to(CaseFormat.LOWER_UNDERSCORE, ref.name().substring(prefix.length()));
        boolean writes = prefix.equals("set");
        Class<?>[] parameters = ref.type().parameterArray();
        if (parameters.length == (writes ? 2 : 1)) {
            return parameters[0] == int.class ? numbered(name, writes, ref.returnType())
                    : perFace(writes, ref.returnType());
        }
        if (writes) {
            return (data, arguments) -> {
                data.set(propertyOf(data, name), text(data.kind(), propertyOf(data, name), arguments[0]));
                return null;
            };
        }
        if (Collection.class.isAssignableFrom(ref.returnType())) {
            return set(ref, name);
        }
        if (name.startsWith("maximum_") || name.startsWith("minimum_")) {
            return bound(name.substring("maximum_".length()), name.startsWith("maximum_"));
        }
        Function<String, Object> reader = reader(ref.returnType());
        return (data, arguments) -> reader.apply(data.get(propertyOf(data, name)));
    }

    private static String propertyOf(HostBlockData data, String name) {
        for (String candidate : RENAMED.getOrDefault(name, List.of(name))) {
            if (data.kind().property(candidate) != null) {
                return candidate;
            }
        }
        return name;
    }

    /** Methods such as hasBottle(1), whose properties are called has_bottle_1 or slot_1_occupied. */
    private static Accessor numbered(String name, boolean writes, Class<?> type) {
        Function<String, Object> reader = writes ? null : reader(type);
        return (data, arguments) -> {
            String property = numberedProperty(name, (Integer) arguments[0]);
            if (data.kind().property(property) == null) {
                throw new IllegalArgumentException(data.kind() + " has no " + name + " " + arguments[0]);
            }
            if (writes) {
                data.set(property, arguments[1].toString());
                return null;
            }
            return reader.apply(data.get(property));
        };
    }

    private static String numberedProperty(String name, int number) {
        return name.equals("slot_occupied") ? "slot_" + number + "_occupied" : "has_" + name + "_" + number;
    }

    /** Methods such as hasFace(NORTH), whose properties have the names of faces. */
    private static Accessor perFace(boolean writes, Class<?> type) {
        Function<String, Object> reader = writes ? null : reader(type);
        return (data, arguments) -> {
            String property = ((BlockFace) arguments[0]).name().toLowerCase(Locale.ROOT);
            if (data.kind().property(property) == null) {
                throw new IllegalArgumentException(data.kind() + " has no face " + arguments[0]);
            }
            if (writes) {
                data.set(property, arguments[1].toString().toLowerCase(Locale.ROOT));
                return null;
            }
            return reader.apply(data.get(property));
        };
    }

    private static Accessor bound(String name, boolean maximum) {
        return (data, arguments) -> {
            if (name.equals("bottles") || name.equals("occupied_slots")) {
                return numbers(data, name, false).size();
            }
            List<String> values = data.kind().require(propertyOf(data, name)).values();
            return Integer.valueOf(maximum ? values.getLast() : values.getFirst());
        };
    }

    private static Accessor set(MethodRef ref, String name) throws ReflectiveOperationException {
        ParameterizedType type = (ParameterizedType) Class.forName(ref.owner(), false,
                PropertyAccess.class.getClassLoader()).getMethod(ref.name()).getGenericReturnType();
        Class<?> element = (Class<?>) type.getActualTypeArguments()[0];
        if (element == Integer.class) {
            return (data, arguments) -> numbers(data, name, true);
        }
        Function<String, Object> reader = reader(element);
        return (data, arguments) -> {
            boolean ownFaces = name.equals("allowed_faces")
                    || name.equals("faces") && data.kind().property("facing") == null;
            Set<Object> result = new LinkedHashSet<>();
            if (ownFaces) {
                for (String face : FACES) {
                    if (data.kind().property(face) != null && (name.equals("allowed_faces") || isTrue(data, face))) {
                        result.add(reader.apply(face));
                    }
                }
            } else {
                String property = name.equals("shapes") ? "shape" : propertyOf(data, name);
                data.kind().require(property).values().forEach(value -> result.add(reader.apply(value)));
            }
            return Set.copyOf(result);
        };
    }

    private static boolean isTrue(HostBlockData data, String property) {
        return data.get(property).equals("true");
    }

    private static Set<Integer> numbers(HostBlockData data, String name, boolean onlyTrue) {
        Set<Integer> numbers = new TreeSet<>();
        String singular = name.equals("bottles") ? "bottle" : "slot_occupied";
        for (int i = 0; data.kind().property(numberedProperty(singular, i)) != null; i++) {
            if (!onlyTrue || isTrue(data, numberedProperty(singular, i))) {
                numbers.add(i);
            }
        }
        return numbers;
    }

    /** Turns the text of a property into the type of an accessor. Constants are looked up only once. */
    @SuppressWarnings("deprecation")
    private static Function<String, Object> reader(Class<?> type) {
        if (type == boolean.class) {
            return text -> text.equals("true");
        }
        if (type == int.class) {
            return Integer::valueOf;
        }
        if (type == Note.class) {
            return text -> new Note(Integer.parseInt(text));
        }
        if (type == Instrument.class) {
            return text -> EnumForms.find(Instrument.class, text);
        }
        Map<String, Object> constants = new HashMap<>();
        for (Object constant : type.getEnumConstants()) {
            constants.put(EnumForms.stored((Enum<?>) constant), constant);
        }
        VALUES.forEach((text, name) -> constants.putIfAbsent(text, constants.get(name)));
        if (type == BlockFace.class) {
            Rotations.byNumber().forEach(constants::put);
        }
        return text -> {
            Object constant = constants.get(text);
            if (constant == null) {
                throw new IllegalStateException(type.getSimpleName() + " has no constant for " + text);
            }
            return constant;
        };
    }

    /** The value of the property that stands for a constant of the API. */
    @SuppressWarnings("deprecation")
    private static String text(BlockKind kind, String property, Object value) {
        List<String> allowed = kind.require(property).values();
        if (value instanceof Note note) {
            return Byte.toString(note.getId());
        }
        if (value instanceof BlockFace face && Character.isDigit(allowed.getFirst().charAt(0))) {
            return Integer.toString(Rotations.number(face));
        }
        if (value instanceof Instrument instrument) {
            return EnumForms.stored(instrument);
        }
        String text = value instanceof Enum<?> constant ? EnumForms.stored(constant) : value.toString();
        return allowed.stream().filter(name -> text.equals(VALUES.get(name))).findFirst().orElse(text);
    }
}
