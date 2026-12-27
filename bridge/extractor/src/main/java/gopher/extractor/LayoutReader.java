package gopher.extractor;

import static gopher.extractor.Reflect.asInt;
import static gopher.extractor.Reflect.game;
import static gopher.extractor.Reflect.get;
import static gopher.extractor.Reflect.hasField;
import static gopher.extractor.Reflect.read;
import static gopher.extractor.Reflect.simpleName;

import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Comparator;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;
import java.util.function.Function;
import java.util.function.IntFunction;
import java.util.function.Supplier;
import java.util.function.ToIntFunction;
import java.util.stream.Collectors;

/** Turns the object graph of a stream codec into text that changes when the byte layout changes. */
final class LayoutReader {
    private static final String RECURSIVE = "recursive";
    /** Particles have rows of their own, so messages that carry one do not repeat all of them. */
    private static final String PARTICLE_DISPATCH = "dispatch<id(particle_type)>";
    private static final String REJECTED = "rejected";
    private static final int HIGHEST_FIRST_ID = 16;
    private static final Set<String> LIMITED_FACTORIES = Set.of("stringUtf8", "byteArray");

    private final Game game;
    private final Pack pack;
    private final WriterCode writerCode = new WriterCode(this);
    private final Class<?> codecType = game("network.codec.StreamCodec");
    private final Class<?> basicCodecs = game("network.codec.ByteBufCodecs");
    private final Map<Object, String> finished = new IdentityHashMap<>();
    private final Set<Object> open = Collections.newSetFromMap(new IdentityHashMap<>());
    private final TreeMap<String, TreeMap<Integer, String>> numberedEnums = new TreeMap<>();
    private int cuts;

    LayoutReader(Game game, Pack pack) {
        this.game = game;
        this.pack = pack;
    }

    /** Enums that codecs map to explicit numbers, collected while layouts are read. */
    TreeMap<String, TreeMap<Integer, String>> numberedEnums() {
        return numberedEnums;
    }

    String describe(Object codec) {
        if (codec == null) {
            return "nothing";
        }
        String known = finished.get(codec);
        if (known != null) {
            return known;
        }
        if (!open.add(codec)) {
            cuts++;
            return RECURSIVE;
        }
        int cutsBefore = cuts;
        try {
            String text = layoutOf(codec);
            if (cuts == cutsBefore) {
                finished.put(codec, text);
            }
            return text;
        } finally {
            open.remove(codec);
        }
    }

    int cuts() {
        return cuts;
    }

    String cut() {
        cuts++;
        return RECURSIVE;
    }

    private String layoutOf(Object codec) {
        Class<?> type = codec.getClass();
        Class<?> owner = type.getEnclosingClass();
        String factory = factory(codec);
        String constant = ConstantNames.of(basicCodecs, codec);
        if (!constant.isEmpty() && !LIMITED_FACTORIES.contains(factory)) {
            return constant;
        }
        if (type.getSimpleName().equals("EnumStreamCodec")) {
            return enumeration(get(codec, "delegate"));
        }
        String text = null;
        if (owner == codecType) {
            text = combined(codec, factory);
        } else if (owner == basicCodecs) {
            text = basic(codec, factory);
        } else if (owner != null && owner.getSimpleName().equals("CustomPacketPayload")) {
            text = "payload";
        }
        return text != null ? text : handwritten(codec);
    }

    private static String factory(Object codec) {
        Method method = codec.getClass().getEnclosingMethod();
        return method == null ? "" : method.getName();
    }

    private String combined(Object codec, String factory) {
        return switch (factory) {
            case "composite" -> "{" + innerLayouts(codec) + "}";
            case "unit" -> "unit";
            case "map", "cast", "mapStream" -> describe(get(codec, "this$0"));
            case "dispatch" -> dispatch(codec);
            case "recursive" -> describe(((Supplier<?>) captured(codec, Supplier.class)).get());
            case "of", "ofMember" -> writerCode.allOf(lambdaOwner(codec));
            default -> null;
        };
    }

    private String basic(Object codec, String factory) {
        return switch (factory) {
            case "stringUtf8" -> "utf8(" + get(codec, "val$maxStringLength") + ")";
            case "byteArray" -> "bytes(" + get(codec, "val$maxSize") + ")";
            case "fixedSizeByteArray" -> "bytes[" + get(codec, "val$size") + "]";
            case "fixedBitSet" -> "bits[" + get(codec, "val$size") + "]";
            case "collection" -> "list" + limit(codec) + "<" + describe(get(codec, "val$elementCodec")) + ">";
            case "fixedSizeCollection" -> "list[" + get(codec, "val$size") + "]<" + describe(get(codec, "val$elementCodec")) + ">";
            case "map" -> "map" + limit(codec) + "<" + describe(get(codec, "val$keyCodec")) + " " + describe(get(codec, "val$valueCodec")) + ">";
            case "optional" -> "optional<" + describe(get(codec, "val$original")) + ">";
            case "either" -> "either<" + describe(get(codec, "val$leftCodec")) + " " + describe(get(codec, "val$rightCodec")) + ">";
            case "idMapper" -> enumeration(codec);
            case "registry", "holderRegistry" -> "id(" + registryOf(codec) + ")";
            case "holder" -> "holder(" + registryOf(codec) + ")<" + describe(get(codec, "val$directCodec")) + ">";
            case "holderSet" -> "holders(" + registryOf(codec) + ")";
            case "tagCodec" -> "nbt";
            case "optionalTagCodec" -> "optional_nbt";
            case "fromCodec", "fromCodecWithRegistries" -> "nbt_value";
            case "lengthPrefixed" -> "sized(" + get(codec, "val$maxSize") + ")<" + describe(get(codec, "val$original")) + ">";
            default -> null;
        };
    }

    private static String limit(Object codec) {
        Object max = get(codec, "val$maxSize");
        return max.equals(Integer.MAX_VALUE) ? "" : "(" + max + ")";
    }

    private static String registryOf(Object codec) {
        return Game.keyName(get(codec, "val$registryKey"));
    }

    private String handwritten(Object codec) {
        String inner = innerLayouts(codec);
        String code = writerCode.allOf(codec.getClass());
        return inner.isEmpty() ? code : code + " with {" + inner + "}";
    }

    private String innerLayouts(Object codec) {
        List<Field> fields = new ArrayList<>(List.of(codec.getClass().getDeclaredFields()));
        fields.sort(Comparator.comparingInt(LayoutReader::parameterNumber));
        return fields.stream()
            .filter(f -> !Reflect.isStatic(f.getModifiers()))
            .map(f -> read(f, codec))
            .filter(codecType::isInstance)
            .map(this::describe)
            .collect(Collectors.joining(" "));
    }

    private static int parameterNumber(Field field) {
        String digits = field.getName().replaceAll("\\D", "");
        return digits.isEmpty() ? Integer.MAX_VALUE : Integer.parseInt(digits);
    }

    private static Object captured(Object holder, Class<?> type) {
        for (Field field : holder.getClass().getDeclaredFields()) {
            Object value = read(field, holder);
            if (type.isInstance(value)) {
                return value;
            }
        }
        throw new Reflect.Missing(type.getSimpleName() + " in " + holder.getClass().getName());
    }

    private static Class<?> lambdaOwner(Object codec) {
        for (Field field : codec.getClass().getDeclaredFields()) {
            Object value = read(field, codec);
            String name = value == null ? "" : value.getClass().getName();
            int lambda = name.indexOf("$$Lambda");
            if (lambda > 0) {
                return Reflect.external(name.substring(0, lambda));
            }
        }
        throw new Reflect.Missing("writer of " + codec.getClass().getName());
    }

    /** The codec below any mapping, which decides how its values are numbered. */
    private Object unmapped(Object codec) {
        Object base = codec;
        while (base.getClass().getEnclosingClass() == codecType && hasField(base.getClass(), "this$0")) {
            base = get(base, "this$0");
        }
        return base.getClass().getSimpleName().equals("EnumStreamCodec") ? get(base, "delegate") : base;
    }

    @SuppressWarnings("unchecked")
    private String dispatch(Object codec) {
        Object key = unmapped(get(codec, "this$0"));
        String keyText = "dispatch<" + describe(key) + ">";
        if (keyText.equals(PARTICLE_DISPATCH)) {
            return keyText;
        }
        Function<Object, Object> codecFor = (Function<Object, Object>) captured(codec, "val$codec", Function.class);
        TreeMap<String, String> cases = new TreeMap<>();
        keys(key).forEach((name, value) -> cases.put(name, caseLayout(codecFor, value)));
        return keyText + cases;
    }

    @SuppressWarnings("unchecked")
    private Map<String, Object> keys(Object keyCodec) {
        Object codec = unmapped(keyCodec);
        TreeMap<String, Object> out = new TreeMap<>();
        if (hasField(codec.getClass(), "val$registryKey")) {
            Object registry = game.registry(registryOf(codec));
            Game.values(registry).forEach(value -> out.put(Game.name(registry, value), value));
        } else if (hasField(codec.getClass(), "val$leftCodec")) {
            keys(get(codec, "val$leftCodec")).forEach((name, value) -> out.put("left " + name, value));
            keys(get(codec, "val$rightCodec")).forEach((name, value) -> out.put("right " + name, value));
        } else if (hasField(codec.getClass(), "val$byId") && sample((IntFunction<Object>) get(codec, "val$byId")) instanceof Enum<?> sample) {
            for (Enum<?> constant : sample.getDeclaringClass().getEnumConstants()) {
                out.put(constant.name(), constant);
            }
        } else {
            pack.warn("dispatch codec with an unknown key: " + describe(keyCodec));
        }
        return out;
    }

    private String caseLayout(Function<Object, Object> codecFor, Object value) {
        Object codec;
        try {
            codec = codecFor.apply(value);
        } catch (NullPointerException e) {
            return "nothing";
        } catch (ClassCastException e) {
            return "converted";
        }
        return describe(codec);
    }

    private static Object captured(Object holder, String preferred, Class<?> type) {
        return hasField(holder.getClass(), preferred) ? get(holder, preferred) : captured(holder, type);
    }

    @SuppressWarnings("unchecked")
    private String enumeration(Object mapper) {
        IntFunction<Object> byId = (IntFunction<Object>) get(mapper, "val$byId");
        ToIntFunction<Object> toId = (ToIntFunction<Object>) get(mapper, "val$toId");
        if (!(sample(byId) instanceof Enum<?> sample)) {
            return "number(" + simpleName(sample(byId).getClass()) + ")";
        }
        TreeMap<Integer, String> names = new TreeMap<>();
        for (Object constant : sample.getDeclaringClass().getEnumConstants()) {
            names.put(asInt(toId.applyAsInt(constant)), ((Enum<?>) constant).name());
        }
        numberedEnums.put(simpleName(sample.getDeclaringClass()), names);
        return "enum" + names + "/" + outOfRange(byId, names);
    }

    private static Object sample(IntFunction<Object> byId) {
        for (int id = 0; id < HIGHEST_FIRST_ID; id++) {
            Object value = lookUp(byId, id);
            if (value != REJECTED && value != null) {
                return value;
            }
        }
        throw new Reflect.Missing("values of a numbered codec");
    }

    private static Object lookUp(IntFunction<Object> byId, int id) {
        try {
            return byId.apply(id);
        } catch (RuntimeException e) {
            return REJECTED;
        }
    }

    /** What the game reads for a number that no constant has. */
    private static String outOfRange(IntFunction<Object> byId, TreeMap<Integer, String> names) {
        Object first = lookUp(byId, names.firstKey());
        Object last = lookUp(byId, names.lastKey());
        Object below = lookUp(byId, names.firstKey() - 1);
        Object above = lookUp(byId, names.lastKey() + 1);
        if (names.size() > 1 && below == last && above == first) {
            return "wrap";
        }
        if (names.size() > 1 && below == first && above == last) {
            return "clamp";
        }
        return above + "";
    }
}
