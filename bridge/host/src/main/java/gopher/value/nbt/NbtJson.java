package gopher.value.nbt;

import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonPrimitive;
import java.math.BigDecimal;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;

/** Conversion between NBT and JSON. JSON knows neither the kinds of numbers nor numeric arrays. */
public final class NbtJson {
    private NbtJson() {}

    /** Booleans become bytes, whole numbers integers where they fit, and lists of numbers arrays. */
    public static Object fromJson(JsonElement json) {
        return switch (json) {
            case JsonObject object -> {
                Compound.Builder compound = Compound.builder();
                object.entrySet().forEach(entry -> {
                    if (!entry.getValue().isJsonNull()) {
                        compound.put(entry.getKey(), fromJson(entry.getValue()));
                    }
                });
                yield compound.build();
            }
            case JsonArray array -> {
                List<Object> list = new ArrayList<>(array.size());
                array.forEach(element -> list.add(fromJson(element)));
                yield Collections.unmodifiableList(list);
            }
            case JsonPrimitive primitive when primitive.isBoolean() -> Nbt.flag(primitive.getAsBoolean());
            case JsonPrimitive primitive when primitive.isNumber() -> number(primitive.getAsBigDecimal());
            case JsonPrimitive primitive -> primitive.getAsString();
            default -> throw new NbtException("NBT has no null");
        };
    }

    private static Object number(BigDecimal number) {
        try {
            long whole = number.longValueExact();
            return whole == (int) whole ? (Object) (int) whole : (Object) whole;
        } catch (ArithmeticException e) {
            return number.doubleValue();
        }
    }

    /** Bytes stay numbers, because NBT does not say which of them are booleans. */
    public static JsonElement toJson(Object value) {
        return toJson(value, false);
    }

    public static JsonElement toJson(Object value, boolean bytesAreFlags) {
        return switch (value) {
            case String text -> new JsonPrimitive(text);
            case Byte flag when bytesAreFlags -> new JsonPrimitive(flag != 0);
            case Number number -> new JsonPrimitive(number);
            case Compound compound -> {
                JsonObject object = new JsonObject();
                compound.forEach((key, element) -> object.add(key, toJson(element, bytesAreFlags)));
                yield object;
            }
            default -> {
                List<Object> elements = Nbt.elements(value);
                JsonArray array = new JsonArray(elements.size());
                elements.forEach(element -> array.add(toJson(element, bytesAreFlags)));
                yield array;
            }
        };
    }
}
