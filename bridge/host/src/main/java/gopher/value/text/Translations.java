package gopher.value.text;

import java.util.Locale;
import java.util.function.Supplier;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.TranslatableComponent;
import net.kyori.adventure.text.event.HoverEvent;
import net.kyori.adventure.translation.GlobalTranslator;

/** Clients only know the words of the game. What plugins have translated reaches players in their own language. */
public final class Translations {
    private Translations() {}

    /** For one reader. */
    public static byte[] toBytes(Component text, Supplier<Locale> language) {
        return Texts.toBytes(translated(text, language));
    }

    /** For everybody who can see it, in the language that most understand. */
    public static byte[] toBytes(Component text) {
        return toBytes(text, () -> Locale.US);
    }

    /** Few servers have translations and few texts need them, so most are not looked at twice. */
    static Component translated(Component text, Supplier<Locale> language) {
        return GlobalTranslator.translator().sources().iterator().hasNext() && hasKey(text)
                ? GlobalTranslator.render(text, language.get()) : text;
    }

    private static boolean hasKey(Component text) {
        if (text instanceof TranslatableComponent) {
            return true;
        }
        HoverEvent<?> hover = text.hoverEvent();
        if (hover != null && hover.value() instanceof Component shown && hasKey(shown)) {
            return true;
        }
        for (Component child : text.children()) {
            if (hasKey(child)) {
                return true;
            }
        }
        return false;
    }
}
