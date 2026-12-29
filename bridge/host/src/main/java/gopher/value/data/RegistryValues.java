package gopher.value.data;

import com.google.gson.JsonNull;
import com.google.gson.JsonObject;
import gopher.boot.HostContext;
import gopher.synth.HostObject;
import gopher.value.Values;
import gopher.value.component.Shape;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtJson;
import io.papermc.paper.dialog.Dialog;
import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryBuilderFactory;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.TypedKey;
import io.papermc.paper.registry.holder.RegistryHolder;
import io.papermc.paper.registry.set.RegistrySet;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.function.Consumer;
import net.kyori.adventure.key.Key;
import org.bukkit.Keyed;
import org.bukkit.MusicInstrument;
import org.bukkit.Sound;
import org.bukkit.inventory.meta.trim.TrimMaterial;
import org.bukkit.inventory.meta.trim.TrimPattern;

/** Values that plugins make where the game expects an entry of a registry. */
public final class RegistryValues {
    private static final String DATA = "io.papermc.paper.registry.data.";
    private static final String HOLDER = "io.papermc.paper.registry.holder.RegistryHolder$";

    /** The builders by registry. Some only exist in newer versions of the API. */
    private static final Map<String, String> BUILDERS = Map.ofEntries(
            entry("sound_event", "SoundEvent"), entry("instrument", "Instrument"),
            entry("trim_material", "TrimMaterial"), entry("trim_pattern", "TrimPattern"),
            entry("dialog", "dialog.Dialog"), entry("enchantment", "Enchantment"),
            entry("damage_type", "DamageType"), entry("painting_variant", "PaintingVariant"),
            entry("banner_pattern", "BannerPattern"), entry("jukebox_song", "JukeboxSong"),
            entry("cat_variant", "CatType"), entry("frog_variant", "FrogVariant"),
            entry("chicken_variant", "ChickenVariant"), entry("cow_variant", "CowVariant"),
            entry("pig_variant", "PigVariant"), entry("wolf_variant", "WolfVariant"),
            entry("zombie_nautilus_variant", "ZombieNautilusVariant"),
            entry("cat_sound_variant", "CatSoundVariant"), entry("chicken_sound_variant", "ChickenSoundVariant"),
            entry("cow_sound_variant", "CowSoundVariant"), entry("pig_sound_variant", "PigSoundVariant"),
            entry("wolf_sound_variant", "WolfSoundVariant"),
            entry("decorated_pot_pattern", "DecoratedPotPattern"),
            entry("sulfur_cube_archetype", "SulfurCubeArchetype"),
            entry("timeline", "Timeline"), entry("world_clock", "WorldClock"));

    /** Entries of these can be part of an item, without a name. */
    private static final Set<String> INLINE =
            Set.of("sound_event", "instrument", "trim_material", "trim_pattern", "dialog");

    private static Map.Entry<String, String> entry(String registry, String type) {
        return Map.entry(registry, DATA + type + "RegistryEntry$Builder");
    }

    private RegistryValues() {}

    public static void install(HostContext context) {
        String[] traits = {Service.class.getName()};
        context.provider(DATA + "RegistryBuilderProvider", Object.class.getName(), traits);
        context.provider(DATA + "InlinedRegistryBuilderProvider", Object.class.getName(), traits);
        context.provider("io.papermc.paper.registry.set.RegistrySetProvider", Object.class.getName(), traits);
    }

    private static String path(RegistryKey<?> registry) {
        return registry.key().value();
    }

    private static Object builder(RegistryKey<?> registry, Object start) {
        String type = BUILDERS.get(path(registry));
        if (type == null) {
            throw new IllegalArgumentException("entries of " + registry.key() + " cannot be made in place");
        }
        Class<?> builder = Values.current().host().synthesizer().load(type);
        Shape shape = INLINE.contains(path(registry))
                ? Values.current().shapes().definition(path(registry)) : EntryShape.of(path(registry));
        return Builders.create(builder, shape, start);
    }

    /** Lets a plugin fill a builder and makes a value out of it. */
    @SuppressWarnings("unchecked")
    static <T extends Keyed> T create(RegistryKey<T> registry, Consumer<?> content) {
        return Elements.inline((Class<T>) Elements.typeOf(registry), (Compound) Builders.draft(fill(registry, content)).checked());
    }

    /** Lets a plugin fill a builder for an entry of a registry, and returns the builder. */
    @SuppressWarnings("unchecked")
    public static Object fill(RegistryKey<?> registry, Consumer<?> content) {
        List<Object> used = new ArrayList<>(1);
        Object factory = HostContext.current().synthesizer().create(RegistryBuilderFactory.class.getName(),
                new Request(registry, used), Factory.class.getName());
        ((Consumer<Object>) content).accept(factory);
        if (used.isEmpty()) {
            throw new IllegalStateException("the plugin asked for no builder");
        }
        return used.getLast();
    }

    /** A builder that has everything that an entry has. */
    public static Object builderOf(TypedKey<?> key) {
        return builder(key.registryKey(), definition(key));
    }

    /** What a builder makes, without what is still the same as in the entry that it began with. The entry may be null. */
    public static JsonObject changes(Object builder, TypedKey<?> entry) {
        Compound made = (Compound) Builders.draft(builder).checked();
        Compound was = entry == null ? Compound.EMPTY : definition(entry);
        JsonObject changes = new JsonObject();
        made.forEach((field, value) -> {
            if (!was.has(field) || !Nbt.equal(was.get(field), value)) {
                changes.add(field, NbtJson.toJson(value, true));
            }
        });
        was.forEach((field, value) -> {
            if (!made.has(field)) {
                changes.add(field, JsonNull.INSTANCE);
            }
        });
        return changes;
    }

    private record Request(RegistryKey<?> registry, List<Object> used) {}

    public static final class Factory {
        private Factory() {}

        private static Object hand(Object self, Object start) {
            Request request = HostObject.stateOf(self);
            Object builder = builder(request.registry, start);
            request.used.add(builder);
            return builder;
        }

        public static Object empty(Object self) {
            return hand(self, null);
        }

        public static Object copyFrom(Object self, TypedKey<?> key) {
            return hand(self, definition(key));
        }
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private static Compound definition(TypedKey<?> key) {
        Object element = RegistryAccess.registryAccess().getRegistry((RegistryKey) key.registryKey())
                .getOrThrow(key.key());
        Compound definition = (Compound) NbtJson.fromJson(Elements.definition(element));
        return definition.isEmpty() ? Compound.of("sound_id", key.key().asString()) : definition;
    }

    /** The methods of the services, some of which only exist in some versions. */
    public static final class Service {
        private Service() {}

        public static <T extends Keyed> T create(Object self, RegistryKey<T> registry, Consumer<?> content) {
            return RegistryValues.create(registry, content);
        }

        public static MusicInstrument createInstrument(Object self, Consumer<?> content) {
            return RegistryValues.create(RegistryKey.INSTRUMENT, content);
        }

        public static Dialog createDialog(Object self, Consumer<?> content) {
            return RegistryValues.create(RegistryKey.DIALOG, content);
        }

        public static TrimMaterial createTrimMaterial(Object self, Consumer<?> content) {
            return RegistryValues.create(RegistryKey.TRIM_MATERIAL, content);
        }

        public static TrimPattern createTrimPattern(Object self, Consumer<?> content) {
            return RegistryValues.create(RegistryKey.TRIM_PATTERN, content);
        }

        public static Object createTransientReferenceHolder(Object self, TypedKey<?> key) {
            return holder(key.registryKey(), key.key().asString());
        }

        public static Object registryHolderSetBuilder(Object self, RegistryKey<?> registry) {
            return holders(registry);
        }
    }

    /** An entry by name, or a value with a definition of its own. */
    private record Held(RegistryKey<?> registry, Object stored) {}

    private record Holders(RegistryKey<?> registry, List<Object> stored) {}

    public static RegistryHolder<?, ?> holder(RegistryKey<?> registry, Object stored) {
        return HostContext.current().synthesizer().create(HOLDER + (stored instanceof String ? "Reference" : "Inlined"),
                new Held(registry, stored), Holder.class.getName());
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    public static RegistryHolder<?, ?> inlined(RegistryKey<?> registry, Consumer<?> content) {
        return holder(registry, Elements.stored(create((RegistryKey) registry, content)));
    }

    /** A builder for a set of entries, with or without names. */
    public static Object holders(RegistryKey<?> registry) {
        return HostContext.current().synthesizer().create("io.papermc.paper.registry.set.RegistryHolderSetBuilder",
                new Holders(registry, new ArrayList<>()), HolderSet.class.getName());
    }

    static Object stored(RegistryHolder<?, ?> holder) {
        return HostObject.<Held>stateOf(holder).stored;
    }

    public static final class Holder {
        private Holder() {}

        private static Held held(Object self) {
            return HostObject.stateOf(self);
        }

        public static RegistryKey<?> registryKey(Object self) {
            return held(self).registry;
        }

        public static TypedKey<?> key(Object self) {
            return TypedKey.create(held(self).registry, Key.key((String) held(self).stored));
        }

        @SuppressWarnings({"unchecked", "rawtypes"})
        public static Object value(Object self) {
            return Elements.require((Class) Elements.typeOf(held(self).registry), held(self).stored);
        }

        /** Builders extend the type of the entries they build. */
        public static Object entry(Object self) {
            Object stored = held(self).stored;
            return builder(held(self).registry, stored instanceof String ? definition(key(self)) : stored);
        }

        public static boolean equals(Object self, Object other) {
            return other instanceof HostObject object && object.gopher$state() instanceof Held held
                    && held.registry.equals(held(self).registry) && Nbt.equal(held.stored, held(self).stored);
        }

        public static int hashCode(Object self) {
            return Nbt.hash(held(self).stored);
        }

        public static String toString(Object self) {
            return "RegistryHolder[" + held(self).stored + "]";
        }
    }

    public static final class HolderSet {
        private HolderSet() {}

        private static Holders holders(Object self) {
            return HostObject.stateOf(self);
        }

        public static Object add(Object self, Object element) {
            holders(self).stored.add(Forms.toStored(element));
            return self;
        }

        public static Object add(Object self, TypedKey<?> key) {
            holders(self).stored.add(key.key().asString());
            return self;
        }

        public static Object add(Object self, Consumer<?> content) {
            holders(self).stored.add(Elements.stored(RegistryValues.create(element(self), content)));
            return self;
        }

        @SuppressWarnings("unchecked")
        private static RegistryKey<Keyed> element(Object self) {
            return (RegistryKey<Keyed>) holders(self).registry;
        }

        public static Object build(Object self) {
            return HostContext.current().synthesizer().create("io.papermc.paper.registry.set.RegistryHolderSet",
                    holders(self), Holding.class.getName());
        }
    }

    public static final class Holding {
        private Holding() {}

        private static Holders held(Object self) {
            return HostObject.stateOf(self);
        }

        public static RegistryKey<?> registryKey(Object self) {
            return held(self).registry;
        }

        public static int size(Object self) {
            return held(self).stored.size();
        }

        public static Collection<?> holders(Object self) {
            return held(self).stored.stream().map(stored -> holder(held(self).registry, stored)).toList();
        }
    }

    /** Entries by name, or the values themselves when at least one has no name. */
    static <T extends Keyed> RegistrySet<T> set(RegistryKey<T> registry, Object stored) {
        List<Object> elements = Nbt.elements(stored);
        boolean named = elements == null ? stored instanceof String
                : elements.stream().allMatch(String.class::isInstance);
        if (named) {
            return Forms.toKeySet(registry, stored);
        }
        @SuppressWarnings("unchecked")
        Class<T> type = (Class<T>) Elements.typeOf(registry);
        return RegistrySet.valueSet(registry, (elements == null ? List.of(stored) : elements).stream()
                .map(element -> Elements.require(type, element)).toList());
    }

    /** Sounds may be given by name, as a holder or through a builder of their own. */
    public static final class InstrumentBuilder {
        private InstrumentBuilder() {}

        public static Object soundEvent(Object self, Consumer<?> content) {
            Sound sound = RegistryValues.create(RegistryKey.SOUND_EVENT, content);
            Builders.draft(self).set("sound_event", Elements.stored(sound));
            return self;
        }
    }
}
