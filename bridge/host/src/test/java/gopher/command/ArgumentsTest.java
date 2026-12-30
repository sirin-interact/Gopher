package gopher.command;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

import com.google.common.collect.Range;
import com.mojang.brigadier.StringReader;
import com.mojang.brigadier.arguments.ArgumentType;
import com.mojang.brigadier.arguments.BoolArgumentType;
import com.mojang.brigadier.arguments.IntegerArgumentType;
import com.mojang.brigadier.exceptions.CommandSyntaxException;
import net.kyori.adventure.text.Component;
import org.bukkit.Location;
import org.bukkit.util.Vector;
import org.junit.jupiter.api.Test;

class ArgumentsTest {
    private static final Location SOUTH = new Location(null, 10, 64, 20, 0, 0);

    private static Vector at(String text, boolean blocks, boolean centred) throws CommandSyntaxException {
        return Coordinates.read(new StringReader(text), 3, blocks, centred).resolve(SOUTH);
    }

    private static void assertNear(Vector expected, Vector actual) {
        assertEquals(0, expected.distance(actual), 1e-9, actual::toString);
    }

    @Test
    void coordinatesAreAbsoluteRelativeOrLocal() throws CommandSyntaxException {
        assertNear(new Vector(1, 2, 3), at("1 2 3", true, false));
        assertNear(new Vector(10, 62, 20.5), at("~ ~-2 ~.5", false, false));
        assertNear(new Vector(10, 64, 25), at("^ ^ ^5", false, false));
        assertNear(new Vector(11, 66, 20), at("^1 ^2 ^", false, false));
        assertNear(new Vector(1.5, 2, 3.25), at("1 2 3.25", false, true));
    }

    @Test
    void incompleteOrMixedCoordinatesAreErrors() {
        assertThrows(CommandSyntaxException.class, () -> at("1 2", true, false));
        assertThrows(CommandSyntaxException.class, () -> at("^1 ~2 3", false, false));
        assertThrows(CommandSyntaxException.class, () -> at("1.5 2 3", true, false));
    }

    @Test
    void rangesAreOpenOrClosed() {
        assertEquals(Range.singleton(5), Ranges.integers("5"));
        assertEquals(Range.closed(1, 5), Ranges.integers("1..5"));
        assertEquals(Range.atMost(5), Ranges.integers("..5"));
        assertEquals(Range.atLeast(1.5), Ranges.doubles("1.5.."));
        assertThrows(IllegalArgumentException.class, () -> Ranges.integers(".."));
    }

    @Test
    void structuresEndAtASpaceOutsideOfBrackets() {
        StringReader reader = new StringReader("stone[name=\"a ] b\", x={y: 1}] rest");
        assertEquals("stone[name=\"a ] b\", x={y: 1}]", HostArgument.structure(reader));
        assertEquals(" rest", reader.getRemaining());
    }

    @Test
    void unfinishedJsonIsAnErrorOfTheOneWhoTypes() {
        VanillaArguments arguments = new VanillaArguments();
        assertThrows(CommandSyntaxException.class, () -> arguments.component().parse(new StringReader("{\"text\":")));
        assertThrows(CommandSyntaxException.class, () -> arguments.style().parse(new StringReader("{\"color\":")));
        assertThrows(CommandSyntaxException.class, () -> arguments.style().parse(new StringReader("{\"color\":null}")));
    }

    /** Clients translate what they get by its name. */
    @Test
    void errorsOfBrigadierHaveTheNamesOfTheGame() {
        CommandSyntaxException.BUILT_IN_EXCEPTIONS = new Wording();
        assertEquals(Component.translatable("argument.integer.big", Component.text("5"), Component.text("7")),
                complaint(IntegerArgumentType.integer(0, 5), "7"));
        assertEquals(Component.translatable("parsing.bool.invalid", Component.text("maybe")), complaint(BoolArgumentType.bool(), "maybe"));
        assertEquals(Component.translatable("parsing.int.expected"), complaint(IntegerArgumentType.integer(), "x"));
    }

    private static Component complaint(ArgumentType<?> type, String text) {
        return TextMessage.toComponent(assertThrows(CommandSyntaxException.class, () -> type.parse(new StringReader(text))).getRawMessage());
    }

    @Test
    void selectorsAreCheckedAgainstWhatTheArgumentAllows() throws CommandSyntaxException {
        EntitySelector.read(new StringReader("@e[type=cow, distance=..5,limit=3,sort=nearest,name=!\"a b\"]"), 0);
        EntitySelector.read(new StringReader("@p"), EntitySelector.SINGLE | EntitySelector.PLAYERS);
        assertThrows(CommandSyntaxException.class,
                () -> EntitySelector.read(new StringReader("@a"), EntitySelector.SINGLE));
        assertThrows(CommandSyntaxException.class,
                () -> EntitySelector.read(new StringReader("@e"), EntitySelector.PLAYERS));
        assertThrows(CommandSyntaxException.class, () -> EntitySelector.read(new StringReader("@x"), 0));
        assertThrows(CommandSyntaxException.class, () -> EntitySelector.read(new StringReader("@e[type=cow"), 0));
        assertThrows(CommandSyntaxException.class, () -> EntitySelector.read(new StringReader("@e[height=3]"), 0));
    }
}
