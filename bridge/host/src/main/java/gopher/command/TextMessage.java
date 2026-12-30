package gopher.command;

import com.mojang.brigadier.Message;
import gopher.nms.Bridges;
import gopher.nms.Internals;
import io.papermc.paper.command.brigadier.MessageComponentSerializer;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.ComponentLike;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;

/** A Brigadier message that keeps its text component. */
public record TextMessage(Component asComponent) implements Message, ComponentLike {
    @Override
    public String getString() {
        return PlainTextComponentSerializer.plainText().serialize(asComponent);
    }

    static Component toComponent(Message message) {
        if (message instanceof ComponentLike text) {
            return text.asComponent();
        }
        return Internals.isText(message) ? Bridges.fromOfficialText(message) : Component.text(message.getString());
    }

    /** Behind MessageComponentSerializer.message(). */
    public abstract static class Serializer implements MessageComponentSerializer {
        public static final String SERVICE = "io.papermc.paper.command.brigadier.MessageComponentSerializer";

        @Override
        public Component deserialize(Message message) {
            return toComponent(message);
        }

        @Override
        public Message serialize(Component component) {
            return new TextMessage(component);
        }
    }
}
