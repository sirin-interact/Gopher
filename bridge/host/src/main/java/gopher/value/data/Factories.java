package gopher.value.data;

import com.destroystokyo.paper.profile.PlayerProfile;
import gopher.boot.HostContext;
import gopher.synth.MethodRef;
import gopher.value.component.Shape;
import gopher.value.nbt.Compound;
import io.papermc.paper.registry.data.dialog.action.DialogActionCallback;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.util.List;
import java.util.Map;
import net.kyori.adventure.text.event.ClickCallback;
import net.kyori.adventure.text.event.ClickEvent;

/** The services through which the API makes component values and their builders. */
public final class Factories {
    private static final String PACKAGE = "io.papermc.paper.datacomponent.item.";

    /** Class files do not name parameters, so the fields they fill are listed here. */
    private static final Map<String, List<String>> ARGUMENTS = Map.ofEntries(
            Map.entry("seededContainerLoot", List.of("loot_table")),
            Map.entry("writtenBookContent", List.of("title", "author")),
            Map.entry("itemArmorTrim", List.of(FieldNames.WHOLE)),
            Map.entry("jukeboxPlayable", List.of(FieldNames.WHOLE)),
            Map.entry("useCooldown", List.of("seconds")),
            Map.entry("equippable", List.of("slot")),
            Map.entry("mapDecorationEntry", List.of("type", "x", "z", "rotation")),
            Map.entry("decorationEntry", List.of("type", "x", "z", "rotation")),
            Map.entry("toolRule", List.of("blocks", "speed", "correct_for_drops")),
            Map.entry("rule", List.of("blocks", "speed", "correct_for_drops")),
            Map.entry("mapId", List.of(FieldNames.WHOLE)),
            Map.entry("useRemainder", List.of(FieldNames.WHOLE)),
            Map.entry("damageResistant", List.of("types")),
            Map.entry("enchantable", List.of("value")),
            Map.entry("repairable", List.of("items")),
            Map.entry("ominousBottleAmplifier", List.of(FieldNames.WHOLE)),
            Map.entry("kineticWeaponCondition", List.of("max_duration_ticks", "min_speed", "min_relative_speed")),
            Map.entry("sulfurCubeContent", List.of(FieldNames.WHOLE)),
            Map.entry("mobVisibility", List.of("targeting_entity_types", "visibility")),
            Map.entry("villagerFood", List.of("nutrition")),
            Map.entry("applyStatusEffects", List.of("effects", "probability")),
            Map.entry("removeStatusEffects", List.of("effects")),
            Map.entry("playSoundEffect", List.of("sound")),
            Map.entry("teleportRandomlyEffect", List.of("diameter", "directional_particles")),
            Map.entry("override", List.of("value")),
            Map.entry("dialogBaseBuilder", List.of("title")),
            Map.entry("actionButtonBuilder", List.of("label")),
            Map.entry("commandTemplate", List.of("template")),
            Map.entry("customClick", List.of("id", "additions")),
            Map.entry("itemDialogBodyBuilder", List.of("item")),
            Map.entry("plainMessageDialogBody", List.of("contents", "width")),
            Map.entry("booleanBuilder", List.of("key", "label")),
            Map.entry("numberRangeBuilder", List.of("key", "label", "start", "end")),
            Map.entry("singleOptionBuilder", List.of("key", "label", "options")),
            Map.entry("singleOptionEntry", List.of("id", "display", "initial")),
            Map.entry("textBuilder", List.of("key", "label")),
            Map.entry("multilineOptions", List.of("max_lines", "height")),
            Map.entry("confirmation", List.of("yes", "no")),
            Map.entry("dialogList", List.of("dialogs")),
            Map.entry("multiAction", List.of("actions")),
            Map.entry("notice", List.of("action")),
            Map.entry("serverLinks", List.of("exit_action", "columns", "button_width")));

    /** Values whose layout depends on their type. */
    private static final Map<String, String> TYPES = Map.ofEntries(
            Map.entry("applyStatusEffects", "minecraft:apply_effects"),
            Map.entry("removeStatusEffects", "minecraft:remove_effects"),
            Map.entry("clearAllStatusEffects", "minecraft:clear_all_effects"),
            Map.entry("playSoundEffect", "minecraft:play_sound"),
            Map.entry("teleportRandomlyEffect", "minecraft:teleport_randomly"),
            Map.entry("reset", "default"),
            Map.entry("hidden", "hidden"),
            Map.entry("override", "override"),
            Map.entry("commandTemplate", "minecraft:dynamic/run_command"),
            Map.entry("customClick", "minecraft:dynamic/custom"),
            Map.entry("itemDialogBodyBuilder", "minecraft:item"),
            Map.entry("plainMessageDialogBody", "minecraft:plain_message"),
            Map.entry("booleanBuilder", "minecraft:boolean"),
            Map.entry("numberRangeBuilder", "minecraft:number_range"),
            Map.entry("singleOptionBuilder", "minecraft:single_option"),
            Map.entry("textBuilder", "minecraft:text"),
            Map.entry("confirmation", "minecraft:confirmation"),
            Map.entry("dialogList", "minecraft:dialog_list"),
            Map.entry("multiAction", "minecraft:multi_action"),
            Map.entry("notice", "minecraft:notice"),
            Map.entry("serverLinks", "minecraft:server_links"));

    /** What the builders of Paper begin with where the game itself has no value for something that is missing. */
    private static final Map<String, Object> STARTS = Map.of(
            "dyedItemColor", 0xFFFFFF, "mapItemColor", 0x46402E,
            "food", Compound.builder().put("nutrition", 0).put("saturation", 0f).build(),
            "tool", Compound.of("rules", List.of()));

    private Factories() {}

    public static void install(HostContext context) {
        String body = Factories.class.getName();
        context.genericProvider(PACKAGE + "ItemComponentTypesBridge", body);
        context.genericProvider(PACKAGE + "blocksattacks.BlocksAttacksBridge", body);
        context.genericProvider(PACKAGE + "consumable.ConsumableTypesBridge", body);
        context.genericProvider(PACKAGE + "attribute.AttributeModifierDisplayBridge", body);
        context.genericProvider("io.papermc.paper.registry.data.dialog.DialogInstancesProvider", body);
    }

    private interface Factory {
        Object make(Object self, Object[] arguments);
    }

    public static MethodHandle bind(MethodRef ref) throws ReflectiveOperationException {
        return MethodHandles.lookup()
                .findVirtual(Factory.class, "make", MethodType.methodType(Object.class, Object.class, Object[].class))
                .bindTo(choose(ref));
    }

    private static Factory choose(MethodRef ref) {
        return switch (ref.name()) {
            case "resolvableProfile", "skinPatch", "emptySkinPatch" -> profile(ref);
            case "staticAction" -> (self, arguments) -> DialogValues.staticAction((ClickEvent<?>) arguments[0]);
            case "register" -> (self, arguments) -> DialogCallbacks.register(
                    (DialogActionCallback) arguments[0], (ClickCallback.Options) arguments[1]);
            default -> factory(ref);
        };
    }

    private static Factory profile(MethodRef ref) {
        return switch (ref.name()) {
            case "skinPatch" -> (self, arguments) -> ProfileValues.skinPatchBuilder();
            case "emptySkinPatch" -> (self, arguments) -> ProfileValues.skinPatch(Compound.EMPTY);
            default -> ref.arity() == 0 ? factory(ref)
                    : (self, arguments) -> ProfileValues.of((PlayerProfile) arguments[0]);
        };
    }

    private static Factory factory(MethodRef ref) {
        List<String> fields = ARGUMENTS.getOrDefault(ref.name(), List.of());
        if (fields.size() < ref.arity()) {
            throw new UnsupportedOperationException("Gopher does not implement " + ref + " yet");
        }
        Class<?> type = ref.returnType();
        boolean builds = type.getSimpleName().endsWith("Builder");
        return (self, arguments) -> {
            Shape shape = NestedShapes.of(builds ? Builders.productOf(type) : type);
            Object start = start(ref.name(), fields, arguments);
            return builds ? Builders.create(type, shape, start)
                    : ValueObjects.create(type, shape.normalise(start == null ? Compound.EMPTY : start), shape);
        };
    }

    private static Object start(String method, List<String> fields, Object[] arguments) {
        if (fields.equals(List.of(FieldNames.WHOLE))) {
            return Forms.toStored(arguments[0]);
        }
        if (arguments.length == 0 && STARTS.containsKey(method)) {
            return STARTS.get(method);
        }
        Compound.Builder start = Compound.builder().put("type", TYPES.get(method));
        for (int i = 0; i < arguments.length; i++) {
            start.put(fields.get(i), arguments[i] == null ? null : Forms.toStored(arguments[i]));
        }
        Compound result = start.build();
        return result.isEmpty() ? null : result;
    }
}
