package gopher.value.data;

import gopher.value.nbt.Compound;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import org.bukkit.damage.DamageEffect;

/** Parts of entries of registries. The API makes most of them itself. */
public final class EntryValues {
    private static final String PACKAGE = "io.papermc.paper.registry.data.";

    private EntryValues() {}

    /** The stored form of a value that the API has made, or null for other values. */
    static Object stored(Object value) {
        for (Class<?> type : value.getClass().getInterfaces()) {
            if (type.getName().startsWith(PACKAGE)) {
                return type.getName().endsWith("$AttributeEntry") ? NewerEntries.attribute(value) : stored(value, type);
            }
        }
        return null;
    }

    private static Compound stored(Object value, Class<?> type) {
        Compound.Builder fields = Compound.builder();
        for (Method method : type.getMethods()) {
            if (method.getParameterCount() == 0 && !Modifier.isStatic(method.getModifiers())) {
                try {
                    fields.put(FieldNames.ofGetter(method), Forms.toStored(method.invoke(value)));
                } catch (ReflectiveOperationException e) {
                    throw new IllegalArgumentException(method + " of " + value, e);
                }
            }
        }
        return fields.build();
    }

    public static DamageEffect damageEffect(String name) {
        return switch (name) {
            case "thorns" -> DamageEffect.THORNS;
            case "drowning" -> DamageEffect.DROWNING;
            case "burning" -> DamageEffect.BURNING;
            case "poking" -> DamageEffect.POKING;
            case "freezing" -> DamageEffect.FREEZING;
            default -> DamageEffect.HURT;
        };
    }
}
