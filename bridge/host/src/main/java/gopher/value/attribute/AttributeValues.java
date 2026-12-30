package gopher.value.attribute;

import gopher.boot.HostContext;
import gopher.boot.pack.PackTables;
import gopher.synth.ClassSpec;
import gopher.synth.HostObject;
import gopher.value.Values;
import gopher.value.data.Elements;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.NamespacedKey;
import org.bukkit.attribute.Attributable;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeInstance;

/** Makes attribute instances, among them those that every entity of a type starts with. */
public final class AttributeValues {
    private static final String CLASS = "org.bukkit.craftbukkit.attribute.CraftAttributeInstance";

    private static final Map<NamespacedKey, Map<String, Double>> BASES = new ConcurrentHashMap<>();

    private AttributeValues() {}

    public static void install(HostContext context) {
        context.synthesizer().register(ClassSpec.named(CLASS).extending(HostAttribute.class.getName()));
    }

    public static HostAttribute of(Attribute attribute, double base, HostAttribute.Owner owner) {
        HostAttribute instance = HostContext.current().synthesizer().create(CLASS);
        instance.fill(attribute, base, owner);
        return instance;
    }

    /** What an attribute of an entity type begins with, or null when the type does not have it. */
    public static Double base(NamespacedKey entity, Attribute attribute) {
        return bases(entity).get(attribute.getKey().toString());
    }

    private static Map<String, Double> bases(NamespacedKey entity) {
        return BASES.computeIfAbsent(entity, AttributeValues::read);
    }

    private static Map<String, Double> read(NamespacedKey entity) {
        Map<String, Double> bases = new LinkedHashMap<>();
        PackTables.Table table = Values.current().host().pack().tables().table("entity_attribute");
        int wanted = Values.current().shapes().vocabulary().id("entity_type", entity.toString());
        if (table.rows() > 0) {
            List<String> names = Values.current().shapes().vocabulary().names("attribute");
            int[] entities = table.ints("entity_type");
            int[] attributes = table.ints("attribute");
            double[] values = table.doubles("base");
            for (int i = 0; i < entities.length; i++) {
                if (entities[i] == wanted) {
                    bases.put(names.get(attributes[i]), values[i]);
                }
            }
        }
        return bases;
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
            Map<String, Double> bases = HostObject.stateOf(self);
            Double base = bases.get(attribute.getKey().toString());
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
