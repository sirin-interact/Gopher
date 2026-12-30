package gopher.value.text;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertSame;

import java.util.Locale;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.minimessage.translation.MiniMessageTranslationStore;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import net.kyori.adventure.translation.GlobalTranslator;
import org.junit.jupiter.api.Test;

class TranslationsTest {
    private static String read(Component text, Locale language) {
        return PlainTextComponentSerializer.plainText().serialize(Translations.translated(text, () -> language));
    }

    @Test
    void everybodyReadsTheirOwnLanguage() {
        Component greeting = Component.text("> ").append(Component.translatable("plugin.hello", Component.text("Anna")));
        assertSame(greeting, Translations.translated(greeting, () -> Locale.US));
        MiniMessageTranslationStore words = MiniMessageTranslationStore.create(Key.key("plugin", "words"));
        words.defaultLocale(Locale.US);
        words.register("plugin.hello", Locale.US, "<red>Hello <arg:0>");
        words.register("plugin.hello", Locale.GERMANY, "Hallo <arg:0>");
        GlobalTranslator.translator().addSource(words);
        try {
            assertEquals("> Hello Anna", read(greeting, Locale.US));
            assertEquals("> Hallo Anna", read(greeting, Locale.GERMANY));
            assertEquals("> Hello Anna", read(greeting, Locale.KOREA));
            Component game = Component.translatable("death.attack.fall", Component.text("Anna"));
            assertEquals(game, Translations.translated(game, () -> Locale.US));
            Component plain = Component.text("nothing to do");
            assertSame(plain, Translations.translated(plain, () -> Locale.US));
        } finally {
            GlobalTranslator.translator().removeSource(words);
        }
    }
}
