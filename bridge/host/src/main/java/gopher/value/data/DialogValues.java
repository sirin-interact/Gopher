package gopher.value.data;

import gopher.synth.HostObject;
import gopher.value.Values;
import gopher.value.component.DialogShapes;
import gopher.value.component.Shape;
import gopher.value.component.Wire;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtException;
import gopher.value.nbt.Snbt;
import gopher.value.text.Texts;
import io.papermc.paper.dialog.Dialog;
import io.papermc.paper.registry.RegistryBuilderFactory;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.data.dialog.DialogBase;
import io.papermc.paper.registry.data.dialog.DialogRegistryEntry;
import io.papermc.paper.registry.data.dialog.action.DialogAction;
import io.papermc.paper.registry.data.dialog.body.DialogBody;
import io.papermc.paper.registry.data.dialog.body.ItemDialogBody;
import io.papermc.paper.registry.data.dialog.body.PlainMessageDialogBody;
import io.papermc.paper.registry.data.dialog.input.BooleanDialogInput;
import io.papermc.paper.registry.data.dialog.input.DialogInput;
import io.papermc.paper.registry.data.dialog.input.NumberRangeDialogInput;
import io.papermc.paper.registry.data.dialog.input.SingleOptionDialogInput;
import io.papermc.paper.registry.data.dialog.input.TextDialogInput;
import io.papermc.paper.registry.data.dialog.type.ConfirmationType;
import io.papermc.paper.registry.data.dialog.type.DialogListType;
import io.papermc.paper.registry.data.dialog.type.DialogType;
import io.papermc.paper.registry.data.dialog.type.MultiActionType;
import io.papermc.paper.registry.data.dialog.type.NoticeType;
import io.papermc.paper.registry.data.dialog.type.ServerLinksType;
import io.papermc.paper.registry.set.RegistrySet;
import io.papermc.paper.registry.set.RegistryValueSet;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.function.Consumer;
import net.kyori.adventure.nbt.api.BinaryTagHolder;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.event.ClickEvent;

/** Dialogs and their parts. The API splits a dialog into a common part and a type, the game does not. */
public final class DialogValues {
    static final String PACKAGE = "io.papermc.paper.registry.data.dialog.";
    private static final String NAMESPACE = "minecraft:";
    private static final String CLICK = "click_event";

    private static final Map<String, Class<?>> BODIES = Map.of(
            "minecraft:item", ItemDialogBody.class, "minecraft:plain_message", PlainMessageDialogBody.class);
    private static final Map<String, Class<?>> INPUTS = Map.of(
            "minecraft:text", TextDialogInput.class, "minecraft:boolean", BooleanDialogInput.class,
            "minecraft:number_range", NumberRangeDialogInput.class,
            "minecraft:single_option", SingleOptionDialogInput.class);
    private static final Map<String, Class<?>> TYPES = Map.of(
            "minecraft:notice", NoticeType.class, "minecraft:confirmation", ConfirmationType.class,
            "minecraft:multi_action", MultiActionType.class, "minecraft:server_links", ServerLinksType.class,
            "minecraft:dialog_list", DialogListType.class);

    /** The part of a dialog that the API calls its type. */
    static final Shape TYPE = new Shape() {
        @Override
        public Object normalise(Object value) {
            return shapes().normaliseType((Compound) value);
        }

        @Override
        public Object read(Wire in) {
            throw new NbtException("dialogs have no network form of their own");
        }

        @Override
        public Shape layout(String type) {
            return shapes().dialog().layout(type);
        }
    };

    private DialogValues() {}

    private static DialogShapes shapes() {
        return Values.current().shapes().dialogs();
    }

    static Class<?> concrete(Class<?> type, String kind) {
        if (type == DialogBody.class) {
            return BODIES.get(kind);
        }
        if (type == DialogInput.class) {
            return INPUTS.get(kind);
        }
        if (type == DialogType.class) {
            return TYPES.get(kind);
        }
        if (type != DialogAction.class) {
            return type;
        }
        return switch (kind) {
            case "minecraft:dynamic/run_command" -> DialogAction.CommandTemplateAction.class;
            case "minecraft:dynamic/custom" -> DialogAction.CustomClickAction.class;
            default -> DialogAction.StaticAction.class;
        };
    }

    private static Object create(Class<?> type, Shape shape, Compound stored) {
        return ValueObjects.create(type, shape.normalise(stored), shape);
    }

    /** A click event under the name that dialogs have for it. */
    static Object staticAction(ClickEvent<?> event) {
        Compound click = ((Compound) Texts.toNbt(Component.text("").clickEvent(event))).compound(CLICK);
        return create(DialogAction.StaticAction.class, shapes().action(),
                click.without("action").with("type", NAMESPACE + click.string("action")));
    }

    static DialogAction.CustomClickAction customClick(String id, Compound additions) {
        return (DialogAction.CustomClickAction) create(DialogAction.CustomClickAction.class, shapes().action(),
                Compound.builder().put("type", "minecraft:dynamic/custom").put("id", id)
                        .put("additions", additions).build());
    }

    /** The disk form of a dialog, which is its name when it is an entry of the registry. */
    public static Object stored(Dialog dialog) {
        return Elements.stored(dialog);
    }

    public static final class StaticAction {
        private StaticAction() {}

        public static ClickEvent<?> value(Object self) {
            Compound action = (Compound) ValueObjects.of(self).value();
            Compound click = action.without("type")
                    .with("action", action.string("type").substring(NAMESPACE.length()));
            return Texts.fromNbt(Compound.of("text", "").with(CLICK, click)).clickEvent();
        }
    }

    public static final class CustomClick {
        private CustomClick() {}

        public static BinaryTagHolder additions(Object self) {
            Object additions = ((Compound) ValueObjects.of(self).value()).get("additions");
            return additions == null ? null : BinaryTagHolder.binaryTagHolder(Snbt.print(additions));
        }
    }

    public static final class EntryBuilder {
        private EntryBuilder() {}

        private static Object merge(Object self, Object part) {
            ((Compound) ValueObjects.of(part).value()).forEach((field, value) ->
                    Builders.draft(self).set(field, value));
            return self;
        }

        private static Compound known(Object self) {
            return Builders.draft(self).value() instanceof Compound compound ? compound : Compound.EMPTY;
        }

        public static Object base(Object self, DialogBase base) {
            return merge(self, base);
        }

        public static Object type(Object self, DialogType type) {
            return merge(self, type);
        }

        public static DialogBase base(Object self) {
            return known(self).has("title")
                    ? (DialogBase) create(DialogBase.class, shapes().base(), known(self)) : null;
        }

        public static DialogType type(Object self) {
            return known(self).has("type") ? (DialogType) create(DialogType.class, TYPE,
                    withoutBase(known(self))) : null;
        }

        private static Compound withoutBase(Compound dialog) {
            Compound rest = dialog;
            for (String field : List.of("title", "external_title", "can_close_with_escape", "pause", "after_action",
                    "body", "inputs")) {
                rest = rest.without(field);
            }
            return rest;
        }

        public static Object registryValueSet(Object self) {
            return Values.current().host().synthesizer().create(
                    "io.papermc.paper.registry.set.RegistryValueSetBuilder", new ArrayList<Dialog>(),
                    ValueSet.class.getName());
        }
    }

    /** Collects dialogs that only exist inside another one. */
    public static final class ValueSet {
        private ValueSet() {}

        public static Object add(Object self,
                Consumer<RegistryBuilderFactory<Dialog, DialogRegistryEntry.Builder>> content) {
            HostObject.<List<Dialog>>stateOf(self).add(RegistryValues.create(RegistryKey.DIALOG, content));
            return self;
        }

        public static RegistryValueSet<Dialog> build(Object self) {
            return RegistrySet.valueSet(RegistryKey.DIALOG, HostObject.<List<Dialog>>stateOf(self));
        }
    }
}
