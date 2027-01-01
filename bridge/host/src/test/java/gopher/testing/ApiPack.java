package gopher.testing;

import java.io.IOException;
import java.lang.classfile.Attributes;
import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassModel;
import java.lang.classfile.CodeElement;
import java.lang.classfile.FieldModel;
import java.lang.classfile.Opcode;
import java.lang.classfile.instruction.ConstantInstruction;
import java.lang.classfile.instruction.FieldInstruction;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.jar.JarFile;

/** Makes a version pack without any data of Mojang: it knows only the keys that the API itself names. */
final class ApiPack {
    private static final String REGISTRY_KEY = "io/papermc/paper/registry/RegistryKey";

    /** Classes that hold the constants of a registry when the element type does not. */
    private static final Map<String, String> HOLDERS = Map.of(
            "game_rule", "org/bukkit/GameRules",
            "data_component_type", "io/papermc/paper/datacomponent/DataComponentTypes",
            "decorated_pot_pattern", "io/papermc/paper/block/pot/PotPatternTypes",
            "point_of_interest_type", "io/papermc/paper/entity/poi/PoiTypes",
            "world_clock", "io/papermc/paper/world/WorldClocks",
            "timeline", "io/papermc/paper/world/Timelines");

    /** Kinds of values that items and dialogs are made of, which the API does not name. */
    private static final Map<String, List<String>> UNNAMED = Map.of(
            "data_component_type", List.of("bees", "block_entity_data", "bucket_entity_data", "container_loot",
                    "creative_slot_lock", "custom_data", "debug_stick_state", "entity_data", "lock",
                    "map_decorations"),
            "consume_effect_type", List.of("apply_effects", "clear_all_effects", "play_sound", "remove_effects",
                    "teleport_randomly"),
            "dialog_type", List.of("confirmation", "dialog_list", "multi_action", "notice", "server_links"),
            "dialog_body_type", List.of("item", "plain_message"),
            "dialog_action_type", List.of("change_page", "copy_to_clipboard", "custom", "dynamic/custom",
                    "dynamic/run_command", "open_url", "run_command", "show_dialog", "suggest_command"),
            "input_control_type", List.of("boolean", "number_range", "single_option", "text"));

    private ApiPack() {}

    static byte[] of(Path apiJar) throws IOException {
        Map<String, List<String>> registries = new LinkedHashMap<>();
        try (JarFile jar = new JarFile(apiJar.toFile())) {
            ClassModel keys = read(jar, REGISTRY_KEY);
            Map<String, String> paths = constants(keys);
            for (FieldModel field : keys.fields()) {
                String path = paths.get(field.fieldName().stringValue());
                if (path != null && field.findAttribute(Attributes.signature()).isPresent()) {
                    String signature =
                            field.findAttribute(Attributes.signature()).orElseThrow().signature().stringValue();
                    ClassModel type = read(jar, HOLDERS.getOrDefault(path, elementType(signature)));
                    Set<String> names = new LinkedHashSet<>(type == null ? List.of() : constants(type).values());
                    registries.put(path, new ArrayList<>(names));
                }
            }
        }
        UNNAMED.forEach((path, names) -> {
            List<String> known = registries.computeIfAbsent(path, missing -> new ArrayList<>());
            names.stream().filter(name -> !known.contains(name)).forEach(known::add);
        });
        // The API does not say which blocks have something inside. One of them is enough for what is the same with all.
        Map<String, List<Integer>> blockEntities = Map.of("barrel", List.of(registries.get("block").indexOf("barrel")));
        return PackWriter.join(PackWriter.tables(registries, blockEntities), PackWriter.datapack(Map.of()));
    }

    private static ClassModel read(JarFile jar, String name) throws IOException {
        var entry = jar.getJarEntry(name + ".class");
        return entry == null ? null : ClassFile.of().parse(jar.getInputStream(entry).readAllBytes());
    }

    /** RegistryKey&lt;Sound&gt; is written as Lio/.../RegistryKey&lt;Lorg/bukkit/Sound;&gt;; in the class file. */
    private static String elementType(String signature) {
        String argument = signature.substring(signature.indexOf('<') + 2);
        int end = Math.min(argument.indexOf(';'), argument.indexOf('<') < 0 ? Integer.MAX_VALUE : argument.indexOf('<'));
        return argument.substring(0, end);
    }

    /** Static fields and the last string that was loaded before each was assigned. */
    private static Map<String, String> constants(ClassModel type) {
        Map<String, String> keys = new HashMap<>();
        type.methods().stream().filter(method -> method.methodName().equalsString("<clinit>")).forEach(method -> {
            String text = null;
            for (CodeElement element : method.code().orElseThrow()) {
                if (element instanceof ConstantInstruction constant && constant.constantValue() instanceof String loaded) {
                    text = loaded;
                } else if (element instanceof FieldInstruction field && field.opcode() == Opcode.PUTSTATIC) {
                    if (text != null && text.matches("[a-z0-9_./-]+")) {
                        keys.put(field.name().stringValue(), text);
                    }
                    text = null;
                }
            }
        });
        return keys;
    }
}
