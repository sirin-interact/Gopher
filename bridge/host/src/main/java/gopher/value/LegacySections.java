package gopher.value;

import gopher.value.text.English;
import java.util.function.Consumer;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;

/** Lets the serializer of Adventure read and write free colours the way the old chat API does, and the texts of the game in English. */
public abstract class LegacySections implements LegacyComponentSerializer.Provider {
    static final String SERVICE = "net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer$Provider";

    @Override
    public LegacyComponentSerializer legacyAmpersand() {
        return LegacyComponentSerializer.builder().character(LegacyComponentSerializer.AMPERSAND_CHAR)
                .hexColors().useUnusualXRepeatedCharacterHexFormat().flattener(English.FLATTENER).build();
    }

    @Override
    public LegacyComponentSerializer legacySection() {
        return LegacyComponentSerializer.builder().character(LegacyComponentSerializer.SECTION_CHAR)
                .hexColors().useUnusualXRepeatedCharacterHexFormat().flattener(English.FLATTENER).build();
    }

    @Override
    public Consumer<LegacyComponentSerializer.Builder> legacy() {
        return builder -> builder.flattener(English.FLATTENER);
    }
}
