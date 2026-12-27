package gopher.extractor;

import static gopher.extractor.Reflect.asInt;
import static gopher.extractor.Reflect.constants;
import static gopher.extractor.Reflect.game;
import static gopher.extractor.Reflect.gameOrNull;
import static gopher.extractor.Reflect.read;
import static gopher.extractor.Reflect.simpleName;

import java.io.IOException;
import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassModel;
import java.lang.classfile.CodeElement;
import java.lang.classfile.MethodModel;
import java.lang.classfile.instruction.ConstantInstruction;
import java.lang.classfile.instruction.InvokeInstruction;
import java.lang.constant.ClassDesc;
import java.lang.reflect.Field;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.List;
import java.util.TreeMap;
import java.util.jar.JarFile;

/** Enumerations whose order or numbers reach the network. */
final class EnumTables {
    private static final List<String> COMMON = List.of("core.Direction", "core.Direction$Axis", "world.entity.Pose", "world.entity.EquipmentSlot",
        "world.entity.EquipmentSlotGroup", "world.entity.HumanoidArm", "world.level.GameType", "world.Difficulty", "world.item.DyeColor",
        "world.item.Rarity", "world.item.ItemUseAnimation", "sounds.SoundSource", "ChatFormatting",
        "world.level.block.state.properties.NoteBlockInstrument", "world.level.material.PushReaction", "world.level.levelgen.Heightmap$Types",
        "world.entity.ai.attributes.AttributeModifier$Operation", "world.level.block.SupportType", "world.level.pathfinder.PathComputationType",
        "world.level.LightLayer", "world.scores.DisplaySlot", "world.level.levelgen.GenerationStep$Decoration", "world.entity.EntitySpawnReason",
        "world.inventory.RecipeBookType", "world.InteractionHand", "world.BossEvent$BossBarColor", "world.BossEvent$BossBarOverlay",
        "advancements.AdvancementType", "world.level.block.Rotation", "world.level.block.Mirror", "world.level.block.state.properties.StructureMode");
    private static final byte[] READ_ENUM = "readEnum".getBytes(StandardCharsets.UTF_8);

    private final Pack pack;

    EnumTables(Pack pack) {
        this.pack = pack;
    }

    void enums() throws IOException {
        TreeMap<String, Class<?>> onlyOnNetwork = networkEnums();
        for (String name : COMMON) {
            Class<?> type = gameOrNull(name);
            if (type == null || !type.isEnum()) {
                pack.warn("enum " + name + " not found");
                continue;
            }
            onlyOnNetwork.remove(simpleName(type));
            boolean push = name.equals("world.level.material.PushReaction");
            row(type, push ? StateTable.PUSH_REACTIONS : Arrays.stream(constants(type)).map(Game::enumName).toList());
        }
        onlyOnNetwork.values().forEach(type -> row(type, Arrays.stream(constants(type)).map(Game::enumName).toList()));
    }

    private void row(Class<?> type, List<String> values) {
        pack.table("enum")
            .string("name", simpleName(type))
            .strings("values", values)
            .strings("constants", Arrays.stream(constants(type)).map(c -> ((Enum<?>) c).name()).toList())
            .end();
    }

    private static TreeMap<String, Class<?>> networkEnums() throws IOException {
        TreeMap<String, Class<?>> found = new TreeMap<>();
        try (JarFile jar = new JarFile(Game.jarPath().toFile())) {
            for (var entry : (Iterable<java.util.jar.JarEntry>) jar.stream()::iterator) {
                if (!entry.getName().startsWith("net/minecraft/") || !entry.getName().endsWith(".class")) {
                    continue;
                }
                byte[] bytes = jar.getInputStream(entry).readAllBytes();
                if (contains(bytes, READ_ENUM)) {
                    collectEnums(ClassFile.of().parse(bytes), found);
                }
            }
        }
        return found;
    }

    private static boolean contains(byte[] text, byte[] word) {
        for (int i = 0; i <= text.length - word.length; i++) {
            if (text[i] == word[0] && Arrays.equals(text, i, i + word.length, word, 0, word.length)) {
                return true;
            }
        }
        return false;
    }

    private static void collectEnums(ClassModel type, TreeMap<String, Class<?>> found) {
        for (MethodModel method : type.methods()) {
            if (method.code().isEmpty()) {
                continue;
            }
            ClassDesc lastClass = null;
            for (CodeElement element : method.code().get()) {
                if (element instanceof ConstantInstruction constant && constant.constantValue() instanceof ClassDesc c) {
                    lastClass = c;
                } else if (element instanceof InvokeInstruction call && lastClass != null && isEnumReader(call.name().stringValue())) {
                    Class<?> read = Reflect.external(lastClass.descriptorString().replaceAll("^L|;$", "").replace('/', '.'));
                    found.put(simpleName(read), read);
                    lastClass = null;
                }
            }
        }
    }

    private static boolean isEnumReader(String method) {
        return method.equals("readEnum") || method.equals("readEnumSet");
    }

    void numbers() {
        Pack.Table t = pack.table("constant");
        for (String holder : List.of("world.level.block.LevelEvent", "world.entity.EntityEvent", "network.protocol.game.ClientboundAnimatePacket")) {
            Class<?> type = game(holder);
            for (Field field : type.getDeclaredFields()) {
                boolean number = field.getType() == int.class || field.getType() == byte.class;
                if (Reflect.isStatic(field.getModifiers()) && number) {
                    t.string("class", simpleName(type)).string("name", field.getName()).int32("value", asInt(read(field, null))).end();
                }
            }
        }
    }
}
