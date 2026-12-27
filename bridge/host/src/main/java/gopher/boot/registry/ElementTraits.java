package gopher.boot.registry;

import io.papermc.paper.registry.TypedKey;
import io.papermc.paper.registry.tag.TagKey;
import java.util.Locale;
import net.kyori.adventure.key.Key;
import org.bukkit.NamespacedKey;
import org.bukkit.util.OldEnum;

/** What all registry-backed constants have in common. */
public final class ElementTraits {
    private ElementTraits() {}

    public static NamespacedKey getKey(Object self) {
        return Element.of(self).key();
    }

    public static Key key(Object self) {
        return Element.of(self).key();
    }

    public static String name(Object self) {
        return Element.of(self).key().getKey().toUpperCase(Locale.ROOT).replace('.', '_').replace('/', '_');
    }

    public static String getName(Object self) {
        return name(self);
    }

    public static String toString(Object self) {
        return name(self);
    }

    public static int ordinal(Object self) {
        return Element.of(self).id();
    }

    public static int getId(Object self) {
        return Element.of(self).id();
    }

    public static int compareTo(Object self, OldEnum<?> other) {
        return Integer.compare(Element.of(self).id(), Element.of(other).id());
    }

    public static boolean is(Object self, Key key) {
        return Element.of(self).key().asString().equals(key.asString());
    }

    public static boolean is(Object self, TypedKey<?> key) {
        return is(self, key.key());
    }

    public static boolean is(Object self, TagKey<?> tag) {
        return RegistryCatalog.members(Element.of(self).registry(), tag.key()).contains(Element.of(self).key().asString());
    }

    public static String translationKey(Object self) {
        Element element = Element.of(self);
        String kind = switch (element.registry()) {
            case "mob_effect" -> "effect";
            case "worldgen/biome" -> "biome";
            default -> element.registry();
        };
        return kind + '.' + element.key().getNamespace() + '.' + element.key().getKey().replace('/', '.');
    }

    public static String getTranslationKey(Object self) {
        return translationKey(self);
    }
}
