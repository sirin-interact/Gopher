package gopher.value;

import gopher.value.text.English;
import java.util.function.Consumer;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;

/** Lets plugins read the texts of the game, such as why somebody died, in English. */
public abstract class PlainTexts implements PlainTextComponentSerializer.Provider {
    static final String SERVICE = "net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer$Provider";

    @Override
    public PlainTextComponentSerializer plainTextSimple() {
        return PlainTextComponentSerializer.builder().flattener(English.FLATTENER).build();
    }

    @Override
    public Consumer<PlainTextComponentSerializer.Builder> plainText() {
        return builder -> builder.flattener(English.FLATTENER);
    }
}
