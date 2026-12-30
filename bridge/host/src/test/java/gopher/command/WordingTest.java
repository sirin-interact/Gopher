package gopher.command;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

import com.mojang.brigadier.CommandDispatcher;
import com.mojang.brigadier.arguments.IntegerArgumentType;
import com.mojang.brigadier.builder.LiteralArgumentBuilder;
import com.mojang.brigadier.builder.RequiredArgumentBuilder;
import com.mojang.brigadier.exceptions.BuiltInExceptionProvider;
import com.mojang.brigadier.exceptions.CommandSyntaxException;
import net.kyori.adventure.text.Component;
import org.junit.jupiter.api.Test;

class WordingTest {
    @Test
    void mistakesHaveTheWordsOfTheGame() {
        CommandDispatcher<Object> dispatcher = new CommandDispatcher<>();
        dispatcher.register(LiteralArgumentBuilder.literal("wait")
                .then(RequiredArgumentBuilder.argument("time", IntegerArgumentType.integer(1, 9)).executes(context -> 1)));
        BuiltInExceptionProvider before = CommandSyntaxException.BUILT_IN_EXCEPTIONS;
        CommandSyntaxException.BUILT_IN_EXCEPTIONS = new Wording();
        try {
            assertEquals(Component.translatable("command.unknown.command"), mistake(dispatcher, "stop"));
            assertEquals(Component.translatable("parsing.int.expected"), mistake(dispatcher, "wait long"));
            assertEquals(Component.translatable("argument.integer.low", Component.text("1"), Component.text("0")), mistake(dispatcher, "wait 0"));
            assertEquals(Component.translatable("argument.integer.big", Component.text("9"), Component.text("10")), mistake(dispatcher, "wait 10"));
        } finally {
            CommandSyntaxException.BUILT_IN_EXCEPTIONS = before;
        }
    }

    private static Component mistake(CommandDispatcher<Object> dispatcher, String line) {
        return TextMessage.toComponent(assertThrows(CommandSyntaxException.class, () -> dispatcher.execute(line, new Object())).getRawMessage());
    }
}
