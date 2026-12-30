package gopher.command;

import com.mojang.brigadier.exceptions.BuiltInExceptionProvider;
import com.mojang.brigadier.exceptions.Dynamic2CommandExceptionType;
import com.mojang.brigadier.exceptions.DynamicCommandExceptionType;
import com.mojang.brigadier.exceptions.SimpleCommandExceptionType;
import net.kyori.adventure.text.Component;

/** Mistakes in commands of plugins are told in the words of the game, which every client has in its own language. */
public final class Wording implements BuiltInExceptionProvider {
    private static TextMessage message(String key, Object... arguments) {
        Component[] shown = new Component[arguments.length];
        for (int i = 0; i < shown.length; i++) {
            shown[i] = Component.text(String.valueOf(arguments[i]));
        }
        return new TextMessage(Component.translatable(key, shown));
    }

    private static SimpleCommandExceptionType plain(String key) {
        return new SimpleCommandExceptionType(message(key));
    }

    private static DynamicCommandExceptionType about(String key) {
        return new DynamicCommandExceptionType(what -> message(key, what));
    }

    /** The texts name the limit first. */
    private static Dynamic2CommandExceptionType beyond(String key) {
        return new Dynamic2CommandExceptionType((found, limit) -> message(key, limit, found));
    }

    private final Dynamic2CommandExceptionType doubleTooLow = beyond("argument.double.low");
    private final Dynamic2CommandExceptionType doubleTooHigh = beyond("argument.double.big");
    private final Dynamic2CommandExceptionType floatTooLow = beyond("argument.float.low");
    private final Dynamic2CommandExceptionType floatTooHigh = beyond("argument.float.big");
    private final Dynamic2CommandExceptionType integerTooLow = beyond("argument.integer.low");
    private final Dynamic2CommandExceptionType integerTooHigh = beyond("argument.integer.big");
    private final Dynamic2CommandExceptionType longTooLow = beyond("argument.long.low");
    private final Dynamic2CommandExceptionType longTooHigh = beyond("argument.long.big");
    private final DynamicCommandExceptionType literalIncorrect = about("argument.literal.incorrect");
    private final SimpleCommandExceptionType readerExpectedStartOfQuote = plain("parsing.quote.expected.start");
    private final SimpleCommandExceptionType readerExpectedEndOfQuote = plain("parsing.quote.expected.end");
    private final DynamicCommandExceptionType readerInvalidEscape = about("parsing.quote.escape");
    private final DynamicCommandExceptionType readerInvalidBool = about("parsing.bool.invalid");
    private final DynamicCommandExceptionType readerInvalidInt = about("parsing.int.invalid");
    private final SimpleCommandExceptionType readerExpectedInt = plain("parsing.int.expected");
    private final DynamicCommandExceptionType readerInvalidLong = about("parsing.long.invalid");
    private final SimpleCommandExceptionType readerExpectedLong = plain("parsing.long.expected");
    private final DynamicCommandExceptionType readerInvalidDouble = about("parsing.double.invalid");
    private final SimpleCommandExceptionType readerExpectedDouble = plain("parsing.double.expected");
    private final DynamicCommandExceptionType readerInvalidFloat = about("parsing.float.invalid");
    private final SimpleCommandExceptionType readerExpectedFloat = plain("parsing.float.expected");
    private final SimpleCommandExceptionType readerExpectedBool = plain("parsing.bool.expected");
    private final DynamicCommandExceptionType readerExpectedSymbol = about("parsing.expected");
    private final SimpleCommandExceptionType dispatcherUnknownCommand = plain("command.unknown.command");
    private final SimpleCommandExceptionType dispatcherUnknownArgument = plain("command.unknown.argument");
    private final SimpleCommandExceptionType dispatcherExpectedArgumentSeparator = plain("command.expected.separator");
    private final DynamicCommandExceptionType dispatcherParseException = about("command.exception");

    @Override
    public Dynamic2CommandExceptionType doubleTooLow() {
        return doubleTooLow;
    }

    @Override
    public Dynamic2CommandExceptionType doubleTooHigh() {
        return doubleTooHigh;
    }

    @Override
    public Dynamic2CommandExceptionType floatTooLow() {
        return floatTooLow;
    }

    @Override
    public Dynamic2CommandExceptionType floatTooHigh() {
        return floatTooHigh;
    }

    @Override
    public Dynamic2CommandExceptionType integerTooLow() {
        return integerTooLow;
    }

    @Override
    public Dynamic2CommandExceptionType integerTooHigh() {
        return integerTooHigh;
    }

    @Override
    public Dynamic2CommandExceptionType longTooLow() {
        return longTooLow;
    }

    @Override
    public Dynamic2CommandExceptionType longTooHigh() {
        return longTooHigh;
    }

    @Override
    public DynamicCommandExceptionType literalIncorrect() {
        return literalIncorrect;
    }

    @Override
    public SimpleCommandExceptionType readerExpectedStartOfQuote() {
        return readerExpectedStartOfQuote;
    }

    @Override
    public SimpleCommandExceptionType readerExpectedEndOfQuote() {
        return readerExpectedEndOfQuote;
    }

    @Override
    public DynamicCommandExceptionType readerInvalidEscape() {
        return readerInvalidEscape;
    }

    @Override
    public DynamicCommandExceptionType readerInvalidBool() {
        return readerInvalidBool;
    }

    @Override
    public DynamicCommandExceptionType readerInvalidInt() {
        return readerInvalidInt;
    }

    @Override
    public SimpleCommandExceptionType readerExpectedInt() {
        return readerExpectedInt;
    }

    @Override
    public DynamicCommandExceptionType readerInvalidLong() {
        return readerInvalidLong;
    }

    @Override
    public SimpleCommandExceptionType readerExpectedLong() {
        return readerExpectedLong;
    }

    @Override
    public DynamicCommandExceptionType readerInvalidDouble() {
        return readerInvalidDouble;
    }

    @Override
    public SimpleCommandExceptionType readerExpectedDouble() {
        return readerExpectedDouble;
    }

    @Override
    public DynamicCommandExceptionType readerInvalidFloat() {
        return readerInvalidFloat;
    }

    @Override
    public SimpleCommandExceptionType readerExpectedFloat() {
        return readerExpectedFloat;
    }

    @Override
    public SimpleCommandExceptionType readerExpectedBool() {
        return readerExpectedBool;
    }

    @Override
    public DynamicCommandExceptionType readerExpectedSymbol() {
        return readerExpectedSymbol;
    }

    @Override
    public SimpleCommandExceptionType dispatcherUnknownCommand() {
        return dispatcherUnknownCommand;
    }

    @Override
    public SimpleCommandExceptionType dispatcherUnknownArgument() {
        return dispatcherUnknownArgument;
    }

    @Override
    public SimpleCommandExceptionType dispatcherExpectedArgumentSeparator() {
        return dispatcherExpectedArgumentSeparator;
    }

    @Override
    public DynamicCommandExceptionType dispatcherParseException() {
        return dispatcherParseException;
    }
}
