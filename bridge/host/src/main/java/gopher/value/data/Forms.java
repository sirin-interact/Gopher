package gopher.value.data;

import static gopher.value.data.Elements.rawType;

import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import com.google.common.collect.ImmutableList;
import gopher.synth.HostObject;
import gopher.value.component.Shape;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.Snbt;
import gopher.value.profile.StoredProfiles;
import gopher.value.text.Texts;
import io.papermc.paper.potion.SuspiciousEffectEntry;
import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.TypedKey;
import io.papermc.paper.registry.data.client.ClientTextureAsset;
import io.papermc.paper.registry.holder.RegistryHolder;
import io.papermc.paper.registry.set.RegistryKeySet;
import io.papermc.paper.registry.set.RegistrySet;
import io.papermc.paper.registry.set.RegistryValueSet;
import io.papermc.paper.registry.tag.Tag;
import io.papermc.paper.registry.tag.TagKey;
import io.papermc.paper.text.Filtered;
import java.lang.reflect.ParameterizedType;
import java.lang.reflect.Type;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.nbt.api.BinaryTagHolder;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.ComponentLike;
import net.kyori.adventure.util.TriState;
import org.bukkit.Color;
import org.bukkit.DyeColor;
import org.bukkit.FireworkEffect;
import org.bukkit.Keyed;
import org.bukkit.NamespacedKey;
import org.bukkit.block.banner.Pattern;
import org.bukkit.block.banner.PatternType;
import org.bukkit.damage.DamageEffect;
import org.bukkit.inventory.EquipmentSlotGroup;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.ItemType;
import org.bukkit.inventory.meta.trim.ArmorTrim;
import org.bukkit.inventory.meta.trim.TrimMaterial;
import org.bukkit.inventory.meta.trim.TrimPattern;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;

/** Converts between the types of the API and the form that values have on disk. */
public final class Forms {
    private static final String TAG = "#";
    private static final int OPAQUE = 0xFF000000;

    private Forms() {}

    /** The type decides what becomes of the stored value. An absent value gives null. */
    public static Object toJava(Type type, Object stored, Shape shape) {
        Class<?> raw = rawType(type);
        if (stored == null) {
            return raw == TriState.class ? TriState.NOT_SET : null;
        }
        if (raw.isPrimitive() || Number.class.isAssignableFrom(raw) || raw == Boolean.class) {
            return number(raw, (Number) stored);
        }
        if (raw == Component.class) {
            return Texts.fromNbt(stored);
        }
        if (raw == String.class) {
            return stored;
        }
        if (raw == Key.class || raw == NamespacedKey.class) {
            return NamespacedKey.fromString(
                    stored instanceof Compound sound ? sound.string("sound_id") : (String) stored);
        }
        if (raw == Color.class) {
            return color((Number) stored);
        }
        if (raw == ClientTextureAsset.class) {
            return ClientTextureAsset.clientTextureAsset(Key.key((String) stored));
        }
        if (raw == DamageEffect.class) {
            return EntryValues.damageEffect((String) stored);
        }
        if (raw == EquipmentSlotGroup.class) {
            return EquipmentSlotGroup.getByName((String) stored);
        }
        if (type instanceof ParameterizedType generic) {
            Object converted = generic(raw, generic.getActualTypeArguments(), stored, shape);
            if (converted != null) {
                return converted;
            }
        }
        return object(raw, stored, shape);
    }

    private static Object number(Class<?> type, Number number) {
        if (type == boolean.class || type == Boolean.class) {
            return number.byteValue() != 0;
        }
        if (type == float.class || type == Float.class) {
            return number.floatValue();
        }
        if (type == double.class || type == Double.class) {
            return number.doubleValue();
        }
        return type == long.class || type == Long.class ? (Object) number.longValue() : (Object) number.intValue();
    }

    /** Colours are stored without an alpha channel unless they are transparent. */
    public static Color color(Number stored) {
        int value = stored.intValue();
        return (value & OPAQUE) == 0 ? Color.fromRGB(value) : Color.fromARGB(value);
    }

    public static int stored(Color color) {
        return (color.asARGB() & OPAQUE) == OPAQUE ? color.asRGB() : color.asARGB();
    }

    private static Object generic(Class<?> raw, Type[] arguments, Object stored, Shape shape) {
        Shape element = shape == null ? null : shape.element();
        if (raw == RegistryKeySet.class) {
            return toKeySet(Elements.registryOf(rawType(arguments[0])), stored);
        }
        if (raw == RegistrySet.class) {
            return RegistryValues.set(Elements.registryOf(rawType(arguments[0])), stored);
        }
        if (raw == RegistryHolder.class) {
            return RegistryValues.holder(Elements.registryOf(rawType(arguments[0])), stored);
        }
        if (raw == TypedKey.class) {
            return TypedKey.create(Elements.registryOf(rawType(arguments[0])), Key.key((String) stored));
        }
        if (raw == TagKey.class) {
            String tag = ((String) stored).substring(stored.toString().startsWith(TAG) ? 1 : 0);
            return TagKey.create(Elements.registryOf(rawType(arguments[0])), Key.key(tag));
        }
        if (raw == Filtered.class) {
            Compound text = stored instanceof Compound compound ? compound : Compound.of("raw", stored);
            return Filtered.of(
                    toJava(arguments[0], text.get("raw"), null), toJava(arguments[0], text.get("filtered"), null));
        }
        if (raw == Map.class) {
            Map<Object, Object> map = new LinkedHashMap<>();
            ((Compound) stored).forEach((key, value) ->
                    map.put(toJava(arguments[0], key, null), toJava(arguments[1], value, element)));
            return Collections.unmodifiableMap(map);
        }
        if (Collection.class.isAssignableFrom(raw)) {
            List<Object> elements = Nbt.elements(stored);
            List<Object> result = new ArrayList<>();
            for (Object value : elements == null ? List.of(stored) : elements) {
                result.add(toJava(arguments[0], value, element));
            }
            return raw == Set.class ? Collections.unmodifiableSet(new LinkedHashSet<>(result))
                    : Collections.unmodifiableList(result);
        }
        return null;
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private static Object object(Class<?> raw, Object stored, Shape shape) {
        if (raw == ItemStack.class) {
            return Stacks.fromTemplate((Compound) stored);
        }
        if (raw == ItemType.class) {
            return Elements.require(ItemType.class, stored instanceof Compound item ? item.get("id") : stored);
        }
        if (raw == TriState.class) {
            return TriState.byBoolean(((Number) stored).byteValue() != 0);
        }
        if (raw == UUID.class) {
            return uuid((int[]) stored);
        }
        if (Elements.registryOf(raw) != null) {
            return Elements.require((Class) raw, stored);
        }
        if (raw.isEnum()) {
            return EnumForms.find(raw, stored);
        }
        return stored instanceof Compound compound
                ? composite(raw, compound, shape) : ValueObjects.create(raw, stored, shape);
    }

    private static Object composite(Class<?> raw, Compound stored, Shape shape) {
        if (raw == PotionEffect.class) {
            return effect(stored);
        }
        if (raw == SuspiciousEffectEntry.class) {
            return SuspiciousEffectEntry.create(
                    Elements.require(PotionEffectType.class, stored.get("id")), stored.integer("duration", 160));
        }
        if (raw == FireworkEffect.class) {
            return explosion(stored);
        }
        if (raw == Pattern.class) {
            return new Pattern(EnumForms.find(DyeColor.class, stored.get("color")),
                    Elements.require(PatternType.class, stored.get("pattern")));
        }
        if (raw == ArmorTrim.class) {
            return new ArmorTrim(Elements.require(TrimMaterial.class, stored.get("material")),
                    Elements.require(TrimPattern.class, stored.get("pattern")));
        }
        if (raw == ProfileProperty.class) {
            return new ProfileProperty(stored.string("name"), stored.string("value"), stored.string("signature"));
        }
        return ValueObjects.create(raw, stored, shape);
    }

    public static PotionEffect effect(Compound stored) {
        return effect(Elements.require(PotionEffectType.class, stored.get("id")), stored);
    }

    private static PotionEffect effect(PotionEffectType type, Compound stored) {
        boolean particles = stored.flag("show_particles", true);
        Compound hidden = stored.compound("hidden_effect");
        return new PotionEffect(type, stored.integer("duration", 0), stored.integer("amplifier", 0) & 0xFF,
                stored.flag("ambient", false), particles, stored.flag("show_icon", particles),
                hidden == null ? null : effect(type, hidden));
    }

    public static Compound stored(PotionEffect effect) {
        return stored(effect, true);
    }

    private static Compound stored(PotionEffect effect, boolean named) {
        PotionEffect hidden = effect.getHiddenPotionEffect();
        return Compound.builder()
                .put("id", named ? Elements.stored(effect.getType()) : null)
                .put("amplifier", (byte) Math.clamp(effect.getAmplifier(), 0, 255))
                .put("duration", effect.getDuration())
                .put("ambient", effect.isAmbient())
                .put("show_particles", effect.hasParticles())
                .put("show_icon", effect.hasIcon())
                .put("hidden_effect", hidden == null ? null : stored(hidden, false))
                .build();
    }

    public static FireworkEffect explosion(Compound stored) {
        return FireworkEffect.builder()
                .with(EnumForms.find(FireworkEffect.Type.class, stored.get("shape")))
                .withColor(stored.list("colors").stream().map(color -> color((Number) color)).toList())
                .withFade(stored.list("fade_colors").stream().map(color -> color((Number) color)).toList())
                .trail(stored.flag("has_trail", false))
                .flicker(stored.flag("has_twinkle", false))
                .build();
    }

    public static Compound stored(FireworkEffect effect) {
        return Compound.builder()
                .put("shape", EnumForms.stored(effect.getType()))
                .put("colors", colors(effect.getColors()))
                .put("fade_colors", colors(effect.getFadeColors()))
                .put("has_trail", effect.hasTrail())
                .put("has_twinkle", effect.hasFlicker())
                .build();
    }

    private static Object colors(List<Color> colors) {
        return colors.stream().map(color -> color.asRGB()).toList();
    }

    /** A tag stays a tag, a single entry has no brackets. */
    public static <T extends Keyed> RegistryKeySet<T> toKeySet(RegistryKey<T> registry, Object stored) {
        if (stored instanceof String name && name.startsWith(TAG)) {
            return RegistryAccess.registryAccess().getRegistry(registry)
                    .getTag(TagKey.create(registry, Key.key(name.substring(1))));
        }
        List<Object> names = Nbt.elements(stored);
        List<TypedKey<T>> keys = new ArrayList<>();
        (names == null ? List.of(stored) : names).forEach(name ->
                keys.add(TypedKey.create(registry, Key.key((String) name))));
        return RegistrySet.keySet(registry, keys);
    }

    public static UUID uuid(int[] parts) {
        return new UUID((long) parts[0] << 32 | parts[1] & 0xFFFFFFFFL, (long) parts[2] << 32 | parts[3] & 0xFFFFFFFFL);
    }

    public static int[] stored(UUID id) {
        long high = id.getMostSignificantBits();
        long low = id.getLeastSignificantBits();
        return new int[] {(int) (high >> 32), (int) high, (int) (low >> 32), (int) low};
    }

    /** The class of the value decides about its stored form, which still has to be normalised. */
    public static Object toStored(Object value) {
        return switch (value) {
            case String text -> text;
            case Boolean flag -> Nbt.flag(flag);
            case Number number -> number;
            case HostObject object when object.gopher$state() instanceof ValueObjects.Stored stored -> stored.value();
            case ItemStack stack -> Stacks.toTemplate(stack);
            case Component text -> Texts.toNbt(text);
            case Key key -> key.asString();
            case Color color -> stored(color);
            case Tag<?> tag -> TAG + tag.tagKey().key().asString();
            case TagKey<?> tag -> TAG + tag.key().asString();
            case RegistryValueSet<?> set -> set.values().stream().map(Forms::toStored).toList();
            case RegistryHolder<?, ?> holder -> RegistryValues.stored(holder);
            case RegistryKeySet<?> set -> set.values().stream().map(key -> key.key().asString()).toList();
            case TypedKey<?> key -> key.key().asString();
            case TriState state -> state == TriState.NOT_SET ? null : Nbt.flag(state == TriState.TRUE);
            case org.bukkit.Tag<?> tag -> TAG + tag.getKey();
            case Keyed element -> Elements.stored(element);
            case Enum<?> constant -> EnumForms.stored(constant);
            case UUID id -> stored(id);
            case PotionEffect effect -> stored(effect);
            case FireworkEffect effect -> stored(effect);
            case Map<?, ?> map -> {
                Compound.Builder compound = Compound.builder();
                map.forEach((key, element) -> compound.put((String) toStored(key), toStored(element)));
                yield compound.build();
            }
            case Collection<?> elements -> List.copyOf(elements.stream().map(Forms::toStored).toList());
            case Object other -> compositeToStored(other);
        };
    }

    private static Object compositeToStored(Object value) {
        return switch (value) {
            case SuspiciousEffectEntry entry -> Compound.builder()
                    .put("id", Elements.stored(entry.effect())).put("duration", entry.duration()).build();
            case Pattern pattern -> Compound.builder().put("pattern", Elements.stored(pattern.getPattern()))
                    .put("color", EnumForms.stored(pattern.getColor())).build();
            case ArmorTrim trim -> Compound.builder().put("material", Elements.stored(trim.getMaterial()))
                    .put("pattern", Elements.stored(trim.getPattern())).build();
            case ProfileProperty property -> Compound.builder().put("name", property.getName())
                    .put("value", property.getValue()).put("signature", property.getSignature()).build();
            case Filtered<?> text -> Compound.builder().put("raw", toStored(text.raw()))
                    .put("filtered", text.filtered() == null ? null : toStored(text.filtered())).build();
            case ComponentLike text -> Texts.toNbt(text.asComponent());
            case BinaryTagHolder tag -> Snbt.parse(tag.string());
            case PlayerProfile profile -> StoredProfiles.stored(profile);
            case EquipmentSlotGroup group -> group.toString();
            case ClientTextureAsset asset -> asset.identifier().asString();
            case HostObject object when object.gopher$state() instanceof String name -> name;
            case Iterable<?> elements -> toStored(ImmutableList.copyOf(elements));
            default -> partOfEntry(value);
        };
    }

    private static Object partOfEntry(Object value) {
        Object stored = EntryValues.stored(value);
        if (stored == null) {
            throw new IllegalArgumentException(value.getClass().getName() + " cannot be stored in an item");
        }
        return stored;
    }
}
