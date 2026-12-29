package gopher.value.data;

import gopher.value.meta.Modifiers;
import gopher.value.nbt.Compound;
import io.papermc.paper.registry.data.SulfurCubeArchetypeRegistryEntry;
import io.papermc.paper.registry.data.TimelineRegistryEntry;
import java.util.OptionalInt;
import net.kyori.adventure.key.Key;
import org.bukkit.attribute.AttributeModifier;

/** Parts of entries of registries whose types only exist in newer versions of the API. */
public final class NewerEntries {
    private NewerEntries() {}

    static Compound attribute(Object value) {
        SulfurCubeArchetypeRegistryEntry.AttributeEntry entry = (SulfurCubeArchetypeRegistryEntry.AttributeEntry) value;
        return Compound.builder().put("attribute", entry.attribute().key().asString())
                .put("id", entry.modifier().getKey().toString()).put("amount", entry.modifier().getAmount())
                .put("operation", EnumForms.stored(entry.modifier().getOperation())).build();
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
