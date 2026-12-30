package gopher.command;

import com.mojang.brigadier.exceptions.BuiltInExceptionProvider;
import com.mojang.brigadier.exceptions.CommandSyntaxException;
import com.mojang.brigadier.exceptions.Dynamic2CommandExceptionType;
import com.mojang.brigadier.exceptions.DynamicCommandExceptionType;
import com.mojang.brigadier.exceptions.SimpleCommandExceptionType;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import net.kyori.adventure.text.Component;

/** What Brigadier itself complains about, by the names that the texts have in the game, so that clients show them in their language. */
public final class CommandErrors implements BuiltInExceptionProvider {
    private final Map<String, SimpleCommandExceptionType> plain = new ConcurrentHashMap<>();
    private final Map<String, DynamicCommandExceptionType> about = new ConcurrentHashMap<>();
    private final Map<String, Dynamic2CommandExceptionType> limits = new ConcurrentHashMap<>();

    private CommandErrors() {}

    /** The official server does the same when it is there, but it only is for some plugins. */
    public static void install() {
        CommandSyntaxException.BUILT_IN_EXCEPTIONS = new CommandErrors();
    }

    private static Component text(Object value) {
        return Component.text(String.valueOf(value));
    }

    private SimpleCommandExceptionType plain(String key) {
        return plain.computeIfAbsent(key, name -> new SimpleCommandExceptionType(new TextMessage(Component.translatable(name))));
    }

    private DynamicCommandExceptionType about(String key) {
        return about.computeIfAbsent(key, name -> new DynamicCommandExceptionType(
                what -> new TextMessage(Component.translatable(name, text(what)))));
    }

    private Dynamic2CommandExceptionType limit(String key) {
        return limits.computeIfAbsent(key, name -> new Dynamic2CommandExceptionType(
                (found, limit) -> new TextMessage(Component.translatable(name, text(limit), text(found)))));
    }

    @Override
    public Dynamic2CommandExceptionType doubleTooLow() {
        return limit("argument.double.low");
    }

    @Override
    public Dynamic2CommandExceptionType doubleTooHigh() {
        return limit("argument.double.big");
    }

    @Override
    public Dynamic2CommandExceptionType floatTooLow() {
        return limit("argument.float.low");
    }

    @Override
    public Dynamic2CommandExceptionType floatTooHigh() {
        return limit("argument.float.big");
    }

    @Override
    public Dynamic2CommandExceptionType integerTooLow() {
        return limit("argument.integer.low");
    }

    @Override
    public Dynamic2CommandExceptionType integerTooHigh() {
        return limit("argument.integer.big");
    }

    @Override
    public Dynamic2CommandExceptionType longTooLow() {
        return limit("argument.long.low");
    }

    @Override
    public Dynamic2CommandExceptionType longTooHigh() {
        return limit("argument.long.big");
    }

    @Override
    public DynamicCommandExceptionType literalIncorrect() {
        return about("argument.literal.incorrect");
    }

    @Override
    public DynamicCommandExceptionType readerInvalidEscape() {
        return about("parsing.quote.escape");
    }

    @Override
    public DynamicCommandExceptionType readerInvalidBool() {
        return about("parsing.bool.invalid");
    }

    @Override
    public DynamicCommandExceptionType readerInvalidInt() {
        return about("parsing.int.invalid");
    }

    @Override
    public DynamicCommandExceptionType readerInvalidLong() {
        return about("parsing.long.invalid");
    }

    @Override
    public DynamicCommandExceptionType readerInvalidDouble() {
        return about("parsing.double.invalid");
    }

    @Override
    public DynamicCommandExceptionType readerInvalidFloat() {
        return about("parsing.float.invalid");
    }

    @Override
    public DynamicCommandExceptionType readerExpectedSymbol() {
        return about("parsing.expected");
    }

    @Override
    public DynamicCommandExceptionType dispatcherParseException() {
        return about("command.exception");
    }

    @Override
    public SimpleCommandExceptionType readerExpectedStartOfQuote() {
        return plain("parsing.quote.expected.start");
    }

    @Override
    public SimpleCommandExceptionType readerExpectedEndOfQuote() {
        return plain("parsing.quote.expected.end");
    }

    @Override
    public SimpleCommandExceptionType readerExpectedInt() {
        return plain("parsing.int.expected");
    }

    @Override
    public SimpleCommandExceptionType readerExpectedLong() {
        return plain("parsing.long.expected");
    }

    @Override
    public SimpleCommandExceptionType readerExpectedDouble() {
        return plain("parsing.double.expected");
    }

    @Override
    public SimpleCommandExceptionType readerExpectedFloat() {
        return plain("parsing.float.expected");
    }

    @Override
    public SimpleCommandExceptionType readerExpectedBool() {
        return plain("parsing.bool.expected");
    }

    @Override
    public SimpleCommandExceptionType dispatcherUnknownCommand() {
        return plain("command.unknown.command");
    }

    @Override
    public SimpleCommandExceptionType dispatcherUnknownArgument() {
        return plain("command.unknown.argument");
    }

    @Override
    public SimpleCommandExceptionType dispatcherExpectedArgumentSeparator() {
        return plain("command.expected.separator");
    }
}
