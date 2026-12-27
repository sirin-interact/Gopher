package gopher.value.component;

import static gopher.value.component.Shapes.BOOL;
import static gopher.value.component.Shapes.FLOAT;
import static gopher.value.component.Shapes.STRING;
import static gopher.value.component.Shapes.between;
import static gopher.value.component.Shapes.compact;
import static gopher.value.component.Shapes.defaulted;
import static gopher.value.component.Shapes.list;
import static gopher.value.component.Shapes.names;
import static gopher.value.component.Shapes.optional;
import static gopher.value.component.Shapes.record;
import static gopher.value.component.Shapes.required;
import static gopher.value.component.Shapes.storedOnly;
import static gopher.value.component.Shapes.tagged;

import gopher.value.component.Shapes.Field;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtException;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

/** The forms of dialogs and their parts. */
public final class DialogShapes {
    private static final int MAX_WIDTH = 1024;
    private static final int MAX_BODY = 256;
    private static final int MAX_LINES_HEIGHT = 512;

    private final Shape action;
    private final Shape button;
    private final Shape body;
    private final Shape input;
    private final Shape base;
    private final Shape kinds;
    private final Shape dialog;

    DialogShapes(RegistryShapes registries) {
        Shape text = registries.text;
        Shape anyDialog = storedOnly(this::normaliseReference);
        Shape anything = storedOnly(value -> value);
        action = tagged(registries.entry("dialog_action_type"), Map.of(
                "minecraft:open_url", record(required("url", STRING)),
                "minecraft:run_command", record(required("command", STRING)),
                "minecraft:suggest_command", record(required("command", STRING)),
                "minecraft:show_dialog", record(required("dialog", anyDialog)),
                "minecraft:change_page", record(required("page", between(1, Integer.MAX_VALUE))),
                "minecraft:copy_to_clipboard", record(required("value", STRING)),
                "minecraft:custom", record(required("id", Shapes.IDENTIFIER), optional("payload", anything)),
                "minecraft:dynamic/run_command", record(required("template", STRING)),
                "minecraft:dynamic/custom",
                record(required("id", Shapes.IDENTIFIER), optional("additions", Shapes.COMPOUND))));
        button = record(
                required("label", text),
                optional("tooltip", text),
                defaulted("width", between(1, MAX_WIDTH), 150),
                optional("action", action));
        Shape message = record(required("contents", text), defaulted("width", between(1, MAX_WIDTH), 200));
        body = tagged(registries.entry("dialog_body_type"), Map.of(
                "minecraft:plain_message", message,
                "minecraft:item", record(
                        required("item", registries.item),
                        optional("description", message),
                        defaulted("show_decorations", BOOL, true),
                        defaulted("show_tooltip", BOOL, true),
                        defaulted("width", between(1, MAX_BODY), 16),
                        defaulted("height", between(1, MAX_BODY), 16))));
        input = tagged(registries.entry("input_control_type"), inputs(text));
        Field[] common = {
            required("title", text),
            optional("external_title", text),
            defaulted("can_close_with_escape", BOOL, true),
            defaulted("pause", BOOL, true),
            defaulted("after_action", names("close", "none", "wait_for_response"), "close"),
            defaulted("body", compact(body), List.of()),
            defaulted("inputs", list(input), List.of())};
        base = record(common);
        kinds = tagged(registries.entry("dialog_type"), types(common, anyDialog));
        dialog = new Shape() {
            @Override
            public Object normalise(Object value) {
                return requireContinuing((Compound) kinds.normalise(value));
            }

            @Override
            public Object read(Wire in) {
                return kinds.read(in);
            }

            @Override
            public Shape layout(String type) {
                return kinds.layout(type);
            }
        };
    }

    private static Compound requireContinuing(Compound dialog) {
        if (dialog.flag("pause", true) && "none".equals(dialog.string("after_action"))) {
            throw new NbtException("a dialog that pauses the game must close or wait after an action");
        }
        return dialog;
    }

    private Object normaliseReference(Object value) {
        return value instanceof String ? Vocabulary.identifier(value) : dialog.normalise(value);
    }

    private static Map<String, Shape> inputs(Shape text) {
        Field key = required("key", STRING);
        Field width = defaulted("width", between(1, MAX_WIDTH), 200);
        Field label = required("label", text);
        Field labelVisible = defaulted("label_visible", BOOL, true);
        return Map.of(
                "minecraft:text", record(key, width, label, labelVisible,
                        defaulted("initial", STRING, ""),
                        defaulted("max_length", between(1, Integer.MAX_VALUE), 32),
                        optional("multiline", record(
                                optional("max_lines", between(1, Integer.MAX_VALUE)),
                                optional("height", between(1, MAX_LINES_HEIGHT))))),
                "minecraft:boolean", record(key, label,
                        defaulted("initial", BOOL, false),
                        defaulted("on_true", STRING, "true"),
                        defaulted("on_false", STRING, "false")),
                "minecraft:number_range", record(key, width, label,
                        defaulted("label_format", STRING, "options.generic_value"),
                        required("start", FLOAT),
                        required("end", FLOAT),
                        optional("initial", FLOAT),
                        optional("step", FLOAT)),
                "minecraft:single_option", record(key, width, label, labelVisible,
                        required("options", list(record(
                                required("id", STRING),
                                optional("display", text),
                                defaulted("initial", BOOL, false))))));
    }

    private Map<String, Shape> types(Field[] common, Shape anyDialog) {
        Field exit = optional("exit_action", button);
        Field columns = defaulted("columns", between(1, Integer.MAX_VALUE), 2);
        Field buttonWidth = defaulted("button_width", between(1, MAX_WIDTH), 150);
        Compound close = Compound.of("label", Compound.of("translate", "gui.ok"));
        Map<String, Shape> types = new HashMap<>();
        types.put("minecraft:notice", with(common, defaulted("action", button, close)));
        types.put("minecraft:confirmation", with(common, required("yes", button), required("no", button)));
        types.put("minecraft:multi_action", with(common, required("actions", list(button)), exit, columns));
        types.put("minecraft:server_links", with(common, exit, columns, buttonWidth));
        types.put("minecraft:dialog_list",
                with(common, required("dialogs", dialogs(anyDialog)), exit, columns, buttonWidth));
        return types;
    }

    private static Shape with(Field[] common, Field... own) {
        List<Field> fields = new ArrayList<>(List.of(common));
        fields.addAll(List.of(own));
        return record(fields.toArray(Field[]::new));
    }

    /** A tag, or dialogs by name or in full. */
    private static Shape dialogs(Shape anyDialog) {
        Shape list = compact(anyDialog);
        return storedOnly(value -> value instanceof String name && name.startsWith("#")
                ? "#" + Vocabulary.identifier(name.substring(1)) : list.normalise(value));
    }

    public Shape action() {
        return action;
    }

    public Shape button() {
        return button;
    }

    public Shape body() {
        return body;
    }

    public Shape input() {
        return input;
    }

    /** What all kinds of dialogs have in common. */
    public Shape base() {
        return base;
    }

    public Shape dialog() {
        return dialog;
    }

    /** What makes a dialog the kind it is, checked apart from the common part. */
    public Compound normaliseType(Compound type) {
        Compound complete = (Compound) dialog.normalise(type.with("title", ""));
        return complete.without("title");
    }
}
