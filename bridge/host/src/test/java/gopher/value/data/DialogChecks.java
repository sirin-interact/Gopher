package gopher.value.data;

import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.same;

import gopher.value.Check;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Snbt;
import io.papermc.paper.dialog.Dialog;
import io.papermc.paper.dialog.DialogResponseView;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.TypedKey;
import io.papermc.paper.registry.data.dialog.ActionButton;
import io.papermc.paper.registry.data.dialog.DialogBase;
import io.papermc.paper.registry.data.dialog.action.DialogAction;
import io.papermc.paper.registry.data.dialog.body.DialogBody;
import io.papermc.paper.registry.data.dialog.body.PlainMessageDialogBody;
import io.papermc.paper.registry.data.dialog.input.DialogInput;
import io.papermc.paper.registry.data.dialog.input.SingleOptionDialogInput;
import io.papermc.paper.registry.data.dialog.input.TextDialogInput;
import io.papermc.paper.registry.data.dialog.type.DialogType;
import java.util.ArrayList;
import java.util.List;
import net.kyori.adventure.audience.Audience;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.nbt.api.BinaryTagHolder;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.event.ClickCallback;
import net.kyori.adventure.text.event.ClickEvent;
import org.bukkit.Material;
import org.bukkit.MusicInstrument;
import org.bukkit.Sound;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.MusicInstrumentMeta;

/** Dialogs and other values that plugins make instead of entries of registries. */
public final class DialogChecks {
    private DialogChecks() {}

    private static void dialog(String expected, DialogBase base, DialogType type) {
        Dialog dialog = Dialog.create(factory -> factory.empty().base(base).type(type));
        Object stored = DialogValues.stored(dialog);
        Check.written("dialog", stored);
        same(Snbt.print(Snbt.parse(expected)), Snbt.print(stored));
        same(dialog, Dialog.create(factory -> factory.empty().base(base).type(type)));
        fails(IllegalStateException.class, dialog::getKey);
    }

    public static void dialogsAreMadeOfParts() {
        dialog("{type:'minecraft:notice',title:T}", DialogBase.builder(Component.text("T")).build(), DialogType.notice());
        ActionButton button = ActionButton.builder(Component.text("Go")).width(100)
                .action(DialogAction.staticAction(ClickEvent.runCommand("/go"))).build();
        same(100, button.width());
        same(ClickEvent.runCommand("/go"), ((DialogAction.StaticAction) button.action()).value());
        TextDialogInput input = DialogInput.text("name", Component.text("Name")).maxLength(5).build();
        holds(input.key().equals("name") && input.labelVisible() && input.initial().isEmpty(), "defaults");
        PlainMessageDialogBody message = DialogBody.plainMessage(Component.text("Hello"));
        same(200, message.width());
        dialog("""
                {type:'minecraft:multi_action',title:T,external_title:E,can_close_with_escape:0b,pause:0b,after_action:none,
                body:[{type:'minecraft:plain_message',contents:Hello},
                {type:'minecraft:item',item:{id:'minecraft:dirt',count:2},show_tooltip:0b}],
                inputs:[{type:'minecraft:text',key:name,label:Name,max_length:5},
                {type:'minecraft:boolean',key:b,label:B,initial:1b},
                {type:'minecraft:number_range',key:n,label:N,start:0.0f,end:10.0f,step:1.0f},
                {type:'minecraft:single_option',key:o,label:O,options:[{id:a,display:A,initial:1b},{id:c,display:C}]}],
                actions:[{label:Go,width:100,action:{type:'minecraft:run_command',command:'/go'}},
                {label:Say,action:{type:'minecraft:dynamic/run_command',template:'say $(name)'}},
                {label:Click,action:{type:'minecraft:dynamic/custom',id:'a:b',additions:{x:1}}}],columns:1}""",
                DialogBase.builder(Component.text("T")).externalTitle(Component.text("E")).canCloseWithEscape(false).pause(false)
                        .afterAction(DialogBase.DialogAfterAction.NONE)
                        .body(List.of(message, DialogBody.item(new ItemStack(Material.DIRT, 2)).showTooltip(false).build()))
                        .inputs(List.of(input, DialogInput.bool("b", Component.text("B")).initial(true).build(),
                                DialogInput.numberRange("n", Component.text("N"), 0, 10).step(1f).build(),
                                DialogInput.singleOption("o", Component.text("O"), List.of(
                                        SingleOptionDialogInput.OptionEntry
                                                .create("a", Component.text("A"), true),
                                        SingleOptionDialogInput.OptionEntry
                                                .create("c", Component.text("C"), false))).build())).build(),
                DialogType.multiAction(List.of(button,
                        ActionButton.builder(Component.text("Say")).action(DialogAction.commandTemplate("say $(name)")).build(),
                        ActionButton.builder(Component.text("Click")).action(DialogAction.customClick(Key.key("a:b"),
                                BinaryTagHolder.binaryTagHolder("{x:1}"))).build()))
                        .columns(1).build());
    }

    public static void pausedGamesMustGoOn() {
        DialogBase base = DialogBase.builder(Component.text("T")).afterAction(DialogBase.DialogAfterAction.NONE).build();
        fails(IllegalArgumentException.class,
                () -> Dialog.create(factory -> factory.empty().base(base).type(DialogType.notice())));
    }

    public static void dialogsCanContainOthers() {
        DialogBase base = DialogBase.builder(Component.text("T")).build();
        Dialog inner = Dialog.create(factory -> factory.empty().base(base).type(DialogType.notice()));
        Dialog outer = Dialog.create(factory -> {
            var entry = factory.empty();
            entry.base(base).type(DialogType.dialogList(entry.registryValueSet()
                    .add(nested -> nested.empty().base(base).type(DialogType.notice())).build()).build());
        });
        same("{dialogs:{title:\"T\",type:\"minecraft:notice\"},title:\"T\",type:\"minecraft:dialog_list\"}",
                Snbt.print(DialogValues.stored(outer)));
        same("minecraft:notice", ((Compound) DialogValues.stored(inner)).string("type"));
    }

    public static void buttonsRunPluginCode() {
        List<DialogResponseView> answers = new ArrayList<>();
        int waiting = DialogCallbacks.waiting();
        DialogAction.CustomClickAction action = DialogAction.customClick(
                (response, player) -> answers.add(response), ClickCallback.Options.builder().uses(1).build());
        same(DialogCallbacks.CLICK, action.id().asString());
        Compound payload = (Compound) Snbt.parse(action.additions().string());
        Compound answer = payload.with("name", "Steve").with("sure", (byte) 1).with("size", 2.5f);
        holds(DialogCallbacks.run(DialogCallbacks.CLICK, answer, Audience.empty()), "the callback is not known");
        same("Steve", answers.get(0).getText("name"));
        same(true, answers.get(0).getBoolean("sure"));
        same(2.5f, answers.get(0).getFloat("size"));
        same(null, answers.get(0).getText("other"));
        holds(!DialogCallbacks.run(DialogCallbacks.CLICK, answer, Audience.empty()), "it could be used only once");
        holds(!DialogCallbacks.run("a:b", answer, Audience.empty()), "somebody else's click");
        same(waiting, DialogCallbacks.waiting());
    }

    public static void instrumentsAreMadeInPlace() {
        MusicInstrument horn = MusicInstrument.create(factory -> factory.empty().duration(2).range(10)
                .description(Component.text("Horn")).soundEvent(TypedKey.create(
                        RegistryKey.SOUND_EVENT, Key.key("block.stone.break"))));
        same(2f, horn.getDuration());
        same(Component.text("Horn"), horn.description());
        same(Sound.BLOCK_STONE_BREAK, horn.getSound());
        ItemStack stack = new ItemStack(Material.GOAT_HORN);
        stack.editMeta(MusicInstrumentMeta.class, meta -> meta.setInstrument(horn));
        Check.patch("{'minecraft:instrument':{sound_event:'minecraft:block.stone.break',use_duration:2.0f,"
                + "range:10.0f,description:Horn}}", stack);
        same(horn, ((MusicInstrumentMeta) stack.getItemMeta()).getInstrument());
        fails(IllegalStateException.class, horn::getKey);
    }
}
