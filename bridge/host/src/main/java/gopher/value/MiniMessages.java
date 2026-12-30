package gopher.value;

import java.util.function.Consumer;
import net.kyori.adventure.text.minimessage.MiniMessage;

/**
 * Gradients and the like become plain texts. Otherwise the parser marks them with a kind of text of its own, and an item would not
 * say what a plugin gave it.
 */
public abstract class MiniMessages implements MiniMessage.Provider {
    static final String SERVICE = "net.kyori.adventure.text.minimessage.MiniMessage$Provider";

    @Override
    public MiniMessage miniMessage() {
        return MiniMessage.builder().build();
    }

    @Override
    public Consumer<MiniMessage.Builder> builder() {
        return builder -> builder.emitVirtuals(false);
    }
}
