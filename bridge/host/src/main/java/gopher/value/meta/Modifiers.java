package gopher.value.meta;

import com.google.common.collect.LinkedHashMultimap;
import com.google.common.collect.Multimap;
import gopher.value.data.Elements;
import gopher.value.data.EnumForms;
import gopher.value.nbt.Compound;
import java.util.List;
import org.bukkit.NamespacedKey;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.EquipmentSlotGroup;

/** Attribute modifiers in the form of the component that lists them. */
public final class Modifiers {
    private Modifiers() {}

    public static Compound stored(Attribute attribute, AttributeModifier modifier) {
        return stored(Elements.nameOf(attribute), modifier);
    }

    static Compound stored(String attribute, AttributeModifier modifier) {
        return Compound.builder()
                .put("type", attribute)
                .put("id", modifier.getKey().toString())
                .put("amount", modifier.getAmount())
                .put("operation", EnumForms.stored(modifier.getOperation()))
                .put("slot", modifier.getSlotGroup().toString())
                .build();
    }

    public static AttributeModifier toJava(Object stored) {
        Compound modifier = (Compound) stored;
        String slot = modifier.string("slot");
        return new AttributeModifier(NamespacedKey.fromString(modifier.string("id")), modifier.decimal("amount", 0),
                EnumForms.find(AttributeModifier.Operation.class, modifier.get("operation")),
                slot == null ? EquipmentSlotGroup.ANY : EquipmentSlotGroup.getByName(slot));
    }

    public static Multimap<Attribute, AttributeModifier> toJava(List<Object> stored) {
        Multimap<Attribute, AttributeModifier> modifiers = LinkedHashMultimap.create();
        stored.forEach(element -> modifiers.put(
                Elements.require(Attribute.class, ((Compound) element).get("type")), toJava(element)));
        return modifiers;
    }

    /** Those that count for something in this slot. */
    public static Multimap<Attribute, AttributeModifier> in(EquipmentSlot slot, Multimap<Attribute, AttributeModifier> all) {
        Multimap<Attribute, AttributeModifier> modifiers = LinkedHashMultimap.create();
        all.forEach((attribute, modifier) -> {
            if (modifier.getSlotGroup().test(slot)) {
                modifiers.put(attribute, modifier);
            }
        });
        return modifiers;
    }

    static boolean changes(Object stored, Attribute attribute) {
        return Elements.nameOf(attribute).equals(((Compound) stored).get("type"));
    }

    static boolean isSame(Object stored, Attribute attribute, AttributeModifier modifier) {
        return changes(stored, attribute) && modifier.getKey().toString().equals(((Compound) stored).get("id"));
    }
}
