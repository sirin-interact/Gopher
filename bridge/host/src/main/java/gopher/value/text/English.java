package gopher.value.text;

import java.util.HashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.function.Consumer;
import java.util.function.Supplier;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.KeybindComponent;
import net.kyori.adventure.text.SelectorComponent;
import net.kyori.adventure.text.TextComponent;
import net.kyori.adventure.text.TranslatableComponent;
import net.kyori.adventure.text.TranslationArgument;
import net.kyori.adventure.text.flattener.ComponentFlattener;
import net.kyori.adventure.translation.GlobalTranslator;

/** What the texts of the game say in English. Plugins read it when they turn a text into a plain line. */
public final class English {
    /** Makes lines of texts. */
    public static final ComponentFlattener FLATTENER = ComponentFlattener.builder()
            .mapper(TextComponent.class, TextComponent::content).mapper(KeybindComponent.class, KeybindComponent::keybind)
            .mapper(SelectorComponent.class, SelectorComponent::pattern)
            .complexMapper(TranslatableComponent.class, English::spell).build();

    private static final Pattern PLACE = Pattern.compile("%(?:(?:(\\d+)\\$)?[sd]|%)");

    private static volatile Supplier<List<String>> source = List::of;
    private static volatile Map<String, String> words;

    private English() {}

    /** The list has a key and its text by turns. It is asked for when somebody needs the first text. */
    public static void from(Supplier<List<String>> list) {
        source = list;
        words = null;
    }

    private static Map<String, String> words() {
        Map<String, String> known = words;
        if (known == null) {
            List<String> list = source.get();
            known = HashMap.newHashMap(list.size() / 2);
            for (int i = 0; i + 1 < list.size(); i += 2) {
                known.put(list.get(i), list.get(i + 1));
            }
            words = known;
        }
        return known;
    }

    private static void spell(TranslatableComponent text, Consumer<Component> parts) {
        String pattern = words().get(text.key());
        if (pattern == null) {
            TranslatableComponent bare = text.children(List.of());
            Component own = GlobalTranslator.render(bare, Locale.US);
            if (own instanceof TranslatableComponent) {
                parts.accept(Component.text(text.fallback() == null ? text.key() : text.fallback()));
            } else {
                parts.accept(own);
            }
            return;
        }
        List<TranslationArgument> arguments = text.arguments();
        Matcher places = PLACE.matcher(pattern);
        int end = 0;
        int next = 0;
        while (places.find()) {
            parts.accept(Component.text(pattern.substring(end, places.start())));
            end = places.end();
            if (places.group().equals("%%")) {
                parts.accept(Component.text('%'));
                continue;
            }
            int number = places.group(1) == null ? next++ : Integer.parseInt(places.group(1)) - 1;
            parts.accept(number >= 0 && number < arguments.size()
                    ? arguments.get(number).asComponent() : Component.text(places.group()));
        }
        parts.accept(Component.text(pattern.substring(end)));
    }
}
