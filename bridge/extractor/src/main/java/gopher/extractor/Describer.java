package gopher.extractor;

import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.invoke;
import static gopher.extractor.Reflect.read;

import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.lang.reflect.RecordComponent;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.OptionalDouble;
import java.util.OptionalInt;
import java.util.TreeMap;

/** Renders game objects as JSON text as far as they are data. */
final class Describer {
    private static final int FIELD_DEPTH = 3;

    private final Game game;

    Describer(Game game) {
        this.game = game;
    }

    /** Null for objects that are behaviour, such as lambdas, and for data nested deeper than {@code depth}. */
    String describe(Object value, int depth) {
        if (game.holderType.isInstance(value)) {
            String id = Game.holderId(value);
            return id != null ? Json.quote(id) : describe(Game.holderValue(value), depth);
        }
        String scalar = scalar(value, depth);
        if (scalar != null || depth <= 0) {
            return scalar;
        }
        return switch (value) {
            case Collection<?> c -> list(c, depth);
            case Map<?, ?> m -> map(m, depth);
            case Record r -> record(r, depth);
            default -> null;
        };
    }

    private String scalar(Object value, int depth) {
        switch (value) {
            case null:
                return "null";
            case Boolean b:
                return b.toString();
            case Number n:
                return Double.isFinite(n.doubleValue()) ? n.toString() : Json.quote(n.toString());
            case String s:
                return Json.quote(s);
            case Enum<?> e:
                return Json.quote(Game.enumName(e));
            case Optional<?> o:
                return o.isPresent() ? describe(o.get(), depth) : "null";
            case OptionalInt o:
                return o.isPresent() ? Integer.toString(o.getAsInt()) : "null";
            case OptionalDouble o:
                return o.isPresent() ? Double.toString(o.getAsDouble()) : "null";
            default:
        }
        String id = game.keyOf(value);
        if (id != null) {
            return Json.quote(id);
        }
        if (game.keyType.isInstance(value)) {
            return Json.quote(Game.keyId(value));
        }
        if (game.identifierType.isInstance(value)) {
            return Json.quote(value.toString());
        }
        if (game.tagType.isInstance(value)) {
            return Json.quote("#" + call(value, "location"));
        }
        return game.stateType.isInstance(value) ? Integer.toString(game.stateId(value)) : null;
    }

    private String list(Collection<?> values, int depth) {
        List<String> parts = new ArrayList<>();
        for (Object value : values) {
            String text = describe(value, depth - 1);
            if (text == null) {
                return null;
            }
            parts.add(text);
        }
        return "[" + String.join(",", parts) + "]";
    }

    private String map(Map<?, ?> values, int depth) {
        List<String> parts = new ArrayList<>();
        for (Map.Entry<?, ?> entry : values.entrySet()) {
            String key = describe(entry.getKey(), 0);
            String value = describe(entry.getValue(), depth - 1);
            if (key == null || value == null) {
                return null;
            }
            parts.add((key.startsWith("\"") ? key : Json.quote(key)) + ":" + value);
        }
        parts.sort(null);
        return "{" + String.join(",", parts) + "}";
    }

    private String record(Record value, int depth) {
        List<String> parts = new ArrayList<>();
        for (RecordComponent component : value.getClass().getRecordComponents()) {
            Method accessor = component.getAccessor();
            accessor.setAccessible(true);
            String text = describe(invoke(accessor, value), depth - 1);
            if (text != null) {
                parts.add(Json.quote(component.getName()) + ":" + text);
            }
        }
        return "{" + String.join(",", parts) + "}";
    }

    /** Fields declared below {@code base} in the class hierarchy: the constructor parameters that specialise an object. */
    String fieldsBelow(Object value, Class<?> base) {
        TreeMap<String, String> out = new TreeMap<>();
        for (Class<?> type = value.getClass(); type != null && type != base && type != Object.class; type = type.getSuperclass()) {
            for (Field field : type.getDeclaredFields()) {
                if (Reflect.isStatic(field.getModifiers()) || field.isSynthetic()) {
                    continue;
                }
                String text = fieldText(field, value);
                if (text != null && !text.equals("null")) {
                    out.putIfAbsent(field.getName(), text);
                }
            }
        }
        if (out.isEmpty()) {
            return "";
        }
        List<String> parts = new ArrayList<>();
        out.forEach((name, text) -> parts.add(Json.quote(name) + ":" + text));
        return "{" + String.join(",", parts) + "}";
    }

    private String fieldText(Field field, Object value) {
        try {
            return describe(read(field, value), FIELD_DEPTH);
        } catch (RuntimeException e) {
            return null;
        }
    }
}
