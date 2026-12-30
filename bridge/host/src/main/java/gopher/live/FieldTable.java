package gopher.live;

import gopher.synth.MethodRef;
import gopher.value.block.BlockForms;
import gopher.value.data.Forms;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.text.Texts;
import io.papermc.paper.registry.RegistryAccess;
import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStreamReader;
import java.io.UncheckedIOException;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import net.kyori.adventure.text.Component;
import org.bukkit.Color;
import org.bukkit.DyeColor;
import org.bukkit.Keyed;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.block.data.BlockData;
import org.bukkit.inventory.ItemStack;

/** Getters and setters that are nothing but one field of the core. A resource lists them by type and name. */
public final class FieldTable {
    private static final List<String> VERBS = List.of("get", "set", "is", "has", "can", "does");
    private static final int NO_DYE = 16;
    private static final int NO_COLOR = -1;

    /** How the core stores the property. The mask only counts for single bits. */
    private record Property(String field, String form, int mask, Class<?> type) {
        private Property of(Class<?> javaType) {
            return new Property(field, form, mask, javaType);
        }

        Object get(Object self) {
            Object stored = ((Fields) self).field(field);
            Object known = stored instanceof Compound absent && absent.isEmpty() ? null : stored;
            int number = known instanceof Number value ? value.intValue() : 0;
            return switch (form) {
                case "flag" -> number != 0;
                case "number" -> known instanceof Number ? known : 0;
                case "bit" -> (number & mask) != 0;
                case "unset" -> (number & mask) == 0;
                case "enum" -> constant(number);
                case "dye" -> number >= NO_DYE ? null : DyeColor.values()[number];
                case "color" -> number == NO_COLOR ? null : Color.fromARGB(number);
                case "key" -> known == null ? null : registry().get(NamespacedKey.fromString((String) known));
                case "block" -> known == null ? null : BlockForms.of(number);
                case "item" -> known == null ? ItemStack.empty() : Stacks.fromForeign((Compound) known);
                case "text" -> known == null ? Component.empty() : Texts.fromNbt(known);
                case "string" -> known == null ? "" : known;
                default -> throw new IllegalStateException("unknown form " + form);
            };
        }

        private Object constant(int number) {
            Object[] constants = type.getEnumConstants();
            return constants[number >= 0 && number < constants.length ? number : 0];
        }

        @SuppressWarnings("unchecked")
        private Registry<Keyed> registry() {
            return RegistryAccess.registryAccess().getRegistry((Class<Keyed>) type);
        }

        void set(Object self, Object value) {
            Fields owner = (Fields) self;
            owner.field(field, switch (form) {
                case "bit", "unset" -> {
                    int others = owner.field(field) instanceof Number number ? number.intValue() & ~mask : 0;
                    yield (byte) ((Boolean) value == form.equals("bit") ? others | mask : others);
                }
                case "flag" -> Nbt.flag((Boolean) value);
                case "enum" -> ((Enum<?>) value).ordinal();
                case "dye" -> value == null ? NO_DYE : ((DyeColor) value).ordinal();
                case "color" -> value == null ? NO_COLOR : ((Color) value).asARGB();
                case "key" -> registry().getKey((Keyed) value).toString();
                case "block" -> value == null ? Compound.EMPTY : BlockForms.stateOf((BlockData) value);
                case "item" -> stored((ItemStack) value);
                case "text" -> Texts.toNbt(value == null ? Component.empty() : (Component) value);
                default -> value;
            });
        }
    }

    private static final MethodHandle GET;
    private static final MethodHandle SET;

    static {
        MethodHandles.Lookup lookup = MethodHandles.lookup();
        try {
            GET = lookup.findVirtual(Property.class, "get", MethodType.methodType(Object.class, Object.class));
            SET = lookup.findVirtual(Property.class, "set", MethodType.methodType(void.class, Object.class, Object.class));
        } catch (ReflectiveOperationException e) {
            throw new ExceptionInInitializerError(e);
        }
    }

    private final Map<String, Property> properties;

    public FieldTable(String resource) {
        properties = read(resource);
    }

    public static Object stored(ItemStack item) {
        return item == null || item.isEmpty() ? Compound.EMPTY : Stacks.toTemplate(item);
    }

    private static Map<String, Property> read(String resource) {
        Map<String, Property> properties = new HashMap<>();
        try (BufferedReader lines = new BufferedReader(new InputStreamReader(
                FieldTable.class.getResourceAsStream(resource), StandardCharsets.UTF_8))) {
            for (String line = lines.readLine(); line != null; line = lines.readLine()) {
                if (!line.startsWith("#")) {
                    String[] words = line.split(" ");
                    int mask = words.length > 4 ? Integer.parseInt(words[4]) : 0;
                    properties.put(words[0] + ' ' + words[1], new Property(words[2], words[3], mask, null));
                }
            }
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
        return properties;
    }

    /** setHasNectar, hasNectar and text all lose their verbs. */
    private static String nameOf(String method) {
        String name = Character.toUpperCase(method.charAt(0)) + method.substring(1);
        for (int i = 0; i < 2; i++) {
            for (String verb : VERBS) {
                int end = verb.length();
                if (name.regionMatches(true, 0, verb, 0, end) && name.length() > end
                        && Character.isUpperCase(name.charAt(end))) {
                    name = name.substring(end);
                    break;
                }
            }
        }
        return name;
    }

    private Property find(MethodRef method) {
        String owner = method.owner().substring(method.owner().lastIndexOf('.') + 1);
        Property property = properties.get(owner + ' ' + nameOf(method.name()));
        boolean reads = method.arity() == 0 && method.returnType() != void.class;
        boolean writes = method.arity() == 1 && method.returnType() == void.class;
        if (property == null || !reads && !writes) {
            return null;
        }
        Class<?> type = reads ? method.returnType() : method.type().parameterType(0);
        return fits(property.form, type) ? property.of(type) : null;
    }

    /** The API has methods with the same name for something else, such as the potion that a witch drinks. */
    private static boolean fits(String form, Class<?> type) {
        return switch (form) {
            case "flag", "bit", "unset" -> type == boolean.class;
            case "number" -> type.isPrimitive() && type != boolean.class;
            case "enum" -> type.isEnum();
            case "dye" -> type == DyeColor.class;
            case "color" -> type == Color.class;
            case "key" -> Keyed.class.isAssignableFrom(type);
            case "block" -> type == BlockData.class;
            case "item" -> type == ItemStack.class;
            case "text" -> type == Component.class;
            default -> type == String.class;
        };
    }

    public boolean covers(MethodRef method) {
        return find(method) != null;
    }

    /** The body of a method for the class generator, or null. */
    public MethodHandle bind(MethodRef method) {
        Property property = find(method);
        if (property == null) {
            return null;
        }
        MethodHandle bound = (method.arity() == 0 ? GET : SET).bindTo(property);
        return method.arity() == 0 ? MethodHandles.dropArguments(bound, 1, Object[].class)
                : bound.asType(bound.type().changeReturnType(Object.class))
                        .asSpreader(Object[].class, 1);
    }

    /** An id in the form that the game saves. */
    public static Object stored(UUID id) {
        return id == null ? Compound.EMPTY : Forms.stored(id);
    }

    public static UUID uuid(Object stored) {
        return stored instanceof int[] parts ? Forms.uuid(parts) : null;
    }
}
