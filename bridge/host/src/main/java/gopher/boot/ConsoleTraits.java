package gopher.boot;

import gopher.command.Conversations;
import gopher.synth.HostObject;
import java.util.UUID;
import java.util.logging.Logger;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import net.md_5.bungee.api.chat.BaseComponent;
import org.bukkit.command.CommandSender;
import org.bukkit.conversations.Conversation;
import org.bukkit.conversations.ConversationAbandonedEvent;

/** The console as a command sender. Colours are passed on as section signs, the core renders or strips them. */
public final class ConsoleTraits {
    private static final Logger LOG = Logger.getLogger("");
    private static final String NAME = "CONSOLE";

    private ConsoleTraits() {}

    private static Conversations conversations(Object self) {
        return HostObject.stateOf(self);
    }

    public static String getName(Object self) {
        return NAME;
    }

    public static Component name(Object self) {
        return Component.text(NAME);
    }

    public static boolean isOp(Object self) {
        return true;
    }

    public static void setOp(Object self, boolean value) {
        throw new UnsupportedOperationException("the console is always an operator");
    }

    public static CommandSender.Spigot spigot(Object self) {
        return new CommandSender.Spigot() {
            @Override
            public void sendMessage(BaseComponent component) {
                LOG.info(component.toLegacyText());
            }

            @Override
            public void sendMessage(BaseComponent... components) {
                LOG.info(BaseComponent.toLegacyText(components));
            }
        };
    }

    public static void sendMessage(Object self, String message) {
        LOG.info(message);
    }

    public static void sendMessage(Object self, String... messages) {
        for (String message : messages) {
            LOG.info(message);
        }
    }

    public static void sendMessage(Object self, UUID source, String message) {
        LOG.info(message);
    }

    public static void sendMessage(Object self, UUID source, String... messages) {
        sendMessage(self, messages);
    }

    public static void sendMessage(Object self, Component message) {
        LOG.info(LegacyComponentSerializer.legacySection().serialize(message));
    }

    public static void sendRawMessage(Object self, String message) {
        LOG.info(message);
    }

    public static void sendRawMessage(Object self, UUID source, String message) {
        LOG.info(message);
    }

    public static boolean isConversing(Object self) {
        return conversations(self).active();
    }

    public static void acceptConversationInput(Object self, String input) {
        conversations(self).accept(input);
    }

    public static boolean beginConversation(Object self, Conversation conversation) {
        return conversations(self).begin(conversation);
    }

    public static void abandonConversation(Object self, Conversation conversation) {
        conversations(self).abandon(conversation);
    }

    public static void abandonConversation(
            Object self, Conversation conversation, ConversationAbandonedEvent details) {
        conversations(self).abandon(conversation, details);
    }
}
