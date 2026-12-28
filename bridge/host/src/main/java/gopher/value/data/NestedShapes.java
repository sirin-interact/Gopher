package gopher.value.data;

import gopher.value.Values;
import gopher.value.component.DialogShapes;
import gopher.value.component.Shape;

/** Finds the shape of a value type, wherever in a component it occurs. */
final class NestedShapes {
    private NestedShapes() {}

    static Shape of(Class<?> valueType) {
        Shape own = DataComponents.shapeOf(valueType);
        return own != null ? own : switch (valueType.getSimpleName()) {
            case "DamageReduction" -> component("blocks_attacks").field("damage_reductions").element();
            case "ItemDamageFunction" -> component("blocks_attacks").field("item_damage");
            case "Condition" -> component("kinetic_weapon").field("dismount_conditions");
            case "Rule" -> component("tool").field("rules").element();
            case "DecorationEntry" -> component("map_decorations").element();
            case "Default", "Hidden", "OverrideText" ->
                    component("attribute_modifiers").element().field("display");
            case "ApplyStatusEffects", "RemoveStatusEffects", "ClearAllStatusEffects", "PlaySound",
                    "TeleportRandomly" -> component("consumable").field("on_consume_effects").element();
            case "DialogBase" -> dialogs().base();
            case "ActionButton" -> dialogs().button();
            case "PlainMessageDialogBody", "ItemDialogBody" -> dialogs().body();
            case "TextDialogInput", "BooleanDialogInput", "NumberRangeDialogInput", "SingleOptionDialogInput" ->
                    dialogs().input();
            case "OptionEntry" -> dialogs().input().layout("minecraft:single_option").field("options").element();
            case "MultilineOptions" -> dialogs().input().layout("minecraft:text").field("multiline");
            case "CommandTemplateAction", "CustomClickAction", "StaticAction" -> dialogs().action();
            case "NoticeType", "ConfirmationType", "MultiActionType", "ServerLinksType", "DialogListType" ->
                    DialogValues.TYPE;
            default -> throw new IllegalArgumentException(valueType.getName() + " is not part of any component");
        };
    }

    private static DialogShapes dialogs() {
        return Values.current().shapes().dialogs();
    }

    private static Shape component(String name) {
        return Values.current().shapes().shape("minecraft:" + name);
    }
}
