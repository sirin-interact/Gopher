package gopher.extractor;

import static gopher.extractor.Reflect.asBool;
import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.callStatic;
import static gopher.extractor.Reflect.external;
import static gopher.extractor.Reflect.getStatic;

import java.math.BigDecimal;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.TreeMap;

/** JSON documents as plain maps, lists and scalars with a canonical text form. */
final class Json {
    private Json() {
    }

    static String quote(String text) {
        StringBuilder out = new StringBuilder(text.length() + 2).append('"');
        for (int i = 0; i < text.length(); i++) {
            char c = text.charAt(i);
            if (c == '"' || c == '\\') {
                out.append('\\').append(c);
            } else if (c < 0x20) {
                out.append(String.format("\\u%04x", (int) c));
            } else {
                out.append(c);
            }
        }
        return out.append('"').toString();
    }

    /** Builds an object from alternating names and values; null values are left out. */
    static Map<String, Object> object(Object... namesAndValues) {
        TreeMap<String, Object> out = new TreeMap<>();
        for (int i = 0; i < namesAndValues.length; i += 2) {
            if (namesAndValues[i + 1] != null) {
                out.put((String) namesAndValues[i], namesAndValues[i + 1]);
            }
        }
        return out;
    }

    static String text(Object value) {
        return switch (value) {
            case null -> "null";
            case String s -> quote(s);
            case Float f -> number(new BigDecimal(f.toString()));
            case BigDecimal d -> number(d);
            case Map<?, ?> m -> {
                List<String> members = new ArrayList<>();
                m.forEach((k, v) -> members.add(quote((String) k) + ":" + text(v)));
                yield "{" + String.join(",", members) + "}";
            }
            case Collection<?> c -> "[" + String.join(",", c.stream().map(Json::text).toList()) + "]";
            default -> value.toString();
        };
    }

    private static String number(BigDecimal value) {
        return value.stripTrailingZeros().toPlainString();
    }

    static Object parse(String text) {
        return callStatic(external("com.google.gson.JsonParser"), "parseString", text);
    }

    static Object operations(Game game) {
        return call(game.access, "createSerializationContext", getStatic(external("com.mojang.serialization.JsonOps"), "INSTANCE"));
    }

    static Object result(Object dataResult) {
        return ((Optional<?>) call(dataResult, "result")).orElseThrow(() -> new IllegalStateException(dataResult.toString()));
    }

    static Map<?, ?> encode(Game game, Object codec, Object value) {
        return (Map<?, ?>) plain(result(call(codec, "encodeStart", operations(game), value)));
    }

    private static Object plain(Object element) {
        if (asBool(call(element, "isJsonNull"))) {
            return null;
        }
        if (asBool(call(element, "isJsonObject"))) {
            TreeMap<String, Object> out = new TreeMap<>();
            for (Object entry : (Set<?>) call(element, "entrySet")) {
                Map.Entry<?, ?> e = (Map.Entry<?, ?>) entry;
                out.put((String) e.getKey(), plain(e.getValue()));
            }
            return out;
        }
        if (asBool(call(element, "isJsonArray"))) {
            List<Object> out = new ArrayList<>();
            ((Iterable<?>) element).forEach(e -> out.add(plain(e)));
            return out;
        }
        if (asBool(call(element, "isBoolean"))) {
            return call(element, "getAsBoolean");
        }
        String text = (String) call(element, "getAsString");
        return asBool(call(element, "isString")) ? text : new BigDecimal(text);
    }
}
