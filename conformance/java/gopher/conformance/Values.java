package gopher.conformance;

import java.lang.reflect.Array;
import java.lang.reflect.Field;
import java.lang.reflect.Modifier;
import java.time.Instant;
import java.util.ArrayList;
import java.util.BitSet;
import java.util.IdentityHashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.OptionalInt;
import java.util.UUID;
import java.util.zip.CRC32;

/** Turns decoded packets into plain values, so that another program can compare them with what it meant to send. */
final class Values {
    private static final int MAX_DEPTH = 12;
    private static final int LONGEST_ARRAY = 64;

    private final Map<Object, String> names = new IdentityHashMap<>();
    private final Class<?> component = Reflect.game("network.chat.Component");
    private final Class<?> holder = Reflect.game("core.Holder");
    private final Class<?> state = Reflect.game("world.level.block.state.BlockState");
    private final Class<?> block = Reflect.game("world.level.block.Block");
    private final Class<?> resourceKey = Reflect.game("resources.ResourceKey");
    private final Class<?> identifier = Reflect.game("resources.Identifier");
    private final Class<?> tag = Reflect.game("nbt.Tag");
    private final Class<?> pair = Reflect.external("com.mojang.datafixers.util.Pair");

    Values() {
        Object root = Reflect.constant(Reflect.game("core.registries.BuiltInRegistries"), "REGISTRY");
        for (Object registry : (Iterable<?>) root) {
            for (Object value : (Iterable<?>) registry) {
                names.putIfAbsent(value, String.valueOf(Reflect.call(registry, "getKey", value)));
            }
        }
    }

    Object plain(Object value) {
        return plain(value, 0);
    }

    private Object plain(Object value, int depth) {
        if (value == null || value instanceof Number || value instanceof Boolean || value instanceof String) {
            return value;
        }
        if (names.containsKey(value)) {
            return names.get(value);
        }
        if (depth > MAX_DEPTH) {
            return "...";
        }
        return switch (value) {
            case Enum<?> constant -> constant.name();
            case UUID id -> id.toString();
            case Optional<?> optional -> plain(optional.orElse(null), depth);
            case OptionalInt optional -> optional.isPresent() ? optional.getAsInt() : null;
            case BitSet bits -> bits.toString();
            case Instant time -> time.toEpochMilli();
            case Map<?, ?> map -> entries(map, depth);
            case Iterable<?> list -> elements(list, depth);
            default -> special(value, depth);
        };
    }

    private Object special(Object value, int depth) {
        if (component.isInstance(value)) {
            return Reflect.call(value, "getString");
        }
        if (state.isInstance(value)) {
            return Reflect.callStatic(block, "getId", value);
        }
        if (holder.isInstance(value)) {
            Optional<?> key = (Optional<?>) Reflect.call(value, "unwrapKey");
            return key.isPresent() ? plain(key.get(), depth) : plain(Reflect.call(value, "value"), depth + 1);
        }
        if (resourceKey.isInstance(value)) {
            return Reflect.call(value, "identifier").toString();
        }
        if (identifier.isInstance(value) || tag.isInstance(value)) {
            return value.toString();
        }
        if (value.getClass().isArray()) {
            return array(value, depth);
        }
        if (pair.isInstance(value)) {
            return List.of(plain(Reflect.call(value, "getFirst"), depth + 1), plain(Reflect.call(value, "getSecond"), depth + 1));
        }
        if (value.getClass().isHidden() || !value.getClass().getName().startsWith("net.minecraft.")) {
            return value.getClass().getSimpleName();
        }
        return fields(value, depth);
    }

    private Object fields(Object value, int depth) {
        Map<String, Object> out = new LinkedHashMap<>();
        for (Class<?> type = value.getClass(); type != Object.class; type = type.getSuperclass()) {
            for (Field field : type.getDeclaredFields()) {
                if (!Modifier.isStatic(field.getModifiers())) {
                    out.putIfAbsent(field.getName(), plain(Reflect.read(field, value), depth + 1));
                }
            }
        }
        return out;
    }

    private Object entries(Map<?, ?> map, int depth) {
        Map<String, Object> out = new LinkedHashMap<>();
        map.forEach((key, value) -> out.put(Json.write(plain(key, depth + 1)).replaceAll("^\"|\"$", ""), plain(value, depth + 1)));
        return out;
    }

    private Object elements(Iterable<?> list, int depth) {
        List<Object> out = new ArrayList<>();
        list.forEach(element -> out.add(plain(element, depth + 1)));
        return out;
    }

    private Object array(Object array, int depth) {
        int length = Array.getLength(array);
        if (array instanceof byte[] bytes && length > LONGEST_ARRAY) {
            CRC32 sum = new CRC32();
            sum.update(bytes);
            return Map.of("length", length, "crc32", sum.getValue());
        }
        List<Object> out = new ArrayList<>();
        for (int i = 0; i < length; i++) {
            out.add(plain(Array.get(array, i), depth + 1));
        }
        return out;
    }
}
