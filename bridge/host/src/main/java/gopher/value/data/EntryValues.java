package gopher.value.data;

import gopher.value.meta.Modifiers;
import gopher.value.nbt.Compound;
import io.papermc.paper.registry.data.SulfurCubeArchetypeRegistryEntry;
import io.papermc.paper.registry.data.TimelineRegistryEntry;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.util.OptionalInt;
import net.kyori.adventure.key.Key;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.damage.DamageEffect;

/** Parts of entries of registries. The API makes most of them itself. */
public final class EntryValues {
    private static final String PACKAGE = "io.papermc.paper.registry.data.";

    private EntryValues() {}

    /** The stored form of a value that the API has made, or null for other values. */
    static Object stored(Object value) {
        for (Class<?> type : value.getClass().getInterfaces()) {
            if (type.getName().startsWith(PACKAGE)) {
                return type.getName().endsWith("$AttributeEntry") ? attribute(value) : stored(value, type);
            }
        }
        return null;
    }

    /** Older versions of the API do not have the type. */
    private static Compound attribute(Object value) {
        SulfurCubeArchetypeRegistryEntry.AttributeEntry entry = (SulfurCubeArchetypeRegistryEntry.AttributeEntry) value;
        return Compound.builder().put("attribute", entry.attribute().key().asString())
                .put("id", entry.modifier().getKey().toString()).put("amount", entry.modifier().getAmount())
                .put("operation", EnumForms.stored(entry.modifier().getOperation())).build();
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

    public static final class SulfurAttribute {
        private SulfurAttribute() {}

        public static AttributeModifier modifier(Object self) {
            return Modifiers.toJava(ValueObjects.of(self).value());
        }
    }

    public static final class TimelineBuilder {
        private TimelineBuilder() {}

        public static Object clearPeriodTicks(Object self) {
            Builders.draft(self).set("period_ticks", null);
            return self;
        }

        public static OptionalInt periodTicks(Object self) {
            Object ticks = Builders.draft(self).value() instanceof Compound timeline ? timeline.get("period_ticks") : null;
            return ticks == null ? OptionalInt.empty() : OptionalInt.of(((Number) ticks).intValue());
        }

        public static Object addTimeMarker(Object self, Key key, int ticks, boolean showInCommands) {
            Builders.draft(self).set("time_markers/" + key.asString(),
                    Forms.toStored(TimelineRegistryEntry.TimeMarker.of(ticks, showInCommands)));
            return self;
        }
    }
}
