package gopher.command;

import static org.junit.jupiter.api.Assertions.assertEquals;

import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import org.junit.jupiter.api.Test;

class CommandHubTest {
    @Test
    void whoRunsAnUnknownCommandSeesTheLine() {
        assertEquals("command.unknown.command\nhome sweet homecommand.context.here",
                PlainTextComponentSerializer.plainText().serialize(CommandHub.unknownCommand("home sweet home")));
    }
}
