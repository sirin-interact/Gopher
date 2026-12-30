package gopher.value.attribute;

import gopher.boot.pack.PackTables;
import gopher.boot.registry.Element;
import gopher.gen.AttrMod;
import gopher.gen.AttrState;
import gopher.value.Values;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import net.kyori.adventure.key.Key;
import org.bukkit.NamespacedKey;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeInstance;
import org.bukkit.attribute.AttributeModifier;

/** The value of an attribute with everything that changes it. */
public abstract class HostAttribute implements AttributeInstance {
    /** Hears about every change to an instance that belongs to somebody. */
    public interface Owner {
        default void refresh(HostAttribute instance) {}

        default void baseChanged(HostAttribute instance, double base) {
            changed(instance);
        }

        void changed(HostAttribute instance);
    }

    private static final class Limits {
        private static final PackTables.Table TABLE = Values.current().host().pack().tables().table("attribute");
        private static final double[] LOWEST = TABLE.rows() == 0 ? new double[0] : TABLE.doubles("min");
        private static final double[] HIGHEST = TABLE.rows() == 0 ? new double[0] : TABLE.doubles("max");
    }

    private Attribute attribute;
    private double base;
    private double defaultBase;
    private Owner owner = instance -> { };
    /** Small wire values suffice until a plugin asks for Bukkit objects. */
    private List<AttrMod> changes = List.of();
    private Map<String, AttributeModifier> modifiers;
    private Set<String> passing;

    void fill(Attribute attribute, double base, Owner owner) {
        this.attribute = attribute;
        this.base = base;
        this.defaultBase = base;
        this.owner = owner;
    }

    /** Takes over what the core knows without reporting it back. */
    public void load(AttrState state) {
        base = state.base();
        changes = List.copyOf(state.mods());
        modifiers = null;
        passing = null;
    }

    private void unpack() {
        if (modifiers != null) {
            return;
        }
        modifiers = new LinkedHashMap<>();
        passing = new HashSet<>();
        for (AttrMod modifier : changes) {
            if (modifier.passing()) {
                passing.add(modifier.key());
            }
            modifiers.put(modifier.key(), new AttributeModifier(NamespacedKey.fromString(modifier.key()),
                    modifier.amount(), AttributeModifier.Operation.values()[modifier.op()]));
        }
    }

    private void modifiersChanged() {
        List<AttrMod> updated = new ArrayList<>(modifiers.size());
        modifiers.forEach((key, modifier) ->
                updated.add(new AttrMod(key, modifier.getAmount(), modifier.getOperation().ordinal(), passing.contains(key))));
        changes = updated;
        owner.changed(this);
    }

    public AttrState store() {
        return new AttrState(base, value(), new ArrayList<>(changes));
    }

    @Override
    public Attribute getAttribute() {
        return attribute;
    }

    @Override
    public double getBaseValue() {
        owner.refresh(this);
        return base;
    }

    @Override
    public void setBaseValue(double value) {
        owner.refresh(this);
        base = value;
        owner.baseChanged(this, value);
    }

    @Override
    public double getDefaultValue() {
        return defaultBase;
    }

    @Override
    public Collection<AttributeModifier> getModifiers() {
        owner.refresh(this);
        if (changes.isEmpty()) {
            return List.of();
        }
        unpack();
        return List.copyOf(modifiers.values());
    }

    @Override
    public AttributeModifier getModifier(Key key) {
        owner.refresh(this);
        if (changes.isEmpty()) {
            return null;
        }
        unpack();
        return modifiers.get(key.asString());
    }

    @Override
    public AttributeModifier getModifier(UUID id) {
        owner.refresh(this);
        if (changes.isEmpty()) {
            return null;
        }
        unpack();
        return modifiers.get(keyOf(id));
    }

    private static String keyOf(UUID id) {
        return "minecraft:" + id;
    }

    @Override
    public void addModifier(AttributeModifier modifier) {
        add(modifier, false);
    }

    @Override
    public void addTransientModifier(AttributeModifier modifier) {
        add(modifier, true);
    }

    private void add(AttributeModifier modifier, boolean passes) {
        owner.refresh(this);
        unpack();
        String key = modifier.getKey().toString();
        if (modifiers.putIfAbsent(key, modifier) != null) {
            throw new IllegalArgumentException("the modifier " + key + " is already there");
        }
        if (passes) {
            passing.add(key);
        }
        modifiersChanged();
    }

    private void remove(String key) {
        owner.refresh(this);
        if (changes.isEmpty()) {
            return;
        }
        unpack();
        passing.remove(key);
        if (modifiers.remove(key) != null) {
            modifiersChanged();
        }
    }

    @Override
    public void removeModifier(Key key) {
        remove(key.asString());
    }

    @Override
    public void removeModifier(UUID id) {
        remove(keyOf(id));
    }

    @Override
    public void removeModifier(AttributeModifier modifier) {
        remove(modifier.getKey().toString());
    }

    /** Sums first, then the shares of the sum, then every factor on its own. */
    @Override
    public double getValue() {
        owner.refresh(this);
        return value();
    }

    private double value() {
        double sum = base;
        for (int i = 0; i < changes.size(); i++) {
            AttrMod modifier = changes.get(i);
            if (modifier.op() == AttributeModifier.Operation.ADD_NUMBER.ordinal()) {
                sum += modifier.amount();
            }
        }
        double result = sum;
        for (int i = 0; i < changes.size(); i++) {
            AttrMod modifier = changes.get(i);
            if (modifier.op() == AttributeModifier.Operation.ADD_SCALAR.ordinal()) {
                result += sum * modifier.amount();
            }
        }
        for (int i = 0; i < changes.size(); i++) {
            AttrMod modifier = changes.get(i);
            if (modifier.op() == AttributeModifier.Operation.MULTIPLY_SCALAR_1.ordinal()) {
                result *= 1 + modifier.amount();
            }
        }
        int id = Element.of(attribute).id();
        return id < 0 || id >= Limits.LOWEST.length ? result
                : Double.isNaN(result) ? Limits.LOWEST[id] : Math.clamp(result, Limits.LOWEST[id], Limits.HIGHEST[id]);
    }
}
