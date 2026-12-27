package gopher.value.meta;

import com.google.common.base.CaseFormat;
import gopher.boot.HostContext;
import gopher.synth.ClassSpec;
import gopher.synth.HostObject;
import gopher.synth.MethodRef;
import gopher.value.AliasedClasses;
import gopher.value.Values;
import gopher.value.component.Shape;
import gopher.value.data.Elements;
import gopher.value.data.Forms;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.storage.ConfigForms;
import io.papermc.paper.registry.RegistryKey;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.Collection;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.bukkit.JukeboxSong;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.Tag;
import org.bukkit.configuration.serialization.ConfigurationSerializable;
import org.bukkit.configuration.serialization.ConfigurationSerialization;
import org.bukkit.inventory.meta.components.CustomModelDataComponent;
import org.bukkit.inventory.meta.components.EquippableComponent;
import org.bukkit.inventory.meta.components.FoodComponent;
import org.bukkit.inventory.meta.components.JukeboxPlayableComponent;
import org.bukkit.inventory.meta.components.ToolComponent;
import org.bukkit.inventory.meta.components.UseCooldownComponent;

/** The parts of item meta that plugins read, change and hand back. */
public final class MetaComponents {
    private static final String PACKAGE = "gopher.impl.meta.";
    private static final float ONE_TICK = 0.05f;

    /** The names in configuration files. */
    private static final Map<Class<?>, String> ALIASES = Map.of(
            CustomModelDataComponent.class, "CustomModelData",
            EquippableComponent.class, "Equippable",
            FoodComponent.class, "Food",
            JukeboxPlayableComponent.class, "JukeboxPlayable",
            ToolComponent.class, "Tool",
            ToolComponent.ToolRule.class, "ToolRule",
            UseCooldownComponent.class, "UseCooldown");
    /** What a component starts with where the item has none, so a plugin may set only a part of it. */
    private static final Map<Class<?>, Compound> STARTS = Map.of(
            EquippableComponent.class, Compound.of("slot", "head"),
            FoodComponent.class, Compound.builder().put("nutrition", 0).put("saturation", 0f).build(),
            ToolComponent.class, Compound.of("rules", List.of()),
            UseCooldownComponent.class, Compound.of("seconds", ONE_TICK));
    private static final Map<String, String> RENAMED = Map.of("model", "asset_id", "cooldown_seconds", "seconds");
    private static final List<String> PREFIXES = List.of("get", "set", "is");

    private MetaComponents() {}

    /** The current content and its shape, which decides about what is not there. */
    static final class Content {
        private Object value;
        private final Shape shape;

        Content(Object value, Shape shape) {
            this.value = value;
            this.shape = shape;
        }
    }

    public static void install(HostContext context) {
        ALIASES.forEach((type, alias) -> {
            String leaf = PACKAGE + type.getSimpleName();
            ClassSpec spec = ClassSpec.named(leaf + "Base").implementing(type.getName())
                    .genericBody(MetaComponents.class.getName());
            if (type == JukeboxPlayableComponent.class) {
                spec.traits(Jukebox.class.getName());
            }
            if (type == ToolComponent.class) {
                spec.traits(Rules.class.getName());
            }
            AliasedClasses.alias(context, spec.traits(Common.class.getName()), leaf, alias);
        });
    }

    public static void registerSerialization() {
        Map<String, Class<? extends ConfigurationSerializable>> readers = Map.of(
                "CustomModelData", Stored.CustomModelData.class, "Equippable", Stored.Equippable.class,
                "Food", Stored.Food.class, "JukeboxPlayable", Stored.JukeboxPlayable.class,
                "Tool", Stored.Tool.class, "ToolRule", Stored.ToolRule.class, "UseCooldown", Stored.UseCooldown.class);
        readers.forEach((alias, reader) -> ConfigurationSerialization.registerClass(reader, alias));
    }

    private static Shape shapeOf(Class<?> type) {
        var shapes = Values.current().shapes();
        return switch (ALIASES.get(type)) {
            case "CustomModelData" -> shapes.shape("minecraft:custom_model_data");
            case "Equippable" -> shapes.shape("minecraft:equippable");
            case "Food" -> shapes.shape("minecraft:food");
            case "JukeboxPlayable" -> shapes.shape("minecraft:jukebox_playable");
            case "Tool" -> shapes.shape("minecraft:tool");
            case "ToolRule" -> shapes.shape("minecraft:tool").field("rules").element();
            default -> shapes.shape("minecraft:use_cooldown");
        };
    }

    static <T> T of(Class<T> type, Object value) {
        Object component = HostContext.current().synthesizer().create(PACKAGE + type.getSimpleName());
        Object start = value.equals(Compound.EMPTY) ? STARTS.getOrDefault(type, Compound.EMPTY) : value;
        ((HostObject) component).gopher$state(new Content(start, shapeOf(type)));
        return type.cast(component);
    }

    static JukeboxPlayableComponent jukebox(Object song) {
        return of(JukeboxPlayableComponent.class, song);
    }

    private static Content content(Object component) {
        return HostObject.stateOf(component);
    }

    /** The value as it is, which the meta checks when it takes it. */
    public static Object stored(Object component) {
        return component == null ? null : content(component).value;
    }

    private interface Accessor {
        Object run(Object self, Object[] arguments);
    }

    public static MethodHandle bind(MethodRef ref) throws ReflectiveOperationException {
        Method method = Class.forName(ref.owner(), false, MetaComponents.class.getClassLoader())
                .getMethod(ref.name(), ref.type().parameterArray());
        String field = field(ref.name());
        Accessor accessor = ref.arity() == 0
                ? (self, arguments) -> read(content(self), field, method)
                : (self, arguments) -> {
                    write(content(self), field, arguments[0]);
                    return null;
                };
        return MethodHandles.lookup().findVirtual(Accessor.class, "run",
                MethodType.methodType(Object.class, Object.class, Object[].class)).bindTo(accessor);
    }

    private static String field(String method) {
        String name = method;
        for (String prefix : PREFIXES) {
            if (method.startsWith(prefix)) {
                name = method.substring(prefix.length());
                break;
            }
        }
        String snake = CaseFormat.UPPER_CAMEL.to(CaseFormat.LOWER_UNDERSCORE,
                Character.toUpperCase(name.charAt(0)) + name.substring(1));
        return RENAMED.getOrDefault(snake, snake);
    }

    private static Object read(Content content, String field, Method method) {
        Object part = ((Compound) content.value).get(field);
        Object known = part == null ? content.shape.fallback(field) : part;
        if (known != null && field.equals("blocks")) {
            return BlockSets.materials(BlockSets.expanded(known));
        }
        if (known != null && field.equals("allowed_entities")) {
            return Forms.toKeySet(RegistryKey.ENTITY_TYPE, known).resolve(Registry.ENTITY_TYPE);
        }
        if (field.equals("rules")) {
            List<Object> rules = new ArrayList<>();
            ((Compound) content.value).list(field).forEach(rule -> rules.add(of(ToolComponent.ToolRule.class, rule)));
            return rules;
        }
        return Forms.toJava(method.getGenericReturnType(), known, content.shape.field(field));
    }

    private static void write(Content content, String field, Object value) {
        Compound known = (Compound) content.value;
        Object stored = switch (value) {
            case null -> null;
            case Collection<?> elements when field.equals("rules") ->
                    elements.stream().map(MetaComponents::stored).toList();
            default -> Forms.toStored(value);
        };
        content.value = stored == null ? known.without(field) : known.with(field, stored);
    }

    public static final class Common {
        private Common() {}

        public static boolean equals(Object self, Object other) {
            return self.getClass().isInstance(other) && Nbt.equal(content(self).value, content(other).value);
        }

        public static int hashCode(Object self) {
            return Nbt.hash(content(self).value);
        }

        public static String toString(Object self) {
            return self.getClass().getSimpleName() + content(self).value;
        }

        public static Map<String, Object> serialize(Object self) {
            Map<String, Object> map = new LinkedHashMap<>();
            if (content(self).value instanceof Compound compound) {
                compound.forEach((key, value) -> map.put(key.replace('_', '-'), ConfigForms.toConfig(value)));
            }
            return map;
        }
    }

    public static final class Jukebox {
        private Jukebox() {}

        public static JukeboxSong getSong(Object self) {
            return Elements.require(JukeboxSong.class, content(self).value);
        }

        public static NamespacedKey getSongKey(Object self) {
            return NamespacedKey.fromString((String) content(self).value);
        }

        public static void setSong(Object self, JukeboxSong song) {
            content(self).value = Forms.toStored(song);
        }

        public static void setSongKey(Object self, NamespacedKey song) {
            content(self).value = song.toString();
        }

        public static Map<String, Object> serialize(Object self) {
            return Map.of("song", content(self).value);
        }
    }

    public static final class Rules {
        private Rules() {}

        private static ToolComponent.ToolRule add(Object self, Object blocks, Float speed, Boolean correctForDrops) {
            Compound rule = Compound.builder().put("blocks", blocks).put("speed", speed)
                    .put("correct_for_drops", correctForDrops).build();
            ToolComponent.ToolRule added = of(ToolComponent.ToolRule.class, rule);
            List<Object> rules = new ArrayList<>(((ToolComponent) self).getRules());
            rules.add(added);
            write(content(self), "rules", rules);
            return added;
        }

        public static ToolComponent.ToolRule addRule(Object self, Material block, Float speed, Boolean correct) {
            return add(self, Forms.toStored(block), speed, correct);
        }

        public static ToolComponent.ToolRule addRule(
                Object self, Collection<Material> blocks, Float speed, Boolean correct) {
            return add(self, Forms.toStored(blocks), speed, correct);
        }

        public static ToolComponent.ToolRule addRule(Object self, Tag<Material> tag, Float speed, Boolean correct) {
            return add(self, Forms.toStored(tag), speed, correct);
        }

        public static boolean removeRule(Object self, ToolComponent.ToolRule rule) {
            List<Object> rules = new ArrayList<>(((ToolComponent) self).getRules());
            boolean removed = rules.remove(rule);
            write(content(self), "rules", rules);
            return removed;
        }
    }

    /** Readers for configuration files, one for every alias. */
    public abstract static class Stored implements ConfigurationSerializable {
        private static ConfigurationSerializable read(Class<?> type, Map<String, Object> map) {
            Compound.Builder value = Compound.builder();
            map.forEach((key, element) -> {
                String field = key.replace('-', '_');
                if (!key.equals(ConfigurationSerialization.SERIALIZED_TYPE_KEY)) {
                    value.put(RENAMED.getOrDefault(field, field), ConfigForms.fromConfig(element));
                }
            });
            return (ConfigurationSerializable) of(type, shapeOf(type).normalise(value.build()));
        }

        public abstract static class CustomModelData extends Stored {
            public static ConfigurationSerializable deserialize(Map<String, Object> map) {
                return read(CustomModelDataComponent.class, map);
            }
        }

        public abstract static class Equippable extends Stored {
            public static ConfigurationSerializable deserialize(Map<String, Object> map) {
                return read(EquippableComponent.class, map);
            }
        }

        public abstract static class Food extends Stored {
            public static ConfigurationSerializable deserialize(Map<String, Object> map) {
                return read(FoodComponent.class, map);
            }
        }

        public abstract static class JukeboxPlayable extends Stored {
            public static ConfigurationSerializable deserialize(Map<String, Object> map) {
                return (ConfigurationSerializable) jukebox(ConfigForms.fromConfig(map.get("song")));
            }
        }

        public abstract static class Tool extends Stored {
            public static ConfigurationSerializable deserialize(Map<String, Object> map) {
                return read(ToolComponent.class, map);
            }
        }

        public abstract static class ToolRule extends Stored {
            public static ConfigurationSerializable deserialize(Map<String, Object> map) {
                return read(ToolComponent.ToolRule.class, map);
            }
        }

        public abstract static class UseCooldown extends Stored {
            public static ConfigurationSerializable deserialize(Map<String, Object> map) {
                return read(UseCooldownComponent.class, map);
            }
        }
    }
}
