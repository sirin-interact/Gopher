package gopher.value.data;

import static gopher.value.Check.same;

import gopher.value.Values;
import gopher.value.component.Shape;
import io.papermc.paper.datacomponent.DataComponentTypes;
import io.papermc.paper.datacomponent.item.BlocksAttacks;
import io.papermc.paper.datacomponent.item.KineticWeapon;
import io.papermc.paper.datacomponent.item.Tool;
import io.papermc.paper.datacomponent.item.attribute.AttributeModifierDisplay;
import io.papermc.paper.datacomponent.item.blocksattacks.DamageReduction;
import io.papermc.paper.datacomponent.item.blocksattacks.ItemDamageFunction;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.lang.reflect.ParameterizedType;
import java.util.Arrays;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;

/** Getters are linked to fields by their names, so a new name in the API must not read as an absent value. */
public final class FieldChecks {
    private FieldChecks() {}

    public static void everyGetterReadsAFieldThatExists() {
        Set<Class<?>> types = new LinkedHashSet<>(List.of(KineticWeapon.Condition.class, Tool.Rule.class,
                DamageReduction.class, ItemDamageFunction.class, BlocksAttacks.class, AttributeModifierDisplay.OverrideText.class));
        for (Field field : DataComponentTypes.class.getFields()) {
            if (field.getGenericType() instanceof ParameterizedType generic
                    && Elements.rawType(generic.getActualTypeArguments()[0]) instanceof Class<?> type
                    && type.getName().startsWith("io.papermc.paper.datacomponent.item")) {
                types.add(type);
            }
        }
        Set<String> unknown = new TreeSet<>();
        for (Class<?> type : types) {
            Shape shape = NestedShapes.of(type);
            Set<String> special = new TreeSet<>();
            for (String traits : SpecialValues.traitsOf(type)) {
                Arrays.stream(Values.current().host().synthesizer().load(traits).getMethods())
                        .forEach(method -> special.add(method.getName()));
            }
            for (Method method : type.getMethods()) {
                String field = method.getParameterCount() == 0 && Modifier.isAbstract(method.getModifiers())
                        && !special.contains(method.getName()) && !method.getName().equals("toBuilder")
                        ? FieldNames.ofGetter(method) : FieldNames.WHOLE;
                if (!field.isEmpty() && shape.field(field) == null) {
                    unknown.add(type.getSimpleName() + "." + method.getName());
                }
            }
        }
        same(Set.of(), unknown);
    }
}
