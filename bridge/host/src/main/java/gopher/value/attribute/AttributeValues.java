package gopher.value.attribute;

import gopher.boot.HostContext;
import gopher.boot.pack.PackTables;
import gopher.synth.ClassSpec;
import gopher.synth.HostObject;
import gopher.value.Values;
import gopher.value.data.Elements;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.bukkit.NamespacedKey;
import org.bukkit.attribute.Attributable;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeInstance;

/** Makes attribute instances, among them those that every entity of a type starts with. */
public final class AttributeValues {
    private static final String CLASS = "org.bukkit.craftbukkit.attribute.CraftAttributeInstance";

    private static volatile Bases known;

    private AttributeValues() {}

    public static void install(HostContext context) {
        context.synthesizer().register(ClassSpec.named(CLASS).extending(HostAttribute.class.getName()));
    }

    public static HostAttribute of(Attribute attribute, double base, HostAttribute.Owner owner) {
        HostAttribute instance = HostContext.current().synthesizer().create(CLASS);
        instance.fill(attribute, base, owner);
        return instance;
    }

    /** The table is long, and plugins ask for thirty attributes of every mob. */
    private record Bases(Values of, Map<NamespacedKey, Map<NamespacedKey, Double>> byEntity) {}

    private static Map<NamespacedKey, Double> bases(NamespacedKey entity) {
        Values now = Values.current();
        Bases bases = known;
        if (bases == null || bases.of != now) {
            bases = new Bases(now, read(now));
            known = bases;
        }
        return bases.byEntity.getOrDefault(entity, Map.of());
    }

    private static List<NamespacedKey> keys(Values from, String registry) {
        return from.shapes().vocabulary().names(registry).stream().map(NamespacedKey::fromString).toList();
    }

    private static Map<NamespacedKey, Map<NamespacedKey, Double>> read(Values from) {
        Map<NamespacedKey, Map<NamespacedKey, Double>> bases = new HashMap<>();
        PackTables.Table table = from.host().pack().tables().table("entity_attribute");
        if (table.rows() > 0) {
            List<NamespacedKey> kinds = keys(from, "entity_type");
            List<NamespacedKey> names = keys(from, "attribute");
            int[] entities = table.ints("entity_type");
            int[] attributes = table.ints("attribute");
            double[] values = table.doubles("base");
            for (int i = 0; i < entities.length; i++) {
                bases.computeIfAbsent(kinds.get(entities[i]), kind -> new LinkedHashMap<>())
                        .put(names.get(attributes[i]), values[i]);
            }
        }
        return bases;
    }

    /** What an attribute of an entity type begins with, null for none. */
    public static Double usual(NamespacedKey entity, Attribute attribute) {
        return bases(entity).get(attribute.getKey());
    }

    public static boolean hasDefaults(NamespacedKey entity) {
        return !bases(entity).isEmpty();
    }

    /** The attributes of an entity type, which nobody can change. */
    public static Attributable defaults(NamespacedKey entity) {
        return HostContext.current().synthesizer().create(
                Attributable.class.getName(), bases(entity), Defaults.class.getName());
    }

    public static final class Defaults {
        private Defaults() {}

        public static AttributeInstance getAttribute(Object self, Attribute attribute) {
            Map<NamespacedKey, Double> bases = HostObject.stateOf(self);
            Double base = bases.get(attribute.getKey());
            return base == null ? null : of(Elements.require(Attribute.class, attribute.getKey().toString()), base,
                    instance -> {
                        throw new UnsupportedOperationException("the attributes of an entity type cannot be changed");
                    });
        }

        public static void registerAttribute(Object self, Attribute attribute) {
            throw new UnsupportedOperationException("the attributes of an entity type cannot be changed");
        }
    }
}
