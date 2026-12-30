package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.get;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import gopher.live.entity.HostEntity;
import gopher.live.player.HostPlayer;
import gopher.value.block.BlockForms;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.text.Texts;
import java.lang.reflect.Field;
import java.lang.reflect.Modifier;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.function.UnaryOperator;
import org.joml.Quaternionf;
import org.joml.Vector3f;

/**
 * What clients are told of an entity, for plugins that put it into packets of their own. The core has the values, and the official
 * object gets them when somebody asks for all of them.
 */
public final class SyncedData {
    private static final Class<?> ENTITY = type("world.entity.Entity");
    private static final Class<?> ACCESSOR = type("network.syncher.EntityDataAccessor");
    private static final String GAME = "net.minecraft.";
    /** By serializer, how a value of the core becomes one of the game. Others stay what the official object has. */
    private static final Map<Object, UnaryOperator<Object>> FORMS = new HashMap<>();
    /** The names that the core has for the fields of a class, by their number. */
    private static final ClassValue<Map<Object, String>> NAMES = new ClassValue<>() {
        @Override
        protected Map<Object, String> computeValue(Class<?> type) {
            return names(type);
        }
    };

    static {
        form("BYTE", value -> ((Number) value).byteValue());
        form("INT", value -> ((Number) value).intValue());
        form("LONG", value -> ((Number) value).longValue());
        form("FLOAT", value -> ((Number) value).floatValue());
        form("BOOLEAN", value -> ((Number) value).intValue() != 0);
        form("STRING", value -> value);
        form("COMPONENT", value -> Bridges.toOfficial(Texts.fromNbt(value)));
        form("OPTIONAL_COMPONENT", value -> Optional.of(Bridges.toOfficial(Texts.fromNbt(value))));
        form("ITEM_STACK", value -> Bridges.toOfficial(Stacks.fromForeign((Compound) value)));
        form("BLOCK_STATE", value -> Bridges.toOfficial(BlockForms.of(((Number) value).intValue())));
        form("VECTOR3", value -> new Vector3f(number(value, 0), number(value, 1), number(value, 2)));
        form("QUATERNION", value -> new Quaternionf(number(value, 0), number(value, 1), number(value, 2), number(value, 3)));
    }

    private SyncedData() {}

    private static void form(String serializer, UnaryOperator<Object> form) {
        FORMS.put(constant(type("network.syncher.EntityDataSerializers"), serializer), form);
    }

    private static float number(Object list, int i) {
        return ((Number) ((List<?>) list).get(i)).floatValue();
    }

    private static Map<Object, String> names(Class<?> type) {
        Map<Object, String> names = new HashMap<>();
        for (Class<?> each = type; each != null; each = each.getSuperclass()) {
            for (Field field : each.getDeclaredFields()) {
                if (Modifier.isStatic(field.getModifiers()) && field.getType() == ACCESSOR) {
                    names.put(get(constant(each, field.getName()), "id"),
                            each.getName().substring(each.getName().lastIndexOf('.') + 1) + '.' + field.getName());
                }
            }
        }
        return names;
    }

    /** All values, also those that nobody has changed. */
    public static List<Object> all(Object data) {
        follow(data);
        List<Object> values = new ArrayList<>();
        for (Object item : (Object[]) get(data, "itemsById")) {
            values.add(call(item, "value"));
        }
        return values;
    }

    /** Null when all values are the usual ones. */
    public static Object changed(Object data) {
        follow(data);
        return call(data, Grafts.REPLACED + "getNonDefaultValues");
    }

    /** What a plugin has just set itself stays. */
    private static void follow(Object data) {
        Object official = get(data, "entity");
        if (!ENTITY.isInstance(official) || !official.getClass().getName().startsWith(GAME)
                || !(EntityAccess.get(official, "bukkitEntity") instanceof HostEntity entity)
                || entity instanceof HostPlayer || entity.isGone()) {
            return;
        }
        Map<Object, String> names = NAMES.get(official.getClass());
        for (Object item : (Object[]) get(data, "itemsById")) {
            Object accessor = get(item, "accessor");
            UnaryOperator<Object> form = FORMS.get(get(accessor, "serializer"));
            String name = names.get(get(accessor, "id"));
            if (form == null || name == null || (boolean) get(item, "dirty")) {
                continue;
            }
            Object value = entity.field(name);
            if (!(value instanceof Compound none && none.isEmpty())) {
                set(item, "value", form.apply(value));
            }
        }
    }
}
